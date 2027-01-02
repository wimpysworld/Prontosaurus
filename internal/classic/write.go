package classic

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// restartTime is our own limit. Majoor measured 13 seconds for a restart with
// a small configuration, and no source gives a time for a large one.
const restartTime = time.Minute

// Model is the remote that the owner selects. The zero value is not a model.
type Model string

// The models that Write accepts.
const (
	TS1000  Model = "TS1000"
	RU890   Model = "RU890"
	TSU2000 Model = "TSU2000"
	RU940   Model = "RU940"
	RU970   Model = "RU970"
	TSU6000 Model = "TSU6000"
)

// target is what a model needs from a file.
type target struct {
	model  Model
	code   uint32
	memory int // In bytes.
}

// The values come from Tonto, except the memory of the TSU2000. Tonto has 960
// KiB for it, and 940 is the lower of the two published values.
var targets = []target{
	{TS1000, ccf.CapabilityGrey, 380 * 1024},
	{RU890, ccf.CapabilityGrey, 380 * 1024},
	{TSU2000, ccf.CapabilityTSU2000, 940 * 1024},
	{RU940, ccf.CapabilityGrey, ccf.RU940Memory},
	{RU970, ccf.CapabilityColor, ccf.RU970Memory},
	{TSU6000, ccf.CapabilityColor, ccf.TSU6000Memory},
}

// Stage is the part of Write or Restore that runs.
type Stage int

// The stages. Checking comes before the question and after it. Nothing is written
// before Sending, and nothing stops the work from there on.
const (
	Checking Stage = iota
	Confirming
	BackingUp // Only Write, when the owner wants a backup.
	Sending
	Restarting
)

// Target is what a write replaces, for the question to the owner.
type Target struct {
	Model   Model
	Code    uint32 // The capability code of the file and of the remote.
	Status         // What the remote holds. Zero for SendAgain and Restore.
	NewSize int
}

var (
	// ErrDeclined tells that the owner did not confirm. Nothing was written.
	ErrDeclined = errors.New("the owner did not confirm")
	// ErrModel tells that the remote reports another capability code than the
	// file has. Nothing was written.
	ErrModel = errors.New("the file is for another model than this remote")
	// ErrChanged tells that the remote reports another configuration, or a new
	// change, after the question to the owner. Nothing was written.
	ErrChanged = errors.New("the remote or its configuration changed after the question")
)

// UncertainError reports a failure after the write command went out. The remote
// can hold the old configuration, the new one, or neither.
type UncertainError struct {
	Backup string // The path of the backup of this write, or empty.
	Err    error
}

func (e *UncertainError) Error() string {
	backup := "This write made no backup."
	if e.Backup != "" {
		backup = "The backup is " + e.Backup + "."
	}
	return fmt.Sprintf("classic: the state of the remote is uncertain, so do not assume that it holds the old or the new configuration. %s The cause: %v", backup, e.Err)
}

func (e *UncertainError) Unwrap() error { return e.Err }

// WriteModels returns the models that Write accepts for this file. Without one,
// the error tells the reason.
func WriteModels(data []byte) ([]Model, error) {
	f, err := ccf.Decode(data)
	if err != nil {
		return nil, err
	}
	// Encode returns the faults from Validate, and a wrong checksum is one.
	if _, err := f.Encode(); err != nil {
		return nil, err
	}
	code, limit := f.Header.Capability, 0
	if (code == ccf.CapabilityGrey || code == ccf.CapabilityTSU2000) && !f.HasTimers() {
		return nil, errors.New("the file has the early header without timers, and a write does not support it")
	}
	var models []Model
	for _, t := range targets {
		if t.code != code {
			continue
		}
		limit = max(limit, t.memory)
		if len(data) <= t.memory {
			models = append(models, t.model)
		}
	}
	switch {
	case limit == 0:
		return nil, fmt.Errorf("a write does not support the model code 0x%08x of the file", code)
	case models == nil:
		return nil, fmt.Errorf("the file has %d bytes, and the largest model with its code holds %d", len(data), limit)
	}
	return models, nil
}

// Write replaces the whole configuration of the remote with data. It calls
// confirm with what the remote holds now. The answer has the path for a new
// backup, or an empty path for no backup. The path must not exist, so that the
// backup replaces no file.
//
// A nil error means that the remote restarted and reported the new
// configuration. The status is then the new one, or zero when the remote did not
// tell it. An *UncertainError means that the write command went out, but the
// result is not known. After any other error, nothing was written. A
// cancellation has no effect after the write command, because half a
// configuration is worse than either one.
func (r *Remote) Write(ctx context.Context, data []byte, model Model, progress func(s Stage, done, total int), confirm func(Target) (backup string, yes bool)) (Status, error) {
	// The caller cannot change this copy after the checks.
	data = bytes.Clone(data)
	r.log.Add("write %d bytes to a %s", len(data), model)
	backup, err := r.prepareWrite(ctx, data, model, progress, confirm)
	if err != nil {
		return Status{}, r.nothingWritten(err)
	}
	return r.replace(ctx, data, backup, progress)
}

