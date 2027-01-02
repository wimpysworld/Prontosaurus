package ng

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"
)

var (
	// ErrNoSignal tells that the remote learned no code.
	ErrNoSignal = errors.New("the remote learned no code")
	// ErrLearns tells that the remote did not report the end of a learn. It can
	// still wait for a signal, and no command stops that.
	ErrLearns = errors.New("the remote did not report the end of the learn")
)

const (
	// learnTime is the longest wait for a signal. The remote has a limit of its own,
	// which we do not know. The Philips editor waits about 20 s.
	learnTime = time.Minute
	// codeStart is the first byte of a learned code in a file. The remote leaves it
	// out, and secondByte follows it.
	codeStart, secondByte = 0x00, 0x0f
)

// learnEnd is what the remote sends after a learn. The number is the count of
// bytes, of which the remote can hold 255.
var learnEnd = regexp.MustCompile(`^(?:FAILED 0|SUCCESS ([0-9]{1,3}))\s+$`)

// Learn lets a grey remote learn the code that another remote sends to it, and
// returns the code as a file holds it. The remote keeps nothing. It calls waits when
// the remote is ready for the signal. That function must return at once.
//
// The end of the context stops only our wait, because no command stops a learn. The
// bytes of the code are in the log.
//
// The steps come from the firmware App. 3.9.8 of an RU960 in an emulator without an
// infrared processor. No real remote has confirmed them.
func (r *Remote) Learn(ctx context.Context, waits func()) ([]byte, error) {
	if r.family != Grey { // A reply of 64 bytes breaks the rule of bulkPacket.
		return nil, ErrFamily
	}
	if err := r.wake(ctx); err != nil {
		return nil, err
	}
	reply, err := r.query(ctx, gpid)
	if err != nil {
		return nil, err
	}
	if _, err := parseModel(reply, r.family); err != nil {
		return nil, err
	}
	answer, err := r.ask(ctx, learn)
	if err == nil && string(answer) == nak { // It did not start. See query.
		answer, err = r.ask(ctx, learn)
	}
	if err != nil {
		return nil, err
	}
	const ack = "ACK\n\r"
	if len(answer) == 0 {
		return nil, fmt.Errorf("ng: %s: %w", learn, ErrNoAnswer)
	}
	if len(answer) < len(ack) || string(answer[:len(ack)]) != ack {
		return nil, errors.New("ng: the remote refuses to learn a code")
	}
	end := answer[len(ack):]
	if len(end) == 0 {
		waits()
		if end, err = r.receive(ctx, learnTime); err != nil {
			return nil, err
		}
		r.log.Add("then %s", quote(end))
	}
	if len(end) == 0 {
		return nil, fmt.Errorf("ng: %w", ErrLearns)
	}
	found := learnEnd.FindSubmatch(end)
	if found == nil {
		return nil, errors.New("ng: the end of the learn has an unknown form")
	}
	size, _ := strconv.Atoi(string(found[1])) // It is 0 after FAILED.
	if size == 0 {
		return nil, fmt.Errorf("ng: %w", ErrNoSignal)
	}
	return r.collect(ctx, size)
}

// collect asks for the learned code.
func (r *Remote) collect(ctx context.Context, size int) ([]byte, error) {
	r.learned = true
	err := r.send(collect)
	r.learned = false
	if err != nil {
		return nil, err
	}
	code, err := r.receive(ctx, answerTime)
	r.log.Add("the learned code has %d bytes: % x", len(code), code)
	if err != nil {
		return nil, err
	}
	if len(code) != size {
		return nil, fmt.Errorf("ng: the remote sent %d bytes of a code of %d", len(code), size)
	}
	if code[0] == secondByte {
		code = append([]byte{codeStart}, code...)
	}
	return code, nil
}
