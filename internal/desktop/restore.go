package desktop

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/hajimehoshi/dialog"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/classic"
	"github.com/wimpysworld/Prontosaurus/internal/ng"
	"github.com/wimpysworld/Prontosaurus/internal/session"
)

const (
	// maxRaw is the largest file that Restore over USB reads.
	maxRaw = 64 << 20
	// rescueRest is how long a remote must be on before Clear Configuration.
	rescueRest = 20 * time.Second

	notWritten = "Nothing was written."
)

// errTwo tells that the chosen remote went away, and that more than one other
// remote can be the same one.
var errTwo = errors.New("two remotes of the same kind are connected")

// restorable names the remotes that Restore over USB accepts.
func restorable() string {
	var all []string
	for _, r := range ng.Restorables() {
		article := "an " // For an RU model.
		if strings.HasPrefix(r.Model, "TSU") {
			article = "a "
		}
		all = append(all, article+r.Model+" with "+r.Firmware+" and "+r.Boot)
	}
	return strings.Join(all, " or ")
}

// seeker finds the chosen remote again after a restart, which gives it another
// path.
type seeker struct {
	chosen ng.Device
	others []string // The paths of the other remotes of the family.
}

// find returns the chosen remote from a list of the connected ones. It never takes
// a remote that was there beside the chosen one, because the chosen one can still
// be in its restart.
func (s *seeker) find(now []ng.Device) (ng.Device, error) {
	var alike []ng.Device
	for _, d := range now {
		if d.Family == s.chosen.Family {
			alike = append(alike, d)
		}
	}
	at := slices.IndexFunc(alike, func(d ng.Device) bool { return d.Path == s.chosen.Path })
	switch {
	case at >= 0:
	case len(alike) > 1:
		return ng.Device{}, errTwo
	case len(alike) == 0 || slices.Contains(s.others, alike[0].Path):
		return ng.Device{}, ng.ErrGone
	default:
		at = 0
	}
	s.chosen, s.others = alike[at], nil
	for i, d := range alike {
		if i != at {
			s.others = append(s.others, d.Path)
		}
	}
	return s.chosen, nil
}

// open lists the remotes and opens the chosen one.
func (s *seeker) open(log *session.Log) (*ng.Remote, error) {
	now, err := ng.Devices()
	if err != nil {
		return nil, err
	}
	d, err := s.find(now)
	if err != nil {
		return nil, err
	}
	return ng.Open(d, log)
}

// sendsUSB reports whether the dialog is for Restore over USB, or for its way out.
func (v *link) sendsUSB() bool { return v.send == sendRaw || v.send == sendRescue }

// askRestore opens the dialog for Restore over USB.
func (w *window) askRestore() {
	if w.busy() {
		return
	}
	w.askLink(false)
	v := &w.link
	v.send, v.data, v.name, v.unread, v.earlier = sendRaw, nil, "", "", ""
}

// restoreAgain shows the first step again, with the same file.
func (v *link) restoreAgain() {
	if v.stage != linkEnded { // A press and a key can come in the same tick.
		return
	}
	v.send, v.stage = sendRaw, linkAsks
	v.listPorts()
}

// askRescue shows the steps before Clear Configuration.
func (v *link) askRescue() {
	if v.stage != linkEnded {
		return
	}
	v.send, v.stage, v.since = sendRescue, linkAsks, time.Time{}
}

// left returns the seconds before Clear Configuration can start, or -1 before the
// person starts the countdown.
func (v *link) left() int {
	if v.since.IsZero() {
		return -1
	}
	return int((max(rescueRest-time.Since(v.since), 0) + time.Second - 1) / time.Second)
}

// chooseRaw asks for the backup, and reads it away from the goroutine of the
// window.
func (v *link) chooseRaw() {
	if v.stage != linkAsks || v.picking {
		return
	}
	v.picking = true
	find := choose(dialog.File().Title("Choose the backup to restore").Filter("Raw Pronto NG data (*.bin)", "bin", "BIN").Load)
	go func() {
		path, err := find()
		if errors.Is(err, dialog.ErrCancelled) {
			v.results <- func() { v.picking = false }
			return
		}
		var data []byte
		why := ""
		if err != nil {
			why = "Prontosaurus cannot open the file chooser. " + err.Error()
		} else if data, err = ccf.ReadRegular(path, maxRaw+1); err != nil {
			why = "Prontosaurus cannot read " + filepath.Base(path) + ". Check the file, or choose another one."
		} else if len(data) > maxRaw {
			data, why = nil, filepath.Base(path)+" is larger than 64 MiB, so it is not a backup of a Pronto NG. Choose another file."
		}
		v.results <- func() {
			v.picking, v.data, v.name, v.unread = false, data, "", why
			if why == "" {
				v.name = filepath.Base(path)
			}
		}
	}()
}

