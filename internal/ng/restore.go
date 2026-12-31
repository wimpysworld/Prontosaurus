package ng

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/wimpysworld/Prontosaurus/internal/session"
)

// Stage is a step of Restore.
type Stage int

// The steps of Restore, in their order. From Erasing on, nothing stops the work.
const (
	Checking   Stage = iota // Who the remote is, and whether the data fits it.
	BackingUp               // The remote as it is now, with two reads.
	Erasing                 // The configuration in the remote.
	Sending                 // The new configuration.
	Restarting              // The remote checks it.
	Comparing               // A read of the new configuration.
)

// The errors of Restore. After each of these, nothing was erased.
var (
	// ErrDeclined tells that the person said no.
	ErrDeclined = errors.New("the person declined the write")
	// ErrFamily tells that the data is of the other family.
	ErrFamily = errors.New("the data is of another kind of remote")
	// ErrData tells that the data is not a complete configuration.
	ErrData = errors.New("the data is not a complete configuration")
	// ErrTooLarge tells that the data does not fit in the remote.
	ErrTooLarge = errors.New("the data is too large for the remote")
	// ErrChanged tells that another remote or another configuration answered after
	// the backup.
	ErrChanged = errors.New("the remote or its configuration changed")
)

// ErrStarted is an error of Rescue: the remote reported its start, so nothing was
// erased.
var ErrStarted = errors.New("the remote started, so it needs no rescue")

// UncertainError tells that the write failed after the erase started, so the
// remote can be without a usable configuration.
type UncertainError struct {
	Err error
	// Silent tells that the remote is connected, but did not report its start, and
	// did not answer after that.
	Silent bool
}

func (e *UncertainError) Error() string {
	return "the write did not end as it should: " + e.Err.Error()
}

func (e *UncertainError) Unwrap() error { return e.Err }

// Target is what the person must know before the write.
type Target struct {
	Identity *Identity
	NewSize  int
	// Empty tells that the remote reports no configuration, so there is nothing to
	// back up.
	Empty bool
}

// Restorable is a remote that Restore accepts.
type Restorable struct {
	Model, Firmware, Boot string
	loader                uint32 // In the reply to frameContact.
	build                 string // The same. It also tells the model.
}

// restorable has each remote whose write was tested, with its own firmware in an
// emulator.
var restorable = []Restorable{
	{"RU980", "App. 3.8.17", "Boot V4.31", 431, "RU980 Mar  6 2007 17:35:25"},
}

// Restorables returns the remotes that Restore accepts.
func Restorables() []Restorable { return slices.Clone(restorable) }

const (
	// reachTime limits the tries to find the remote again. During a restart it can
	// go away for some seconds, and come back as a new device.
	reachTime  = 30 * time.Second
	reachPause = time.Second
	// readPause is before a second read of the new configuration. The remote can
	// still be busy when the first one fails.
	readPause = 5 * time.Second
)

// driver has the steps of Restore that depend on the family.
type driver struct {
	// check returns ErrFamily, ErrData or ErrTooLarge for data that must not go to
	// the remote.
	check func(id *Identity, data []byte) error
	// write replaces the configuration, and waits until the remote starts again. It
	// returns what a read must give now. Its error is an UncertainError from the
	// first erase on.
	write func(r *Remote, ctx context.Context, id *Identity, data []byte, progress func(s Stage, done, total int)) (want []byte, err error)
}

// drivers has each family that CanRestore can accept.
var drivers = map[Family]driver{
	Colour: {checkColour, (*Remote).writeColour},
}

// CanRestore returns the error that stops Restore for a remote, or nil. It is a
// *VersionError for a model or a firmware whose write was not tested.
func (id *Identity) CanRestore() error {
	at := slices.IndexFunc(restorable, func(known Restorable) bool { return known.Model == id.Model })
	switch {
	case at < 0:
		return &VersionError{strings.TrimSpace(id.Firmware + " of a " + id.Model)}
	case id.Size < 0:
		return errors.New("ng: a write needs the size of the configuration in the remote")
	case id.Firmware != restorable[at].Firmware:
		return &VersionError{id.Firmware}
	case id.Boot != restorable[at].Boot:
		return &VersionError{strings.TrimSpace(id.Firmware + " " + id.Boot)}
	case id.Battery < MinBattery || id.Battery > MaxBattery:
		return fmt.Errorf("ng: %w: a write needs %d or more, and the level is %d", ErrBattery, MinBattery, id.Battery)
	}
	return nil
}

