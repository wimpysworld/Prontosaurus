package ng

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/wimpysworld/Prontosaurus/internal/session"
)

// Stage is a step of Restore.
type Stage int

// The steps of Restore, in their order. From Erasing on, nothing stops the work.
const (
	Checking     Stage = iota // Who the remote is, and whether the data fits it.
	BackingUp                 // The remote as it is now, with two reads.
	Erasing                   // The configuration in the remote.
	Sending                   // The new configuration.
	Restarting                // The remote checks it.
	Comparing                 // A read of the new configuration.
	Reconnecting              // The person must connect the USB cable again. See ErrCable.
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
// remote can be without a usable configuration. The way out is a new Restore. When
// a grey remote does not answer any more, no other one is known.
type UncertainError struct {
	Err error
	// Silent tells that the remote is connected, but did not report its start, and
	// did not answer after that. Rescue can help then. It is never true for a grey
	// remote, which has no Rescue.
	Silent bool
}

func (e *UncertainError) Error() string {
	return "the write did not end as it should: " + e.Err.Error()
}

func (e *UncertainError) Unwrap() error { return e.Err }

// UncomparedError tells that the write passed, but the remote did not let
// Prontosaurus read the configuration back. The check sum of what the remote holds
// is correct, and the remote reports the size of the new configuration.
type UncomparedError struct{ Err error }

func (e *UncomparedError) Error() string {
	return "the configuration could not be read back: " + e.Err.Error()
}

func (e *UncomparedError) Unwrap() error { return e.Err }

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
	family                Family
	loader                uint32   // In the reply to frameContact.
	builds                []string // The same, one of them. It also tells the model.
}

// tsuBuilds are the builds of Boot V4.30 for a TSU7000. They have the same code, and
// a newer application keeps the boot loader that the remote has.
var tsuBuilds = []string{"TSU7000 Jul 28 2005 16:18:26", "TSU7000 Nov 14 2005 11:46:24", "TSU7000 May 12 2006 13:35:49"}

// restorable has each remote whose write was tested, with its own firmware in an
// emulator.
var restorable = []Restorable{
	{"RU980", "App. 3.8.17", "Boot V4.31", Colour, 431, []string{"RU980 Mar  6 2007 17:35:25"}},
	{"TSU7000", "App. 3.8.11", "Boot V4.30", Colour, 430, tsuBuilds},
	{"TSU7000", "App. 3.8.14", "Boot V4.30", Colour, 430, tsuBuilds},
	{"TSU7000", "App. 3.8.16", "Boot V4.30", Colour, 430, tsuBuilds},
	{"TSU7000", "App. 3.8.17", "Boot V4.31", Colour, 431, []string{"TSU7000 Mar  6 2007 17:24:33"}},
	// A grey remote does not report its boot loader.
	{"RU960", "App. 3.9.8", "", Grey, 431, []string{"RU960 Nov  3 2005 16:21:12"}},
}

// known returns the entries of a family.
func known(f Family) []Restorable {
	return slices.DeleteFunc(Restorables(), func(known Restorable) bool { return known.family != f })
}

// Restorables returns the remotes that Restore accepts.
func Restorables() []Restorable { return slices.Clone(restorable) }

const (
	// reachTime limits the tries to find the remote again. During a restart it can
	// go away for some seconds, and come back as a new device.
	reachTime  = 30 * time.Second
	reachPause = time.Second
	// startPause is without a byte while a grey remote restarts, as in the Philips
	// editor. It is also before a second read of the new configuration, because
	// the remote can still be busy when the first one fails.
	startPause = 8 * time.Second
	// cableTime is the longest wait until the person takes the cable out.
	cableTime = 2 * time.Minute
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
	// read starts the read mode, and returns so many bytes of the configuration.
	read func(r *Remote, ctx context.Context, size int, received func(done int)) ([]byte, error)
}

// drivers has each family that CanRestore can accept.
var drivers = map[Family]driver{
	Colour: {checkColour, (*Remote).writeColour, (*Remote).readBackColour},
	Grey:   {checkGrey, (*Remote).writeGrey, (*Remote).readBackGrey},
}

// CanRestore returns the error that stops Restore for a remote, or nil. It is a
// *VersionError for a model or a firmware whose write was not tested.
func (id *Identity) CanRestore() error {
	_, err := id.mayWrite()
	return err
}

// mayWrite returns the entry of a remote that CanRestore accepts.
func (id *Identity) mayWrite() (Restorable, error) {
	at := slices.IndexFunc(restorable, func(known Restorable) bool {
		return known.Model == id.Model && known.Firmware == id.Firmware && known.Boot == id.Boot
	})
	switch {
	case at < 0: // Two models can have the same version, so the error has all three.
		return Restorable{}, &VersionError{strings.Join(strings.Fields(id.Model+" "+id.Firmware+" "+id.Boot), " ")}
	case id.Size < 0, id.Family == Grey && (id.Size == 0 || id.Largest != maxRU):
		// A grey remote erases as much as this size tells, also its calibration.
		return Restorable{}, errors.New("ng: a write needs the correct size of the configuration in the remote")
	case id.Battery < MinBattery || id.Battery > MaxBattery:
		return Restorable{}, fmt.Errorf("ng: %w: a write needs %d or more, and the level is %d", ErrBattery, MinBattery, id.Battery)
	}
	return restorable[at], nil
}