// startUSB prepares the dialog for work that sends to a USB remote.
func (v *link) startUSB() context.Context {
	ctx, halt := context.WithCancel(context.Background())
	v.stage, v.halt, v.halted, v.usb = linkWorks, halt, false, true
	v.done.Store(0)
	v.total.Store(0)
	v.phase.Store(int64(ng.Checking))
	return ctx
}

// startRestore sends the backup to the remote, away from the goroutine of the
// window. Nothing is written before the person answers the question.
func (w *window) startRestore() {
	v := &w.link
	chosen := v.remote()
	if v.stage != linkAsks || v.picking || chosen == nil || v.name == "" { // A press and a key can come in the same tick.
		return
	}
	seek := &seeker{chosen: *chosen}
	for _, d := range v.remotes {
		if d.Family == chosen.Family && d.Path != chosen.Path {
			seek.others = append(seek.others, d.Path)
		}
	}
	ctx := v.startUSB()
	answer := make(chan linkAnswer, 1)
	v.answer, v.seek = answer, seek
	data, name, earlier := v.data, v.name, v.earlier
	go func() {
		log, folder := &session.Log{}, backupFolder()
		var refused error // Why the write does not start after a yes.
		backup, err := ng.Restore(ctx, func() (*ng.Remote, error) { return seek.open(log) }, data, log, func(s ng.Stage, done, total int) {
			v.phase.Store(int64(s))
			v.done.Store(int64(done))
			v.total.Store(int64(total))
		}, func(t ng.Target) (string, bool) {
			v.results <- func() { v.askRaw(t, name, folder) }
			var a linkAnswer
			select {
			case a = <-answer:
			case <-ctx.Done(): // A stop is an answer too.
			}
			path := ""
			if a.yes && !t.Empty {
				if path, refused = newFile(folder, "backup", classic.Model(t.Identity.Model), "bin"); refused != nil {
					refused = fmt.Errorf("%w: %w", ng.ErrSave, refused)
				}
			}
			return path, a.yes && refused == nil
		})
		if refused != nil {
			err = refused
		}
		o := restoreOutcome(seek.chosen, backup, earlier, err, ctx.Err() != nil)
		v.results <- func() {
			if v.writing() {
				v.leaving = false // The write went on, so the person must see its result.
			}
			if o.rescues {
				v.earlier = cmp.Or(v.earlier, backup)
			}
			w.endLink(log, o)
		}
	}()
}

// startRescue clears the configuration of a remote that does not start.
func (w *window) startRescue() {
	v := &w.link
	if v.stage != linkAsks || v.left() != 0 {
		return
	}
	seek, earlier, ctx := v.seek, v.earlier, v.startUSB()
	v.since = time.Time{} // Each try needs all the steps.
	go func() {
		log := &session.Log{}
		err := func() error {
			r, err := seek.open(log)
			if err != nil {
				return err
			}
			defer func() { _ = r.Close() }()
			return r.Rescue(ctx)
		}()
		o := rescueOutcome(seek.chosen, earlier, err)
		v.results <- func() { w.endLink(log, o) }
	}()
}

// askRaw shows the question about the write to a USB remote. After a stop, the
// work has its answer already.
func (v *link) askRaw(t ng.Target, name, folder string) {
	if v.stage != linkWorks || v.halted || v.leaving {
		return
	}
	facts := usbFacts(t.Identity)[:3] // The model, the firmware and the battery.
	text, now, backup := "Prontosaurus backs up the remote first. ", sizeText(t.Identity.Size), [2]string{"Backup folder", folder}
	if t.Empty {
		text, now, backup = "", "No configuration", [2]string{"Backup", "None, because the remote holds no configuration."}
	}
	v.outcome = linkOutcome{
		level: 1, title: "Replace the whole configuration in the " + t.Identity.Model + "?",
		text: text + "You cannot stop the work after the erase starts. The file does not name its model, so check that it is from this remote.",
		facts: append(facts,
			[2]string{"In the remote now", now},
			[2]string{"New configuration", name + "\n" + sizeText(int64(t.NewSize))},
			backup),
		battery: t.Identity.Battery,
	}
	v.detailed, v.stage = false, linkConfirms
}

