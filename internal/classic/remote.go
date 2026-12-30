// Package classic identifies a Classic Philips Pronto remote on a serial port,
// backs up its configuration, and replaces it after a set of checks.
//
// Nothing here has run against a remote. The protocol comes from M. Majoor's
// specification (https://majority.nl/files/pronto.pdf) and from the source of
// Tonto, and the comments say which one a value comes from.
package classic

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"go.bug.st/serial"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

const (
	// pollTime limits one read of the port, and so the delay of a cancellation.
	pollTime = 100 * time.Millisecond
	// replyTime is the read timeout of Tonto. Majoor measured 515 ms for the
	// answer to a wake signal and 31 ms or less for a reply.
	replyTime = 1500 * time.Millisecond
	// breakTime is the length of the wake signal in the specification.
	breakTime = 10 * time.Millisecond
	// settleTime is the pause of Tonto before a command. Majoor needs 10 ms.
	settleTime = 60 * time.Millisecond

	queryTries  = 2 // As in Tonto.
	backupTries = 3 // As in Tonto.
	maxReply    = 128

	answers = "!*~" // The answers to a wake signal.

	// maxSize is the memory of the TSU6000, the largest model that ccf reads.
	maxSize = ccf.TSU6000Memory
)

var (
	statusForm   = regexp.MustCompile(`^(\d+) (\d+) (\d{1,8}) (\d{1,6})$`)
	capableForm  = regexp.MustCompile(`^cap:(0x[0-9a-fA-F]{1,8}(?: 0x[0-9a-fA-F]{1,8})*)$`)
	possibleForm = regexp.MustCompile(`^capable:(0x[0-9a-fA-F]{1,8})$`)

	errTimeout = errors.New("the remote did not answer in time")
)

// The errors that a person can correct.
var (
	// ErrBusy is an error of Open: another program has the port.
	ErrBusy = errors.New("another program uses the port")
	// ErrNoPort is an error of Open: the path is not a serial port of this
	// computer.
	ErrNoPort = errors.New("this is not a serial port of this computer")
	// ErrNoAnswer tells that nothing came after either wake signal.
	ErrNoAnswer = errors.New("the remote did not answer the wake signals")
	// ErrLost tells that the port went away during the session.
	ErrLost = errors.New("the connection to the serial port is lost")
	// ErrSave tells that the disk did not take a complete copy.
	ErrSave = errors.New("cannot save the copy")
)

// PermissionError is an error of Open: the person has no permission to use the
// port.
type PermissionError struct {
	Port  string
	Group string // The group that owns the port, or empty.
	Err   error
}

func (e *PermissionError) Error() string {
	return fmt.Sprintf("classic: no permission to open %s: %v", e.Port, e.Err)
}

func (e *PermissionError) Unwrap() error { return e.Err }

// UnreadableError tells that Backup saved a complete copy that ccf cannot read.
type UnreadableError struct {
	Path string // The path of the copy. It is a new name when the chosen file exists.
	Err  error
}

func (e *UnreadableError) Error() string {
	return fmt.Sprintf("classic: the copy in %s is complete, but it is not a configuration that Prontosaurus can read: %v", e.Path, e.Err)
}

func (e *UnreadableError) Unwrap() error { return e.Err }

// Models returns the Classic models with this capability code, or nil for an
// unknown code. The codes come from Tonto. Early files of the Philips models
// also have the code 1.
func Models(code uint32) []string {
	switch code {
	case 0x00000001:
		return []string{"TS1000", "RU890", "TSU2000", "RU940", "RC5000", "RC5000i"}
	case 0x00000a01:
		return []string{"RC5200"}
	case 0x00000b01:
		return []string{"RC9200"}
	case ccf.CapabilityGrey:
		return []string{"TS1000", "RU890", "RU940"}
	case ccf.CapabilityTSU2000:
		return []string{"TSU2000", "RAV2000", "RAV2000Z"}
	case 0x00060201:
		return []string{"USR5"}
	case ccf.CapabilityColor:
		return []string{"TSU6000", "RU970"}
	}
	return nil
}

// Remote is a connection to a remote. It is not safe for concurrent use.
type Remote struct {
	port serial.Port
	log  *Log
	// wakeBytes tells that the bytes of Tonto woke the remote last time, and
	// not a break.
	wakeBytes bool
	// broken tells that the last upload stopped before its end. A late part of
	// the configuration can then look like a reply, so the log must not hold it.
	broken bool
}

