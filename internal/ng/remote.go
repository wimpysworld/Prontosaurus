// Package ng identifies a Pronto NG remote over USB, copies its configuration to a
// file, and writes such a file back. It sends only the commands and the frames of a
// fixed list. Only Restore and Rescue can send those that erase or write, and only
// in the memory of the configuration. The list has none for the firmware.
//
// Identify changes nothing on the remote. A backup has two effects: a grey remote
// restarts after it and can lose the time of its clock, and a colour remote
// writes a block again when it corrects a bit error in it.
//
// The steps of Restore and Rescue come from tests with the original firmware of an
// RU960, an RU980 and a TSU7000 in an emulator. A write has worked with a real RU980.
// No real remote has confirmed Rescue, or a write to an RU960.
//
// The protocol comes from an analysis of the Philips software. A real RU960, RU980
// and TSU7000 passed Identify and Back Up. The other models can answer in another
// way, so an unexpected reply is refused and its text is in the log.
package ng

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/wimpysworld/Prontosaurus/internal/session"
)

const (
	// pollTime limits one read, and so the delay of a cancellation.
	pollTime = 100 * time.Millisecond
	// answerTime is the longest wait for the first byte of a reply.
	answerTime = time.Second
	// quietTime is the silence that ends a reply. A grey remote needs only about
	// 30 ms, but a longer wait cannot cut a reply.
	quietTime = 100 * time.Millisecond

	tries    = 2    // For the first command, and for a query without an answer.
	maxReply = 4096 // Far more than a reply can need.
)

// The errors that a person can correct.
var (
	// ErrPermission is an error of Open: the person cannot use the device.
	ErrPermission = errors.New("no permission to use the remote")
	// ErrBusy is an error of Open: another program or driver has the device.
	ErrBusy = errors.New("another program uses the remote")
	// ErrGone is an error of Open: the device is not connected now.
	ErrGone = errors.New("the remote is not connected")
	// ErrNoAnswer tells that the remote sent nothing.
	ErrNoAnswer = errors.New("the remote did not answer")
	// ErrLost tells that the device went away during the session.
	ErrLost = errors.New("the connection to the remote is lost")
	// ErrCable tells that a colour remote keeps a command back until the next one
	// comes. Only a new connection of its USB cable ends this.
	ErrCable = errors.New("the USB connection of the remote needs a new start")
)

// command is a text that the remote takes. The constants are the only commands
// that send accepts, because other commands erase or restart a remote.
type command string

// nak is the complete reply to an unknown command.
const nak = "NAK\n\r"

const (
	dummy command = "DUMMY\n" // It has this extra LF.
	gpid  command = "GPID"    // The model.
	gblv  command = "GBLV"    // The battery.
	gbov  command = "GBOV"    // The maker, only for a colour remote.
	gcfi  command = "GCFI"    // The configuration of a grey remote.
	gvcf  command = "GVCF"    // The configuration of a colour remote.
	gapv  command = "GAPV"    // The firmware.

	// These two start the read mode of a backup.
	ulcf   command = "ULCF"    // Only for a grey remote. It restarts a colour one.
	parkUp command = "PARK UP" // Only for a colour remote.

	// parkDown starts the write mode of a colour remote. send accepts it only when
	// writeMode allows it. Without it, a write can hang the remote.
	parkDown command = "PARK DN"
	// dlcf erases the configuration of a grey remote and starts its write mode. The
	// same rule holds. With a wrong size in the remote, it erases other data too.
	dlcf command = "DLCF"

	// learn lets a grey remote learn an infrared code. The remote stores nothing.
	learn command = "LEAR B"
	// collect asks for that code. send accepts it only when a code is there.
	collect command = "ACK"
)

// commands returns the commands that a remote of the family can get.
func (f Family) commands() []command {
	if f == Colour {
		return []command{dummy, gpid, gblv, gbov, gapv, gvcf, parkUp}
	}
	return []command{dummy, gpid, gblv, gapv, gcfi, ulcf, learn}
}

// Remote is a connection to a remote. It is not safe for concurrent use.
type Remote struct {
	stream stream
	family Family
	log    *session.Log
	write  writeMode
	build  string // From the last frameContact.
	// learned tells that the remote reported a learned code and waits for collect.
	learned bool
	// holds tells that a colour remote answered the last query only after its second
	// send. After a restart, its firmware can read the wrong one of its two USB
	// buffers. It then keeps each command back until the next one comes.
	holds bool
}