// restoreTexts returns what the work with a USB remote does now, and what the
// person must know about it.
func (v *link) restoreTexts() (status, hint string) {
	amount := ""
	if v.percent() >= 0 {
		amount = fmt.Sprintf("%d of %d KiB. ", v.done.Load()>>10, (v.total.Load()+1023)>>10)
	}
	const (
		stays = "Leave the battery in, and do not touch the cable, the remote or the computer. This window stays open until the work ends."
		safe  = "Keep the cable connected and the battery in. Nothing is written yet."
	)
	stage := ng.Stage(v.phase.Load())
	switch {
	case v.send == sendRescue:
		return "Clearing the configuration in the remote…", stays
	case stage == ng.Erasing:
		return "Erasing the configuration in the remote…", amount + stays
	case stage == ng.Sending:
		return "Writing the new configuration to the remote…", amount + stays
	case stage == ng.Restarting:
		return "The remote restarts and checks the new configuration…", stays
	case stage == ng.Comparing:
		return "Reading the new configuration back to compare it with the file…", amount + stays
	case v.halted:
		return "Stopping…", "This can take some seconds. Nothing was written."
	case stage == ng.BackingUp:
		return "Backing up the remote…", amount + "The remote does not react to its keys during the read. " + safe
	}
	return "Checking the remote on " + strings.TrimSpace(v.port) + "…", safe
}

// restoreFacts tells where the backup is, and the one from before an earlier try.
func restoreFacts(backup, earlier string) [][2]string {
	facts := backupFacts(backup)
	if before := backupFacts(earlier); before != nil && earlier != backup {
		before[0][0] = "Earlier backup"
		if facts == nil {
			return before
		}
		return slices.Insert(facts, 1, before[0]) // Both are in the same folder.
	}
	return facts
}

// restoreOutcome returns what the dialog shows after Restore over USB. The backup
// is the path from ng.Restore, or empty. After a stop or the answer
// Cancel, the outcome has only a text for the status line.
func restoreOutcome(d ng.Device, backup, earlier string, err error, stopped bool) linkOutcome {
	facts := restoreFacts(backup, earlier)
	if err == nil {
		return linkOutcome{
			title: "The restore is complete.",
			text:  "Prontosaurus read the configuration back, and it is the same as the file. Check the clock of the remote.",
			facts: facts,
		}
	}
	var uncertain *ng.UncertainError
	if errors.As(err, &uncertain) {
		o := linkOutcome{
			level: 1, rescues: true, dead: d.Family == ng.Colour && uncertain.Silent, detail: err.Error(), facts: facts,
			title: "Prontosaurus cannot tell what the remote holds now.",
			text: "The remote can be without a usable configuration." +
				"\n1. Leave the battery in." +
				"\n2. Wait one minute." +
				"\n3. Press Send Again…",
		}
		if o.dead {
			o.text += "\n4. If the remote does not answer then, press Remote Does Not Start…"
		}
		if errors.Is(err, errTwo) {
			o.text = strings.Replace(o.text, "\n3. ", " Disconnect the other remote.\n3. ", 1)
		}
		if facts == nil {
			o.text += "\nThere is no backup from before the write."
		}
		return o
	}
	if stopped || errors.Is(err, ng.ErrDeclined) {
		o := linkOutcome{said: notWritten}
		if stopped {
			o.said = "Stopped. " + notWritten
		}
		if errors.Is(err, ng.ErrStopped) {
			o.said += " Wait at least 10 seconds, until the remote shows its normal screen."
		}
		if backupFacts(backup) != nil {
			o.said += " The backup is " + filepath.Base(backup) + "."
		}
		return o
	}
	o := linkOutcome{level: 2, title: notWritten, detail: err.Error(), facts: facts, dead: d.Family == ng.Colour && errors.Is(err, ng.ErrNoAnswer)}
	var version *ng.VersionError
	switch {
	case errors.As(err, &version):
		o.text = "Prontosaurus can restore only " + restorable() + " now. No write to another model or firmware is tested."
		o.facts = append([][2]string{{"This remote", cmp.Or(version.Version, "Not known.")}}, facts...)
	case errors.Is(err, ng.ErrFamily):
		o.text = "The file is from another kind of Pronto NG. A backup of a grey remote does not fit a colour one. Choose a backup of this remote."
	case errors.Is(err, ng.ErrData):
		o.text = "The file is not a complete backup of a Pronto NG. Choose another file."
	case errors.Is(err, ng.ErrTooLarge):
		o.text = "The configuration in the file is too large for this remote. Choose a backup of this remote."
	case errors.Is(err, ng.ErrChanged):
		o.text = "The remote or its configuration changed after the backup. Leave the remote alone, then try again."
	case errors.Is(err, errTwo):
		o.text = "The remote went away, and two remotes of the same kind are connected. Disconnect the other one, then try again."
	case errors.Is(err, ng.ErrBattery):
		o.text = "The battery is too low, or its level is not known. Charge the remote, then try again."
	case errors.Is(err, fs.ErrExist):
		o.text = "Another file has the name of the backup. Prontosaurus did not change that file. Try again."
	case errors.Is(err, ng.ErrSave):
		o.text = "Prontosaurus cannot save the backup in " + breakable(backupFolder()) + ". Make free space on the disk, and check that you can write to this folder. Then try again."
	case errors.As(err, new(*ng.FormError)):
		o.text = "The data in the remote has an unknown start, so Prontosaurus cannot put it back later. Keep the copy, save the log, and send only the log with your report."
	case o.usbFault(d, err):
		return o // Its text tells about ErrStopped already.
	default:
		o.text = "Prontosaurus stopped before the write. Try again. If it fails again, save the log and send it with your report."
	}
	if errors.Is(err, ng.ErrStopped) {
		o.text += " Before you try again, wait at least 10 seconds, until the remote shows its normal screen."
	}
	return o
}