// Open opens the serial port with this name. It sends nothing. The log gets a
// line for each event of the session.
func Open(name string, log *Log) (*Remote, error) {
	log.Add("open %q at 115200 baud, 8N1, without flow control", name)
	port, err := openPort(name)
	if err != nil {
		log.Add("the port did not open: %v", err)
		return nil, err
	}
	// The serial package does not set these lines when it opens a port, although
	// its documentation says so. Linux and macOS do, but a driver can differ. A
	// cable can take its power from them.
	if err := port.SetDTR(true); err != nil {
		log.Add("cannot set DTR: %v", err)
	}
	if err := port.SetRTS(true); err != nil {
		log.Add("cannot set RTS: %v", err)
	}
	if bits, err := port.GetModemStatusBits(); err != nil {
		log.Add("cannot read CTS and DSR: %v", err)
	} else {
		log.Add("CTS is %t, DSR is %t", bits.CTS, bits.DSR)
	}
	return &Remote{port: port, log: log}, nil
}

func openPort(name string) (serial.Port, error) {
	// The specification permits 1 or 2 stop bits, and Tonto uses 1. Tonto also
	// uses RTS/CTS flow control, which the serial package always disables.
	port, err := serial.Open(name, &serial.Mode{
		BaudRate: 115200,
		DataBits: 8,
		Parity:   serial.NoParity,
		StopBits: serial.OneStopBit,
	})
	if err != nil {
		return nil, openError(name, err)
	}
	if err := port.SetReadTimeout(pollTime); err != nil {
		_ = port.Close()
		return nil, fmt.Errorf("classic: open %s: %w", name, err)
	}
	return port, nil
}

func openError(name string, err error) error {
	code := serial.PortErrorCode(-1)
	var port *serial.PortError
	if errors.As(err, &port) {
		code = port.Code()
	}
	switch {
	case code == serial.PermissionDenied:
		return &PermissionError{name, portGroup(name), err}
	case code == serial.PortBusy:
		err = fmt.Errorf("%w: %w", ErrBusy, err)
	case code == serial.InvalidSerialPort, code == serial.PortNotFound,
		errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ENXIO), errors.Is(err, syscall.ENODEV),
		errors.Is(err, syscall.ENOTDIR), errors.Is(err, syscall.EISDIR):
		err = fmt.Errorf("%w: %w", ErrNoPort, err)
	}
	return fmt.Errorf("classic: open %s: %w", name, err)
}

// portError marks the errors that a port gives after somebody unplugs it.
func portError(err error) error {
	var port *serial.PortError
	lost := errors.As(err, &port) && port.Code() == serial.PortClosed
	for _, gone := range []error{syscall.EIO, syscall.ENXIO, syscall.ENODEV, syscall.EBADF} {
		lost = lost || errors.Is(err, gone)
	}
	if lost {
		return fmt.Errorf("%w: %w", ErrLost, err)
	}
	return err
}

// Close closes the port.
func (r *Remote) Close() error {
	r.log.Add("close the port")
	return r.port.Close()
}

// Status is the reply to "q ccf".
type Status struct {
	Dirty bool   // The configuration changed on the remote after the last upload.
	Size  int    // The size of the configuration in bytes.
	Date  string // YYYYMMDD, as the remote sent it.
	Time  string // HHMMSS, as the remote sent it.
}

// Identity is what a remote reports about itself. Several models share each
// capability code, so it does not name the model.
type Identity struct {
	Status
	Capabilities []uint32 // The reply to "cap ccf".
	Possible     uint32   // The reply to "possible ccf".
}

// Identify asks the remote for its status and its capability codes.
func (r *Remote) Identify(ctx context.Context) (*Identity, error) {
	status, err := r.status(ctx)
	if err != nil {
		return nil, err
	}
	capable, possible, err := r.capability(ctx)
	if err != nil {
		return nil, err
	}
	return &Identity{status, capable, possible}, nil
}

func (r *Remote) capability(ctx context.Context) (capable []uint32, possible uint32, err error) {
	if capable, err = r.codes(ctx, "cap ccf", capableForm); err != nil {
		return nil, 0, err
	}
	codes, err := r.codes(ctx, "possible ccf", possibleForm)
	if err != nil {
		return nil, 0, err
	}
	return capable, codes[0], nil
}

// Backup copies the configuration of the remote to path. It replaces an
// existing file only after it has received and checked a complete copy. The
// file holds the bytes that the remote sent, without the transfer padding.
//
// When the copy is complete but ccf cannot read it, Backup saves it beside an
// existing file and returns an *UnreadableError. After each block it calls
// progress with the received bytes and the size from the remote. A new try
// starts at zero again.
//
// After a cancellation it tells the remote to stop and waits for silence, so
// it can take some seconds to return.
func (r *Remote) Backup(ctx context.Context, path string, progress func(done, total int)) error {
	return r.backUp(ctx, path, func(path string, data []byte, check func([]byte) error) error {
		return ccf.WriteChecked(path, data, nil, check)
	}, progress)
}

