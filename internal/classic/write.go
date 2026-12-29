package classic

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// restartTime is our own limit. Majoor measured 13 seconds for a restart with
// a small configuration, and no source gives a time for a large one.
const restartTime = time.Minute

// Model is the remote that the owner selects. The zero value is not a model.
type Model string

// The models that ccf supports.
const (
	RU940   Model = "RU940"
	RU970   Model = "RU970"
	TSU6000 Model = "TSU6000"
)

// UncertainError reports that Write failed after it sent the write command. The
// remote can hold the old configuration, the new one, or neither.
type UncertainError struct {
	Backup string // The path of the backup.
	Err    error
}

func (e *UncertainError) Error() string {
	return fmt.Sprintf("classic: the state of the remote is uncertain, so do not assume that it holds the old or the new configuration. The backup is %s. The cause: %v", e.Backup, e.Err)
}

func (e *UncertainError) Unwrap() error { return e.Err }

// Write replaces the whole configuration of the remote with data. The backup is
// the path of a file from Backup, and it must match the remote now. Write calls
// confirm after these checks, with a question that names what it replaces, and
// then makes sure that the same configuration is still on the remote.
//
// A nil error means that the remote restarted and reported the new
// configuration. An *UncertainError means that the write command went out, but
// the result is not known. After any other error, nothing was written.
func (r *Remote) Write(ctx context.Context, data []byte, model Model, backup string, confirm func(question string) bool) error {
	// The caller cannot change this copy after the checks.
	data = bytes.Clone(data)
	err := r.checkWrite(ctx, data, model, backup, confirm)
	if err == nil {
		err = r.wake(ctx)
	}
	if err != nil {
		return fmt.Errorf("classic: nothing was written: %w", err)
	}
	if err := r.download(ctx, data); err != nil {
		return &UncertainError{backup, err}
	}
	return nil
}

func (r *Remote) checkWrite(ctx context.Context, data []byte, model Model, backup string, confirm func(string) bool) error {
	code, err := checkFile(data, model)
	if err != nil {
		return err
	}
	id, err := r.Identify(ctx)
	if err != nil {
		return err
	}
	// Tonto compares the code in the file with "possible ccf" only. Majoor reads
	// the codes as sizes. No source explains the two codes of "cap ccf", so a
	// code that differs is ambiguous.
	for _, c := range append(id.Capabilities, id.Possible) {
		if c != code {
			return fmt.Errorf("the remote reports the model code 0x%08x, and the file has 0x%08x", c, code)
		}
	}
	size, err := r.checkBackup(ctx, backup)
	if err != nil {
		return fmt.Errorf("the backup %s: %w", backup, err)
	}
	question := fmt.Sprintf("Replace the whole configuration on the %s (%d bytes, dated %s %s) with the new one of %d bytes? The backup is %s.",
		model, size, id.Date, id.Time, len(data), backup)
	if confirm == nil || !confirm(question) {
		return errors.New("the owner did not confirm")
	}
	// The owner can connect another remote before the answer.
	if _, err := r.checkBackup(ctx, backup); err != nil {
		return fmt.Errorf("the backup %s, after the confirmation: %w", backup, err)
	}
	return nil
}

// checkFile checks the file for this model and returns its capability code.
func checkFile(data []byte, model Model) (uint32, error) {
	f, err := ccf.Decode(data)
	if err != nil {
		return 0, err
	}
	// Encode returns the faults from Validate, and a wrong checksum is one.
	if _, err := f.Encode(); err != nil {
		return 0, err
	}
	var code uint32
	var memory int
	switch model {
	case RU940:
		code, memory = ccf.CapabilityGrey, ccf.RU940Memory
	case RU970:
		code, memory = ccf.CapabilityColor, ccf.RU970Memory
	case TSU6000:
		code, memory = ccf.CapabilityColor, ccf.TSU6000Memory
	default:
		return 0, fmt.Errorf("%q is not a supported model", model)
	}
	if f.Header.Capability != code {
		return 0, fmt.Errorf("the file has the model code 0x%08x, so it is not for the %s", f.Header.Capability, model)
	}
	if code == ccf.CapabilityGrey && !f.HasTimers() {
		return 0, fmt.Errorf("the file has a header without timers, which is not supported for the %s", model)
	}
	if len(data) > memory {
		return 0, fmt.Errorf("the file has %d bytes, and the %s holds %d", len(data), model, memory)
	}
	return code, nil
}

// checkBackup reads the remote again and compares every byte, because an equal
// size and date do not prove equal data. It returns the size of the backup.
func (r *Remote) checkBackup(ctx context.Context, path string) (int, error) {
	saved, err := os.ReadFile(path) //nolint:gosec // The owner chose the path.
	if err != nil {
		return 0, err
	}
	if err := checkComplete(saved); err != nil {
		return 0, err
	}
	current, err := r.upload(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("cannot compare it with the remote: %w", err)
	}
	if !bytes.Equal(saved, current) {
		return 0, errors.New("it differs from the configuration on the remote. Make a new backup")
	}
	return len(saved), nil
}

// download sends the write command and the configuration. Only Write calls it,
// after every check. It never sends the command again, because a failure leaves
// the remote in an unknown state.
func (r *Remote) download(ctx context.Context, data []byte) error {
	err := r.send([]byte("dl ccf\r")...)
	if err == nil {
		err = r.sendBlocks(ctx, data)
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
	if err := r.awaitRestart(ctx); err != nil {
		return fmt.Errorf("the remote received all data, but did not confirm the new configuration: %w", err)
	}
	return nil
}

// awaitRestart waits for the end of the restart that follows a transfer. Majoor
// shows this text, and then a "!" on a new line, only after a new configuration.
func (r *Remote) awaitRestart(ctx context.Context) error {
	var output []byte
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