// SendAgain sends the file of a write that ended with an *UncertainError. It
// does not read the configuration in the remote, which can be damaged. It follows
// the rules of Write in all other points.
func (r *Remote) SendAgain(ctx context.Context, data []byte, model Model, progress func(s Stage, done, total int), confirm func(Target) bool) (Status, error) {
	data = bytes.Clone(data)
	r.log.Add("send %d bytes to a %s again", len(data), model)
	progress(Checking, 0, 0)
	if err := r.checkFile(data, model); err != nil {
		return Status{}, r.nothingWritten(err)
	}
	return r.overwrite(ctx, data, model, "", progress, confirm)
}

// Restore is SendAgain with a backup. It accepts each file that a remote of this
// model held.
func (r *Remote) Restore(ctx context.Context, model Model, backup string, progress func(s Stage, done, total int), confirm func(Target) bool) (Status, error) {
	r.log.Add("restore a %s from %q", model, filepath.Base(backup))
	progress(Checking, 0, 0)
	data, err := r.readBackup(backup, model)
	if err != nil {
		return Status{}, r.nothingWritten(err)
	}
	return r.overwrite(ctx, data, model, backup, progress, confirm)
}

func (r *Remote) nothingWritten(err error) error {
	r.log.Add("nothing was written")
	return fmt.Errorf("classic: nothing was written: %w", err)
}

// checkFile refuses a file that Write must not send to this model.
func (r *Remote) checkFile(data []byte, model Model) error {
	models, err := WriteModels(data)
	if err == nil && !slices.Contains(models, model) {
		err = fmt.Errorf("the file with %d bytes does not fit the model %q", len(data), model)
	}
	if err != nil {
		r.log.Add("the file is refused: %s", copyFault(err))
	}
	return err
}

// prepareWrite does all of Write that comes before the write command. It returns
// the path of the backup, or an empty path without one.
func (r *Remote) prepareWrite(ctx context.Context, data []byte, model Model, progress func(s Stage, done, total int), confirm func(Target) (string, bool)) (string, error) {
	progress(Checking, 0, 0)
	if err := r.checkFile(data, model); err != nil {
		return "", err
	}
	code := binary.BigEndian.Uint32(data[36:]) // Decode checked the header.
	before, err := r.identifyAs(ctx, code)
	if err != nil {
		return "", err
	}
	progress(Confirming, 0, 0)
	backup, yes := confirm(Target{model, code, before.Status, len(data)})
	if err := r.answered(yes); err != nil {
		return "", err
	}
	// The owner can connect or change a remote before the answer.
	progress(Checking, 0, 0)
	if err := r.unchanged(ctx, code, before.Status); err != nil {
		return "", err
	}
	if backup == "" {
		r.log.Add("the owner wants no backup")
		return "", nil
	}

	if _, err := os.Lstat(backup); !errors.Is(err, fs.ErrNotExist) {
		if err == nil {
			err = &fs.PathError{Op: "backup", Path: backup, Err: fs.ErrExist}
		}
		r.log.Add("the path of the backup is refused: %s", saveFault(err))
		return "", err
	}
	if err := r.backUp(ctx, backup, ccf.WriteNew, func(done, total int) { progress(BackingUp, done, total) }); err != nil {
		return "", err
	}
	if _, err := r.readBackup(backup, model); err != nil {
		return "", err
	}
	progress(Checking, 0, 0)
	// The backup cleared the dirty flag, so a new one tells of a later change.
	before.Dirty = false
	return backup, r.unchanged(ctx, code, before.Status)
}

// unchanged identifies the remote again, and refuses another status.
func (r *Remote) unchanged(ctx context.Context, code uint32, before Status) error {
	now, err := r.identifyAs(ctx, code)
	if err != nil {
		return err
	}
	if now.Status != before {
		r.log.Add("the remote has another status than before")
		return ErrChanged
	}
	return nil
}

// overwrite sends data to a remote whose configuration can be damaged, so it asks
// the remote only for its capability codes. The backup is for the error.
func (r *Remote) overwrite(ctx context.Context, data []byte, model Model, backup string, progress func(s Stage, done, total int), confirm func(Target) bool) (Status, error) {
	code := binary.BigEndian.Uint32(data[36:]) // Decode checked the header.
	err := r.checkCodes(ctx, code)
	if err == nil {
		progress(Confirming, 0, 0)
		err = r.answered(confirm(Target{Model: model, Code: code, NewSize: len(data)}))
	}
	if err == nil {
		progress(Checking, 0, 0)
		err = r.checkCodes(ctx, code) // The owner can connect another remote before the answer.
	}
	if err != nil {
		return Status{}, r.nothingWritten(err)
	}
	return r.replace(ctx, data, backup, progress)
}