// usbFault adds the text and the command for a failure of the connection or of
// the read. It reports whether err is one.
func (o *linkOutcome) usbFault(d ng.Device, err error) bool {
	known := []error{ng.ErrPermission, ng.ErrBusy, ng.ErrGone, ng.ErrNoAnswer, ng.ErrLost, ng.ErrWorks, ng.ErrDiffer}
	if !errors.As(err, new(*ng.DescriptorError)) && !slices.ContainsFunc(known, func(k error) bool { return errors.Is(err, k) }) {
		return false
	}
	fault := usbOutcome(d, false, "", nil, err)
	o.text, o.command = fault.title+" "+fault.text, fault.command
	return true
}

// rescueOutcome returns what the dialog shows after Clear Configuration. The
// backup is the one from before the restore, or empty.
func rescueOutcome(d ng.Device, backup string, err error) linkOutcome {
	if err == nil {
		return linkOutcome{
			rescues: true, facts: backupFacts(backup), title: "The configuration in the remote is cleared.",
			text: "The remote needs a new start before you can restore a backup." +
				"\n1. Take the battery out, then put it back." +
				"\n2. Wait until the remote has started." +
				"\n3. Press Restore…",
		}
	}
	if errors.Is(err, ng.ErrStarted) {
		return linkOutcome{
			rescues: true, facts: backupFacts(backup), title: "The remote started, so nothing was erased.",
			text: "It needs no Clear Configuration. The next step is Restore…",
		}
	}
	o := linkOutcome{level: 2, title: "Clear Configuration did not work.", detail: err.Error(), facts: backupFacts(backup)}
	switch {
	case errors.Is(err, errTwo):
		o.text = "Two remotes of the same kind are connected. Disconnect the other one, then try again."
	case !errors.Is(err, ng.ErrNoAnswer) && o.usbFault(d, err):
	default:
		o.text = "Try again, and do all the steps. If it fails again, save the log and send it with your report."
	}
	return o
}

// buildRestore shows the first step of Restore over USB: the warning and the file.
func (v *link) buildRestore(a *guigui.ChildAdder, text linkText) {
	v.tell(a, 1, "This replaces the whole configuration in the remote.", "It is experimental, and no real Pronto NG has passed a test. A restore that fails can leave the remote without a usable configuration. Charge the battery first, and leave it in until the end.")
	text(&v.models, "Restore accepts only "+restorable()+" now.", theme.subtle, smallText, false)
	text(&v.label, "File", theme.subtle, 1, false)
	v.label.SetVerticalAlign(bw.VerticalAlignMiddle)
	name, ink := v.name, theme.ink
	if name == "" {
		name, ink = "No file chosen", theme.subtle
	}
	a.AddWidget(&v.raw)
	setText(&v.raw, name, ink, 1, false)
	v.raw.SetVerticalAlign(bw.VerticalAlignMiddle)
	v.raw.SetEllipsisString("…")
	if v.unread != "" {
		text(&v.note, breakable(v.unread), theme.failure.text, 1, false)
	}
	v.file.text, v.file.off, v.file.act = "Choose File…", v.picking, v.chooseRaw
}

// buildRescue shows the steps before Clear Configuration.
func (v *link) buildRescue(a *guigui.ChildAdder, text linkText) {
	v.tell(a, 1, "This erases the configuration in the remote.", "Use it only when the remote does not start any more. Nobody has tested it with a real remote.")
	text(&v.intro, "1. Disconnect the USB cable, and take the battery out of the remote."+
		"\n2. Put the battery back."+
		"\n3. Connect the USB cable. Connect no other Pronto NG."+
		"\n4. Press Start Countdown, and wait 20 seconds. Do not touch the remote. If it starts, press Cancel."+
		"\n5. Press Clear Configuration.", theme.ink, 1, false)
	status := ""
	switch left := v.left(); {
	case left == 0:
		status = "Ready. Press Clear Configuration."
	case left > 0:
		status = fmt.Sprintf("Wait %d s.", left)
	}
	text(&v.status, status, theme.ink, 1, true)
	v.status.SetVerticalAlign(bw.VerticalAlignMiddle)
	v.count.text, v.count.act = "Start Countdown", func() { v.since = time.Now() }
}
