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
	"regexp"
	"strconv"
	"strings"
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

	// maxSize is the memory of the TSU6000, the largest model that ccf reads.
	maxSize = ccf.TSU6000Memory
)

var (
	statusForm   = regexp.MustCompile(`^(\d+) (\d+) (\d{1,8}) (\d{1,6})$`)
	capableForm  = regexp.MustCompile(`^cap:(0x[0-9a-fA-F]{1,8}(?: 0x[0-9a-fA-F]{1,8})*)$`)
	possibleForm = regexp.MustCompile(`^capable:(0x[0-9a-fA-F]{1,8})$`)

	errTimeout = errors.New("the remote did not answer in time")
)

// Remote is a connection to a remote. It is not safe for concurrent use.
type Remote struct {
	port serial.Port
}

// Open opens the serial port with this name. It sends nothing.
func Open(name string) (*Remote, error) {
	// The specification permits 1 or 2 stop bits, and Tonto uses 1. Tonto also
	// uses RTS/CTS flow control, which the serial package always disables.
	port, err := serial.Open(name, &serial.Mode{
		BaudRate: 115200,
		DataBits: 8,
		Parity:   serial.NoParity,
		StopBits: serial.OneStopBit,
	})
	if err != nil {
		return nil, fmt.Errorf("classic: open %s: %w", name, err)
	}
	if err := port.SetReadTimeout(pollTime); err != nil {
		_ = port.Close()
		return nil, fmt.Errorf("classic: open %s: %w", name, err)
	}
	return &Remote{port}, nil
}

// Close closes the port.
func (r *Remote) Close() error { return r.port.Close() }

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
	capable, err := r.codes(ctx, "cap ccf", capableForm)
	if err != nil {
		return nil, err
	}
	possible, err := r.codes(ctx, "possible ccf", possibleForm)
	if err != nil {
		return nil, err
	}
	return &Identity{status, capable, possible[0]}, nil
}

// Backup copies the configuration of the remote to path. It replaces an
// existing file only after it has received and checked a complete copy. The
// file holds the bytes that the remote sent, without the transfer padding.
//
// After a cancellation it tells the remote to stop and waits for silence, so
// it can take some seconds to return.
func (r *Remote) Backup(ctx context.Context, path string) error {
	var data []byte
	var err error
	// The remote does not send a damaged block again, so a retry starts again.
	for range backupTries {
		data, err = r.upload(ctx)
		if err == nil || ctx.Err() != nil {
			break
		}
	}
	if err != nil {
		return fmt.Errorf("classic: the backup failed, so %s is unchanged: %w", path, err)
	}
	return ccf.WriteChecked(path, data, nil, checkComplete)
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

func (r *Remote) upload(ctx context.Context) ([]byte, error) {
	status, err := r.status(ctx)
	if err != nil {
		return nil, err
	}
	if err := r.command(ctx, "ul ccf"); err != nil {
		return nil, err
	}
	data, err := r.receive(ctx, status.Size)
	if err != nil {
		r.abort()
		return nil, err
	}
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
			reply, err = r.readLine(ctx)
		}
		if err == nil || ctx.Err() != nil {
			break
		}
	}
	if err != nil {
		return nil, fmt.Errorf("classic: %s: %w", command, err)
	}
	match := form.FindStringSubmatch(reply)
	if match == nil {
		return nil, fmt.Errorf("classic: %s: the reply %q is not valid", command, reply)
	}
	return match, nil
}

// command wakes the remote and sends a command.
func (r *Remote) command(ctx context.Context, command string) error {
	if err := r.wake(ctx); err != nil {
		return err
	}
	return r.send([]byte(command + "\r")...)
}

// wake makes the remote ready for a command.
func (r *Remote) wake(ctx context.Context) error {
	if err := r.port.ResetInputBuffer(); err != nil {
		return err
	}
	// Majoor reports that a break wakes the remote with its screen on or off,
	// and that a byte works only with the screen off. Tonto sends bytes.
	if err := r.port.Break(breakTime); err != nil {
		return err
	}
	answer, err := r.readByte(ctx, replyTime)
	if err != nil {
		return err
	}
	// Majoor lists "!" and "*". Only Tonto accepts "~".
	if !strings.ContainsRune("!*~", rune(answer)) {
		return fmt.Errorf("the answer to the wake signal is 0x%02x, so this is not a Classic remote", answer)
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(settleTime):
	}
	// A remote sends another "!" when its cable is plugged in.
	return r.port.ResetInputBuffer()
}

// readLine reads a reply without its CR and LF. A reply without an LF is an
// error, because a cut number looks like a valid one.
func (r *Remote) readLine(ctx context.Context) (string, error) {
	var line []byte
	for len(line) < maxReply {
		b, err := r.readByte(ctx, replyTime)
		if err != nil {
			return "", err
		}
		if b == '\n' {
			return strings.TrimSuffix(string(line), "\r"), nil
		}
		line = append(line, b)
	}
	return "", fmt.Errorf("the reply is longer than %d bytes", maxReply)
}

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
			return err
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
	return err
}