// backUp is Backup with the function that saves the copy.
func (r *Remote) backUp(ctx context.Context, path string, save func(path string, data []byte, check func([]byte) error) error, progress func(done, total int)) error {
	data, err := r.readAll(ctx, "backup", progress)
	if err != nil {
		return fmt.Errorf("classic: the backup failed, so %s is unchanged: %w", path, err)
	}
	unreadable := checkComplete(data)
	check := checkComplete
	if unreadable != nil {
		r.log.Add("the copy is complete, but it is not readable: %s", copyFault(unreadable))
		path = ccf.FreeName(path)
		// The save still compares the file with the data.
		check = func([]byte) error { return nil }
	}
	if err := save(path, data, check); err != nil {
		r.log.Add("cannot save %q: %s", filepath.Base(path), saveFault(err))
		return fmt.Errorf("classic: %w: %w", ErrSave, err)
	}
	r.log.Add("saved %d bytes in %q", len(data), filepath.Base(path))
	if unreadable != nil {
		return &UnreadableError{path, unreadable}
	}
	return nil
}

// readAll receives the configuration, with some tries. The purpose is for the
// log.
func (r *Remote) readAll(ctx context.Context, purpose string, progress func(done, total int)) (data []byte, err error) {
	// The remote does not send a damaged block again, so a retry starts again.
	for try := range backupTries {
		r.log.Add("%s, try %d of %d", purpose, try+1, backupTries)
		data, err = r.upload(ctx, progress)
		if err == nil {
			return data, nil
		}
		r.log.Add("the try failed: %v", err)
		if ctx.Err() != nil || errors.Is(err, ErrLost) {
			break
		}
	}
	return nil, err
}

// checkComplete accepts a configuration that ccf.File.Validate rejects, because
// a fault that the remote holds is part of a true backup.
func checkComplete(data []byte) error {
	// Decode compares the length with both lengths in the header.
	f, err := ccf.Decode(data)
	if err != nil {
		return err
	}
	if stored, computed := f.StoredCRC, f.ComputeCRC(); stored != computed {
		return fmt.Errorf("the checksum is 0x%04x, not 0x%04x", stored, computed)
	}
	return nil
}

// upload receives the configuration once. The progress can be nil.
func (r *Remote) upload(ctx context.Context, progress func(done, total int)) ([]byte, error) {
	status, err := r.status(ctx)
	if err != nil {
		return nil, err
	}
	if err := r.command(ctx, "ul ccf"); err != nil {
		return nil, err
	}
	data, err := r.receive(ctx, status.Size, progress)
	if err != nil {
		r.broken = true
		r.abort()
		return nil, err
	}
	r.broken = false
	return data, nil
}

func (r *Remote) status(ctx context.Context) (Status, error) {
	match, err := r.query(ctx, "q ccf", statusForm)
	if err != nil {
		return Status{}, err
	}
	size, err := strconv.Atoi(match[2])
	if err != nil || size == 0 || size > maxSize {
		return Status{}, fmt.Errorf("classic: the remote reports a configuration of %s bytes, and the limit is %d", match[2], maxSize)
	}
	return Status{
		Dirty: strings.Trim(match[1], "0") != "",
		Size:  size,
		Date:  match[3],
		Time:  match[4],
	}, nil
}

func (r *Remote) codes(ctx context.Context, command string, form *regexp.Regexp) ([]uint32, error) {
	match, err := r.query(ctx, command, form)
	if err != nil {
		return nil, err
	}
	var codes []uint32
	for field := range strings.FieldsSeq(match[1]) {
		code, err := strconv.ParseUint(field, 0, 32)
		if err != nil {
			return nil, err
		}
		codes = append(codes, uint32(code))
	}
	return codes, nil
}

// query sends a command and matches its reply. It asks again when there is no
// complete reply, but not when the reply has the wrong form.
func (r *Remote) query(ctx context.Context, command string, form *regexp.Regexp) ([]string, error) {
	var reply string
	var err error
	for range queryTries {
		if err = r.command(ctx, command); err == nil {
			reply, err = r.readReply(ctx, command)
		}
		if err == nil {
			break
		}
		r.log.Add("%s: %v", command, err)
		if ctx.Err() != nil || errors.Is(err, ErrLost) {
			break
		}
	}
	if err != nil {
		return nil, fmt.Errorf("classic: %s: %w", command, err)
	}
	match := form.FindStringSubmatch(reply)
	if match == nil {
		r.log.Add("the reply does not have the expected form")
		return nil, fmt.Errorf("classic: %s: the reply %s is not valid", command, r.quote([]byte(reply)))
	}
	return match, nil
}