// readBackup reads a file that Restore can send to this model. It accepts a
// fault that only Validate finds, because the remote held the file with it.
// Write uses it too, so that it never replaces what Restore cannot bring back.
func (r *Remote) readBackup(path string, model Model) ([]byte, error) {
	data, err := ccf.ReadRegular(path, maxSize+1)
	if err != nil {
		r.log.Add("cannot read the backup: %s", saveFault(err))
		return nil, err
	}
	if err = checkComplete(data); err == nil {
		code := binary.BigEndian.Uint32(data[36:])
		if !slices.ContainsFunc(targets, func(t target) bool {
			return t.model == model && t.code == code && len(data) <= t.memory
		}) {
			err = fmt.Errorf("its model code 0x%08x or its size of %d bytes does not fit the model %q", code, len(data), model)
		}
	}
	if err != nil {
		r.log.Add("the backup is refused: %s", copyFault(err))
		return nil, fmt.Errorf("the backup %s cannot go back to the remote: %w", path, err)
	}
	return data, nil
}

func (r *Remote) answered(yes bool) error {
	if !yes {
		r.log.Add("the owner did not confirm")
		return ErrDeclined
	}
	r.log.Add("the owner confirmed")
	return nil
}

// identifyAs identifies a remote that must have this capability code.
func (r *Remote) identifyAs(ctx context.Context, code uint32) (*Identity, error) {
	id, err := r.Identify(ctx)
	if err != nil {
		return nil, err
	}
	return id, r.matchCodes(append(id.Capabilities, id.Possible), code)
}

// checkCodes is identifyAs without the status, for a damaged configuration.
func (r *Remote) checkCodes(ctx context.Context, code uint32) error {
	capable, possible, err := r.capability(ctx)
	if err != nil {
		return err
	}
	return r.matchCodes(append(capable, possible), code)
}

// matchCodes compares every code. Tonto compares the file with "possible ccf"
// only. Majoor reads the codes as sizes. No source explains the two codes of
// "cap ccf", so a code that differs is ambiguous.
func (r *Remote) matchCodes(codes []uint32, code uint32) error {
	for _, c := range codes {
		if c != code {
			r.log.Add("the file has the model code 0x%08x, and the remote reports 0x%08x", code, c)
			return fmt.Errorf("%w: the remote reports the model code 0x%08x, and the file has 0x%08x", ErrModel, c, code)
		}
	}
	return nil
}

// replace sends the configuration after all checks. Only this function sends
// the write command, and it sends it once, because a failure leaves the remote
// in an unknown state.
func (r *Remote) replace(ctx context.Context, data []byte, backup string, progress func(s Stage, done, total int)) (Status, error) {
	err := r.wake(ctx)
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		r.log.Add("no write command: %v", err)
		return Status{}, r.nothingWritten(err)
	}
	if err := r.download(context.WithoutCancel(ctx), data, progress); err != nil {
		r.log.Add("the state of the remote is uncertain: %v", err)
		return Status{}, &UncertainError{backup, err}
	}
	r.log.Add("the remote loaded the new configuration")
	status, err := r.status(ctx)
	if err != nil { // The write worked, so this is not a failure.
		r.log.Add("the new status is not known: %v", err)
	}
	return status, nil
}

func (r *Remote) download(ctx context.Context, data []byte, progress func(s Stage, done, total int)) error {
	r.log.Add("send %q", "dl ccf")
	progress(Sending, 0, len(data))
	err := r.send([]byte("dl ccf\r")...)
	if err == nil {
		err = r.sendBlocks(ctx, data, func(done int) { progress(Sending, done, len(data)) })
	}
	if err != nil {
		r.abort()
		return err
	}
	// Do not abort after this point, because the remote can be in its restart.
	// Majoor found that the remote answers the first EOT with a NAK.
	if err := r.deliver(ctx, eot); err != nil {
		return fmt.Errorf("the end of the transfer: %w", err)
	}
	r.log.Add("the remote confirmed the end of the transfer")
	progress(Restarting, 0, 0)
	if err := r.awaitRestart(ctx); err != nil {
		return fmt.Errorf("the remote received all data, but did not confirm the new configuration: %w", err)
	}
	return nil
}

// awaitRestart waits for the end of the restart that follows a transfer. Majoor
// shows this text, and then a "!" on a new line, only after a new configuration.
func (r *Remote) awaitRestart(ctx context.Context) error {
	var output []byte
	defer func() { r.logRestart(output) }()
	for deadline := time.Now().Add(restartTime); ; {
		b, err := r.readByte(ctx, time.Until(deadline))
		if err != nil {
			return err
		}
		output = append(output, b)
		if bytes.HasSuffix(output, []byte("\n\r!")) && bytes.Contains(output, []byte("freshly loaded CCF")) {
			return nil
		}
	}
}

// logRestart logs the text of a restart, because another firmware can have
// another text. A line about the configuration holds its version, which is
// content.
func (r *Remote) logRestart(output []byte) {
	const limit = 60 // The text in the specification has 41 lines.
	lines := strings.FieldsFunc(string(output), func(c rune) bool { return c == '\n' || c == '\r' })
	r.log.Add("the restart gave %d bytes in %d lines", len(output), len(lines))
	for _, line := range lines[:min(len(lines), limit)] {
		if i := strings.Index(line, "_CCF"); i >= 0 {
			line = line[:i] + "_CCF (not in this log)"
		}
		r.log.Add("restart %s", quote([]byte(line)))
	}
}