// Open checks the descriptors of a device and opens it. A grey remote gets the
// settings of its connection, and no remote gets a command. The log gets a line
// for each event of the session.
func Open(d Device, log *session.Log) (*Remote, error) {
	log.Add("open %q, USB ID %s, %s family", d.Path, d.ID, d.Family)
	s, err := open(d, log)
	if err != nil {
		log.Add("the remote did not open: %v", err)
		return nil, err
	}
	return &Remote{stream: s, family: d.Family, log: log}, nil
}

func open(d Device, log *session.Log) (stream, error) {
	found, err := describe(d)
	if err != nil {
		return nil, err
	}
	log.Add("the device has %s", found)
	if err := found.check(); err != nil {
		return nil, err
	}
	return connect(d, found)
}

// Close closes the device.
func (r *Remote) Close() error {
	r.log.Add("close the remote")
	return r.stream.close()
}

// headColour is the size of the header before the configuration of a colour
// remote. The remote adds it to the size, but not to the largest size.
const headColour = 56

// Identity is what a remote reports about itself.
type Identity struct {
	Model   string
	Family  Family
	Battery int   // From 0 to 6, or -1 when it is not known.
	Size    int64 // Of the configuration in bytes. It is -1 when it is not known.
	// Largest is the largest size of a configuration in bytes, or 0 when it is not
	// known. For a colour remote, it does not count the header.
	Largest  int64
	Firmware string // Such as "App. 3.9.12", or empty when it is not known.

	Boot  string // The version of the boot loader. Only for a colour remote.
	Start int64  // The address of the configuration. Only for a colour remote.
	Made  string // The date and the time of the configuration. Only for a grey remote.
}

// Identify asks the remote for its model, its battery, its configuration and its
// firmware.
func (r *Remote) Identify(ctx context.Context) (*Identity, error) {
	if err := r.wake(ctx); err != nil {
		return nil, err
	}
	id := &Identity{Family: r.family, Battery: -1, Size: -1}
	if r.family == Colour {
		reply, err := r.query(ctx, gbov)
		if err != nil {
			return nil, err
		}
		if err := checkMaker(reply); err != nil {
			return nil, err
		}
		id.Boot = bootForm.FindString(reply)
	}
	reply, err := r.query(ctx, gpid)
	if err != nil {
		return nil, err
	}
	if id.Model, err = parseModel(reply, r.family); err != nil {
		return nil, err
	}
	if reply, err = r.query(ctx, gblv); err != nil {
		return nil, err
	}
	if refused(reply) {
		return nil, errors.New("ng: the remote refuses the question about its battery")
	}
	if level, err := parseBattery(reply); err != nil {
		r.log.Add("the battery number is not known: %v", err)
	} else {
		id.Battery = level
	}
	question := gcfi
	if r.family == Colour {
		question = gvcf
	}
	reply, err = r.query(ctx, question)
	if err != nil && !errors.Is(err, ErrNoAnswer) {
		return nil, err
	}
	if err == nil && r.family == Colour && strings.TrimSpace(reply) == "ACK" {
		// The remote probably sends ACK alone, so the numbers can come late.
		rest, failed := r.receive(ctx, answerTime)
		if failed != nil {
			return nil, failed
		}
		r.log.Add("then %s", quote(rest))
		reply += string(rest)
	}
	if err == nil {
		err = id.parseSize(reply)
	}
	if err != nil {
		r.log.Add("the size of the configuration is not known: %v", err)
		return id, nil // A late part of that reply must not become the reply to GAPV.
	}
	reply, err = r.query(ctx, gapv)
	if err != nil && !errors.Is(err, ErrNoAnswer) {
		return nil, err
	}
	if found := appForm.FindStringSubmatch(reply); found != nil {
		id.Firmware = found[1]
	}
	return id, nil
}

// wake sends the first command of a session and checks its answer.
func (r *Remote) wake(ctx context.Context) error {
	err := ErrNoAnswer
	for range tries {
		old, failed := r.receive(ctx, quietTime)
		if failed != nil {
			return failed
		}
		if len(old) > 0 {
			r.log.Add("discard %d bytes", len(old))
		}
		reply, failed := r.ask(ctx, dummy)
		if failed != nil {
			return failed
		}
		if len(reply) > 0 {
			if reply[0] == 'N' {
				return nil
			}
			err = errors.New("ng: the first answer does not start with the letter N")
		}
	}
	return err
}