// command wakes the remote and sends a command.
func (r *Remote) command(ctx context.Context, command string) error {
	if err := r.wake(ctx); err != nil {
		return err
	}
	r.log.Add("send %q", command)
	return r.send([]byte(command + "\r")...)
}

// wake makes the remote ready for a command. It tries both wake signals, and
// first the one that worked last time.
func (r *Remote) wake(ctx context.Context) error {
	noise := 0
	for _, bytes := range [2]bool{r.wakeBytes, !r.wakeBytes} {
		if err := r.reset(); err != nil {
			return err
		}
		// Majoor reports that a break wakes the remote with its screen on or off,
		// and that a byte works only with the screen off. Tonto sends bytes.
		signal := "a break"
		if bytes {
			signal = "five 0x18 bytes"
			if err := r.send(can, can, can, can, can); err != nil {
				return err
			}
		} else if err := r.port.Break(breakTime); err != nil {
			// Some adapters have no break. When the port is lost, the next signal
			// finds that.
			r.log.Add("the port cannot send a break: %v", err)
			continue
		}
		answer, skipped, err := r.awaitAnswer(ctx)
		noise += skipped
		if skipped > 0 {
			r.log.Add("other bytes after %s: %d", signal, skipped)
		}
		if errors.Is(err, errTimeout) {
			r.log.Add("no answer to %s", signal)
			continue
		}
		if err != nil {
			return err
		}
		r.log.Add("the answer to %s is %q", signal, answer)
		r.wakeBytes = bytes
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(settleTime):
		}
		// A remote sends another "!" when its cable is plugged in.
		return r.reset()
	}
	if noise > 0 {
		return fmt.Errorf("the wake signals gave %d bytes, but no answer of a Classic remote", noise)
	}
	return ErrNoAnswer
}

// awaitAnswer waits for the answer to a wake signal. It skips and counts other
// bytes, because an adapter can add noise.
func (r *Remote) awaitAnswer(ctx context.Context) (answer byte, skipped int, err error) {
	for deadline := time.Now().Add(replyTime); ; skipped++ {
		answer, err = r.readByte(ctx, time.Until(deadline))
		// Majoor lists "!" and "*". Only Tonto accepts "~".
		if err != nil || strings.IndexByte(answers, answer) >= 0 {
			return answer, skipped, err
		}
	}
}

// readReply reads the reply to a command. It ignores an empty line, a late
// answer to a wake signal and an echo of the command. A reply without an LF is
// an error, because a cut number looks like a valid one.
func (r *Remote) readReply(ctx context.Context, command string) (string, error) {
	var line []byte
	for range maxReply {
		b, err := r.readByte(ctx, replyTime)
		if err != nil {
			if len(line) > 0 {
				r.log.Add("the reply has no end: %s", r.quote(line))
			}
			return "", err
		}
		if b != '\n' {
			line = append(line, b)
			continue
		}
		r.log.Add("reply %s", r.quote(line))
		// An echo ends with a CR only, so the reply follows it on the same line.
		reply := strings.TrimLeft(string(line), answers+"\r")
		reply = strings.TrimLeft(strings.TrimPrefix(reply, command), answers+"\r")
		if reply = strings.TrimRight(reply, "\r"); reply != "" {
			return reply, nil
		}
		line = line[:0]
	}
	return "", fmt.Errorf("the reply is longer than %d bytes", maxReply)
}

// quote returns a reply for the log and for an error.
func (r *Remote) quote(reply []byte) string {
	if r.broken {
		return fmt.Sprintf("(%d bytes)", len(reply))
	}
	return quote(reply)
}

// reset discards the input that is waiting.
func (r *Remote) reset() error { return portError(r.port.ResetInputBuffer()) }

func (r *Remote) readByte(ctx context.Context, limit time.Duration) (byte, error) {
	var b [1]byte
	err := r.read(ctx, b[:], limit)
	return b[0], err
}

// read fills p, or fails when that takes longer than the limit.
func (r *Remote) read(ctx context.Context, p []byte, limit time.Duration) error {
	deadline := time.Now().Add(limit)
	for len(p) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		if time.Now().After(deadline) {
			return errTimeout
		}
		n, err := r.port.Read(p) // It returns 0 after pollTime.
		if err != nil {
			return portError(err)
		}
		p = p[n:]
	}
	return nil
}

func (r *Remote) send(p ...byte) error {
	n, err := r.port.Write(p)
	if err == nil && n < len(p) {
		err = io.ErrShortWrite
	}
	return portError(err)
}