// Restore replaces the configuration in the remote with data, which is the content
// of a file from Backup. It calls open for each session, because a remote can
// restart between them. After the checks, it calls confirm, which returns the path
// for the backup of what the remote holds now. It never sends the data again by
// itself.
//
// Restore calls progress at the start of each stage and after each part, with the
// total 0 when it is not known. That function must return at once, because a pause
// of 2 s ends the write.
//
// It returns the path of the backup, also with an error. It is empty when there is
// no backup. A FormError of Backup stops Restore before the erase, and the path is
// then that of the FormError.
//
// The error is nil only when a read of the remote gave the same data.
func Restore(ctx context.Context, open func() (*Remote, error), data []byte, log *session.Log, progress func(s Stage, done, total int), confirm func(Target) (backup string, yes bool)) (saved string, err error) {
	log.Add("restore %d bytes", len(data))
	progress(Checking, 0, 0)
	id, saved, err := saveOld(ctx, open, data, progress, confirm)
	if err != nil {
		reason := err
		if errors.Is(err, ErrSave) {
			reason = ErrSave // The text of err has the path. See save.
		}
		log.Add("the write does not start: %v", reason)
		return saved, err
	}
	want, err := replace(ctx, open, id, data, progress)
	var uncertain *UncertainError
	switch {
	case errors.As(err, &uncertain):
		log.Add("the write failed: %v", uncertain.Err)
		if uncertain.Silent {
			uncertain.Silent = silent(open)
			log.Add("the remote does not answer: %t", uncertain.Silent)
		}
		return saved, err
	case err != nil:
		log.Add("nothing was erased: %v", err)
		return saved, err
	}
	// The write is complete, so a cancellation cannot save anything now.
	if err := compareTwice(context.WithoutCancel(ctx), open, want, log, progress); err != nil {
		return saved, &UncertainError{Err: err}
	}
	log.Add("the remote holds the new configuration")
	return saved, nil
}

// saveOld does the checks, asks the person, and saves what the remote holds now.
func saveOld(ctx context.Context, open func() (*Remote, error), data []byte, progress func(s Stage, done, total int), confirm func(Target) (string, bool)) (id *Identity, saved string, err error) {
	r, err := open()
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = r.Close() }()
	id, err = r.Identify(ctx)
	if err != nil {
		return nil, "", err
	}
	if err := id.CanRestore(); err != nil {
		return nil, "", err
	}
	if err := drivers[id.Family].check(id, data); err != nil {
		return nil, "", err
	}
	path, yes := confirm(Target{Identity: id, NewSize: len(data), Empty: id.Size == 0})
	if !yes {
		return nil, "", ErrDeclined
	}
	if id.Size == 0 {
		return id, "", nil
	}
	progress(BackingUp, 0, 0)
	_, err = r.Backup(ctx, path, func(done, total int) { progress(BackingUp, done, total) })
	var unknown *FormError
	if errors.As(err, &unknown) {
		// check refuses this copy, so it could never go back to the remote.
		return nil, unknown.Path, err
	}
	if err != nil {
		return nil, "", err
	}
	return id, path, nil
}

// replace finds the remote again, and writes only when it is still as id tells.
func replace(ctx context.Context, open func() (*Remote, error), id *Identity, data []byte, progress func(s Stage, done, total int)) ([]byte, error) {
	r, now, err := reach(ctx, open)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	same := *now
	same.Battery = id.Battery // The level can change during the backup.
	if same != *id {
		return nil, ErrChanged
	}
	if err := now.CanRestore(); err != nil {
		return nil, err
	}
	return drivers[id.Family].write(r, ctx, now, data, progress)
}

// reach opens the remote and identifies it. It tries again, because the remote or
// the permission to use it can come late.
func reach(ctx context.Context, open func() (*Remote, error)) (*Remote, *Identity, error) {
	for deadline := time.Now().Add(reachTime); ; {
		r, err := open()
		if err == nil {
			var id *Identity
			if id, err = r.Identify(ctx); err == nil {
				return r, id, nil
			}
			_ = r.Close()
		}
		if stopped := ctx.Err(); stopped != nil {
			return nil, nil, stopped
		}
		if time.Until(deadline) <= 0 {
			return nil, nil, err
		}
		if err := pause(ctx, reachPause); err != nil {
			return nil, nil, err
		}
	}
}

// silent tells whether the remote is connected and does not answer.
func silent(open func() (*Remote, error)) bool {
	r, _, err := reach(context.Background(), open)
	if err == nil {
		_ = r.Close()
	}
	return errors.Is(err, ErrNoAnswer)
}

// compareTwice reads the new configuration, and reads it again only when the first
// read fails or differs. A read of a real remote can fail without a fault in the
// data.
func compareTwice(ctx context.Context, open func() (*Remote, error), want []byte, log *session.Log, progress func(s Stage, done, total int)) error {
	err := compare(ctx, open, want, progress)
	if err == nil {
		return nil
	}
	log.Add("the first comparison failed: %v", err)
	if err := pause(ctx, readPause); err != nil {
		return err
	}
	if err = compare(ctx, open, want, progress); err != nil {
		log.Add("the second comparison failed: %v", err)
	}
	return err
}

func compare(ctx context.Context, open func() (*Remote, error), want []byte, progress func(s Stage, done, total int)) error {
	progress(Comparing, 0, len(want))
	r, id, err := reach(ctx, open)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	if err := id.CanBackUp(); err != nil { // Such as a remote without a configuration.
		return err
	}
	if err := pause(ctx, restTime); err != nil {
		return err
	}
	if err := r.park(ctx, parkUp); err != nil {
		return err
	}
	// The address of an empty remote can change with its first configuration.
	start, err := r.writeStart(ctx)
	if err != nil {
		return err
	}
	data, err := r.readColour(ctx, start, len(want), func(done int) { progress(Comparing, done, len(want)) })
	if err != nil {
		return err
	}
	if !bytes.Equal(data, want) {
		return errors.New("the remote does not hold the data that was sent")
	}
	return nil
}
