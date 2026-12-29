// Package ng identifies a Pronto NG remote over USB. It sends only queries, and
// it changes nothing on the remote.
//
// Nothing here has run against a remote, and nobody has seen a real reply. The
// protocol comes from an analysis of the computer side only, so an unexpected
// reply is refused and its text is in the log.
package ng

import (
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
)

// command is a text that the remote takes. The constants are the only commands
// that send accepts, because other commands erase or restart a remote.
type command string

const (
	dummy command = "DUMMY\n" // It has this extra LF.
	gpid  command = "GPID"    // The model.
	gblv  command = "GBLV"    // The battery.
	gbov  command = "GBOV"    // The maker, only for a colour remote.
	gcfi  command = "GCFI"    // The configuration of a grey remote.
	gvcf  command = "GVCF"    // The configuration of a colour remote.
)

// Remote is a connection to a remote. It is not safe for concurrent use.
type Remote struct {
	stream stream
	family Family
	log    *session.Log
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
	return &Remote{s, d.Family, log}, nil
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

// Identity is what a remote reports about itself.
type Identity struct {
	Model   string
	Family  Family
	Battery int   // The scale is not known. It is -1 when the number is not known.
	Size    int64 // Of the configuration in bytes. It is -1 when it is not known.

	// Only for a colour remote with a known size.
	Start   int64 // The address of the configuration.
	Largest int64 // The largest size of a configuration in bytes.
}

// Identify asks the remote for its model, its battery and the size of its
// configuration.
func (r *Remote) Identify(ctx context.Context) (*Identity, error) {
	if err := r.wake(ctx); err != nil {
		return nil, err
	}
	if r.family == Colour {
		reply, err := r.query(ctx, gbov)
		if err != nil {
			return nil, err
		}
		if err := checkMaker(reply); err != nil {
			return nil, err
		}
	}
	reply, err := r.query(ctx, gpid)
	if err != nil {
		return nil, err
	}
	id := &Identity{Family: r.family, Battery: -1, Size: -1}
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

// query sends a command and returns its reply. It asks again only when nothing
// came.
func (r *Remote) query(ctx context.Context, c command) (string, error) {
	for range tries {
		reply, err := r.ask(ctx, c)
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
	r.log.Add("reply %s", quote(reply))
	if err != nil {
		r.log.Add("the read failed: %v", err)
	}
	return reply, err
}

// send is the only function that writes to a remote. It refuses each command
// that is not a constant of this package.
func (r *Remote) send(c command) error {
	if !slices.Contains([]command{dummy, gpid, gblv, gbov, gcfi, gvcf}, c) {
		return fmt.Errorf("ng: %q is not a permitted command", string(c))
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

// ownText finds the text in a GCFI reply that comes from the configuration.
var ownText = regexp.MustCompile(`CF_VersionString[^\r]*`)

// quote returns a reply for the log. Nobody has seen a real reply yet, so a
// report needs it, but without a text of the owner.
func quote(reply []byte) string {
	const text, other = 512, 16
	reply = ownText.ReplaceAll(reply, []byte("CF_VersionString (not in this log)"))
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