// Restore replaces the configuration in the remote with data, which is the content
// of a file from Backup. It calls open for each session, because a remote can
// restart between them. After the checks, it calls confirm, which returns the path
// for the backup of what the remote holds now. It never sends the data again by
// itself.
//
// Restore calls progress at the start of each stage and after each part, with the
// total 0 when it is not known. That function must return at once, because a pause
// of 0.3 s ends the write.
//
// It returns the path of the backup, also with an error. It is empty when there is
// no backup. A backup that Restore could not send back gives a FormError before the
// erase, and the path is then that of the FormError.
//
// The error is nil only when a read of the remote gave the same data. It is an
// UncomparedError when the write passed and no read was possible.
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
	ctx = context.WithoutCancel(ctx)
	err = compareTwice(ctx, open, want, log, progress)
	if id.Family == Grey { // It restarts after the read.
		_ = pause(ctx, startPause) // The context has no end.
	}
	if errors.As(err, new(*UncomparedError)) {
		return saved, err
	}
	if err != nil {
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
	known, err := id.mayWrite()
	if err != nil {
		return nil, "", err
	}
	if err := drivers[id.Family].check(id, data); err != nil {
		return nil, "", err
	}
	path, yes := confirm(Target{Identity: id, NewSize: len(data), Empty: id.empty()})
	if !yes {
		return nil, "", ErrDeclined
	}
	if id.empty() {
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
	if !slices.Contains(known.builds, r.build) {
		return nil, path, &VersionError{r.build}
	}
	// The erase must not start when Restore would refuse this backup later.
	old, err := os.ReadFile(path) //nolint:gosec // The backup that this function made.
	if err != nil {
		return nil, path, fmt.Errorf("ng: %w: %w", ErrSave, err)
	}
	if err := drivers[id.Family].check(id, old); err != nil {
		r.log.Add("the backup could not go back to the remote: %v", err)
		return nil, path, &FormError{path}
	}
	return id, path, nil
}

// empty tells that the remote has no configuration. The size of a grey remote
// counts the byte that Backup adds.
func (id *Identity) empty() bool {
	return id.Size == 0 || id.Family == Grey && id.Size == 1
}

// replace finds the remote again, and writes only when it is still as id tells.
func replace(ctx context.Context, open func() (*Remote, error), id *Identity, data []byte, progress func(s Stage, done, total int)) ([]byte, error) {
	if !id.empty() {
		// A colour remote leaves the read mode two seconds after the backup. When the
		// write mode starts before that, the remote restarts in the middle of it.
		wait := restTime
		if id.Family == Grey { // It restarts after the backup.
			wait = startPause
		}
		if err := pause(ctx, wait); err != nil {
			return nil, err
		}
	}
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
// data. Before the second read, the person connects the cable again when the remote
// needs that.
func compareTwice(ctx context.Context, open func() (*Remote, error), want []byte, log *session.Log, progress func(s Stage, done, total int)) error {
	first := compare(ctx, open, want, progress)
	if first == nil {
		return nil
	}
	log.Add("the first comparison failed: %v", first)
	if errors.Is(first, ErrCable) {
		progress(Reconnecting, 0, 0)
		if !unplugged(ctx, open) {
			log.Add("nobody took the cable out")
			return first
		}
	} else if err := pause(ctx, startPause); err != nil {
		return err
	}
	err := compare(ctx, open, want, progress)
	if err != nil {
		log.Add("the second comparison failed: %v", err)
	}
	// Without the cable, nothing new is known about the write.
	if errors.As(first, new(*UncomparedError)) && (errors.Is(err, ErrGone) || errors.Is(err, ErrLost)) {
		return first
	}
	// A read that gave other data counts more than one that did not start.
	if errors.As(err, new(*UncomparedError)) && !errors.As(first, new(*UncomparedError)) {
		return first
	}
	return err
}

// unplugged waits until the remote goes away. It sends nothing.
func unplugged(ctx context.Context, open func() (*Remote, error)) bool {
	r, err := open()
	if err != nil {
		return errors.Is(err, ErrGone)
	}
	defer func() { _ = r.Close() }()
	for deadline := time.Now().Add(cableTime); err == nil && time.Until(deadline) > 0; {
		_, err = r.receive(ctx, pollTime)
	}
	return errors.Is(err, ErrLost)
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
	if id.Family == Grey && id.Size != int64(len(want)+1) { // It counts the byte that Backup adds.
		return errors.New("the remote reports another size than that of the data")
	}
	if err := pause(ctx, restTime); err != nil {
		return err
	}
	data, err := drivers[id.Family].read(r, ctx, len(want), func(done int) { progress(Comparing, done, len(want)) })
	// Only a colour remote checks the sum of the write. It rounds an odd size up.
	if (errors.Is(err, ErrNoAnswer) || errors.Is(err, ErrCable)) && id.Family == Colour && id.Size == int64((len(want)+1)&^1) {
		return &UncomparedError{err}
	}
	if err != nil {
		return err
	}
	if !bytes.Equal(data, want) {
		return errors.New("the remote does not hold the data that was sent")
	}
	return nil
}