// query sends a command and returns its reply. It asks again when nothing came.
// It also asks a grey remote again after a NAK, one time. That remote ends a
// command at the CR, so the LF can become a part of the next command.
func (r *Remote) query(ctx context.Context, c command) (string, error) {
	again := r.family == Grey
	for try := range tries {
		r.holds = r.family == Colour && try > 0
		reply, err := r.ask(ctx, c)
		if err == nil && again && string(reply) == nak {
			again = false
			reply, err = r.ask(ctx, c)
		}
		if err != nil || len(reply) > 0 {
			return string(reply), err
		}
	}
	return "", fmt.Errorf("ng: %s: %w", c, ErrNoAnswer)
}

// ask sends a command once. The reply can be empty.
func (r *Remote) ask(ctx context.Context, c command) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := r.send(c); err != nil {
		return nil, err
	}
	reply, err := r.receive(ctx, answerTime)
	text := quote(reply)
	switch {
	case c == gcfi:
		text = quote(hideText(reply))
	case c == gapv && !appForm.Match(reply): // It can be a late part of the GCFI reply.
		text = fmt.Sprintf("of %d bytes with another text", len(reply))
	}
	r.log.Add("reply %s", text)
	if err != nil {
		r.log.Add("the read failed: %v", err)
	}
	return reply, err
}

// send and sendFrame are the only functions that write to a remote. It refuses
// each command that is not in the list of the family.
func (r *Remote) send(c command) error {
	list := r.family.commands()
	if r.write.allowed {
		list = append(list, map[Family]command{Colour: parkDown, Grey: dlcf}[r.family])
	}
	if r.learned {
		list = append(list, collect)
	}
	if !slices.Contains(list, c) {
		return fmt.Errorf("ng: %q is not a permitted command for the %s family", string(c), r.family)
	}
	r.log.Add("send %q", string(c))
	if err := r.stream.write([]byte(c + "\r\n")); err != nil {
		r.log.Add("the write failed: %v", err)
		return err
	}
	return nil
}

// receive collects what the remote sends until it is quiet. It returns nothing
// when the first byte does not come before the limit.
func (r *Remote) receive(ctx context.Context, limit time.Duration) ([]byte, error) {
	var reply []byte
	for deadline := time.Now().Add(limit); ; {
		if err := ctx.Err(); err != nil {
			return reply, err
		}
		left := time.Until(deadline)
		if left <= 0 {
			return reply, nil
		}
		part, err := r.stream.read(min(left, pollTime))
		if err != nil {
			return reply, err
		}
		if len(part) > 0 {
			reply = append(reply, part...)
			deadline = time.Now().Add(quietTime)
		}
		if len(reply) > maxReply {
			return reply, fmt.Errorf("ng: the remote sent more than %d bytes", maxReply)
		}
	}
}

// openItem is an item of a GCFI reply that the log can show: a number, a date or a
// version, with or without its label.
var openItem = regexp.MustCompile(`^\s*(?:ACK|NAK|(?:(?:Current_)?CF_[A-Za-z_]+ )?v?-?[0-9][0-9.:/]*)?\s*$`)

// hideText removes the other items from a GCFI reply, because one of them is a
// text of the owner. The text can be a number too, so its place always counts.
func hideText(reply []byte) []byte {
	const owner = 4
	items := bytes.Split(reply, []byte("\r"))
	for i, item := range items {
		if i == owner || !openItem.Match(item) {
			items[i] = fmt.Appendf(nil, "(%d bytes, not in this log)", len(item))
		}
	}
	return bytes.Join(items, []byte("\r"))
}

// quote returns a reply for the log. A report needs it, because nobody has seen a
// reply of each model.
func quote(reply []byte) string {
	const text, other = 512, 16
	for _, b := range reply {
		if (b < ' ' && b != '\r' && b != '\n') || b > '~' {
			return fmt.Sprintf("of %d bytes that are not text: % x", len(reply), reply[:min(len(reply), other)])
		}
	}
	if len(reply) > text {
		return fmt.Sprintf("%q and %d more bytes", reply[:text], len(reply)-text)
	}
	return fmt.Sprintf("%q", reply)
}
