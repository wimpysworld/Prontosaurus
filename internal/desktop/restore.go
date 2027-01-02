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
	"github.com/wimpysworld/Prontosaurus/internal/document"
	"github.com/wimpysworld/Prontosaurus/internal/ng"
	"github.com/wimpysworld/Prontosaurus/internal/ngdata"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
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
	known := ng.Restorables() // The entries of a model follow each other.
	for i := 0; i < len(known); {
		first := known[i]
		var versions []string
		for ; i < len(known) && known[i].Model == first.Model && known[i].Boot == first.Boot; i++ {
			versions = append(versions, known[i].Firmware)
		}
		article := "an " // For an RU model.
		if strings.HasPrefix(first.Model, "TSU") {
			article = "a "
		}
		one := article + first.Model + " with " + orList(versions)
		if first.Boot != "" { // A grey remote tells no version of its boot loader.
			one += " and " + first.Boot
		}
		all = append(all, one)
	}
	return strings.Join(all, ", or ")
}

// usbWrites names the models of the files that Write sends over USB.
func usbWrites() string {
	var all []string
	for _, r := range ng.Restorables() {
		all = append(all, r.Model)
	}
	return orList(slices.Compact(all))
}

// orList joins one or more words, for example "a, b or c".
func orList(all []string) string {
	last := len(all) - 1
	if last == 0 {
		return all[0]
	}
	return strings.Join(all[:last], ", ") + " or " + all[last]
}

// modelError tells that the file is for another model than the connected remote.
type modelError struct{ file, remote string }

func (e *modelError) Error() string {
	return "the file is for the " + e.file + ", and the remote is the " + e.remote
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

// sendsUSB reports whether the dialog is for work with a USB remote only: Restore or
// Write, their way out, or Learn.
func (v *link) sendsUSB() bool {
	return v.send == sendRaw || v.send == sendRescue || v.send == sendLearn
}

// askRestore opens the dialog for Restore over USB.
func (w *window) askRestore() {
	if w.busy() {
		return
	}
	w.askLink(false)
	v := &w.link
	v.send, v.data, v.name, v.unread, v.earlier = sendRaw, nil, "", "", ""
	v.made, v.start, v.notes = "", "", nil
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

// convert makes the raw data of a Pronto NG file, away from the goroutine of the
// window.
func (v *link) convert(archive []byte) {
	v.picking = true
	go func() {
		data, start, notes, err := rawOf(archive)
		v.results <- func() {
			v.picking, v.data, v.start, v.notes = false, data, start, notes
			if err != nil {
				v.unread = "This file cannot go to the remote: " + err.Error() + "."
			}
		}
	}()
}

// rawOf converts a Pronto NG file. Start tells what the file lacks for the start of
// the remote, or is empty. The notes tell what the conversion changes.
func rawOf(archive []byte) (data []byte, start string, notes []string, err error) {
	f, err := pcf.Decode(archive)
	if err != nil {
		return nil, "", nil, err
	}
	if data, notes, err = ngdata.Encode(archive, time.Now()); err != nil {
		return nil, "", nil, err
	}
	empty := func(d *pcf.Device) bool { return d == nil || d.FirstPage.Target == nil }
	switch home, system := empty(f.Home.Target), empty(f.SystemDevice.Target); {
	case home && system:
		start = "The file has no page in the home device and no system pages, so the remote starts with a blank screen, without a status bar or menus."
	case home:
		start = "The home device has no page, so the remote starts with a blank screen."
	case system && f.Variant.Grey(): // Seen with its firmware in an emulator. The cause is not known.
		start = "The file has no system pages, so the remote shows no status bar and no menus, and a touch on the screen can do nothing."
	case system:
		start = "The file has no system pages, so the remote shows no status bar and no menus."
	}
	return data, start, notes, nil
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

// startRestore sends the backup or the converted file to the remote, away from the
// goroutine of the window. Nothing is written before the person answers the question.
func (w *window) startRestore() {
	v := &w.link
	chosen := v.remote()
	if v.stage != linkAsks || v.picking || chosen == nil || v.data == nil { // A press and a key can come in the same tick.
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
	data, made, earlier := v.data, v.made, v.earlier
	go func() {
		log := &session.Log{}
		var refused error // Why the write does not start.
		backup, err := ng.Restore(ctx, func() (*ng.Remote, error) { return seek.open(log) }, data, log, func(s ng.Stage, done, total int) {
			v.phase.Store(int64(s))
			v.done.Store(int64(done))
			v.total.Store(int64(total))
		}, func(t ng.Target) (path string, yes bool) {
			path, refused = v.confirmRaw(ctx, t, made, answer)
			return path, refused == nil
		})
		if refused != nil {
			err = refused
		}
		o := restoreOutcome(seek.chosen, made, backup, earlier, err, ctx.Err() != nil)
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

// confirmRaw asks the person about the write to a USB remote, and returns the path
// for the backup. It refuses a file for another model before the question.
func (v *link) confirmRaw(ctx context.Context, t ng.Target, made string, answer <-chan linkAnswer) (string, error) {
	if made != "" && made != t.Identity.Model {
		return "", &modelError{made, t.Identity.Model}
	}
	folder := backupFolder()
	v.results <- func() { v.askRaw(t, folder) }
	var a linkAnswer
	select {
	case a = <-answer:
	case <-ctx.Done(): // A stop is an answer too.
	}
	switch {
	case !a.yes:
		return "", ng.ErrDeclined
	case t.Empty:
		return "", nil
	}
	path, err := newFile(folder, "backup", classic.Model(t.Identity.Model), "bin")
	if err != nil {
		return "", fmt.Errorf("%w: %w", ng.ErrSave, err)
	}
	return path, nil
}

// startRescue clears the configuration of a remote that does not start.
func (w *window) startRescue() {
	v := &w.link
	if v.stage != linkAsks || v.left() != 0 {
		return
	}
	seek, earlier, ctx, again := v.seek, v.earlier, v.startUSB(), "Restore…"
	if v.made != "" {
		again = "Send Again…"
	}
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
		o := rescueOutcome(seek.chosen, again, earlier, err)
		v.results <- func() { w.endLink(log, o) }
	}()
}

// askRaw shows the question about the write to a USB remote. After a stop, the
// work has its answer already.
func (v *link) askRaw(t ng.Target, folder string) {
	if v.stage != linkWorks || v.halted || v.leaving {
		return
	}
	facts := usbFacts(t.Identity)[:3] // The model, the firmware and the battery.
	text, now, backup := "Prontosaurus backs up the remote first. ", sizeText(t.Identity.Size), [2]string{"Backup folder", folder}
	if t.Empty {
		text, now, backup = "", "No configuration", [2]string{"Backup", "None, because the remote holds no configuration."}
	}
	text += "You cannot stop the work after the erase starts."
	if v.made == "" {
		text += " The file does not name its model, so check that it is from this remote."
	}
	if v.notes != nil {
		text += " The conversion changes some parts of the file. The detail tells you which."
	}
	v.outcome = linkOutcome{
		level: 1, title: "Replace the whole configuration in the " + t.Identity.Model + "?",
		text: text, detail: strings.Join(v.notes, "\n"),
		facts: append(facts,
			[2]string{"In the remote now", now},
			[2]string{"New configuration", v.name + "\n" + sizeText(int64(t.NewSize))},
			backup),
		battery: t.Identity.Battery,
	}
	if v.start != "" {
		v.outcome.facts = append(v.outcome.facts, [2]string{"Know before you write", v.start})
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
	case stage == ng.Reconnecting:
		return "Take the USB cable out of the remote, then put it in again.", "The remote accepted the new configuration, but its USB connection needs a new start. Prontosaurus then compares the configuration. Leave the battery in."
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

// restoreOutcome returns what the dialog shows after Restore or Write over USB. Made
// is the model of the file for Write, or empty. The backup is the path from
// ng.Restore, or empty. After a stop or the answer Cancel, the outcome has only a
// text for the status line.
func restoreOutcome(d ng.Device, made, backup, earlier string, err error, stopped bool) linkOutcome {
	facts, writes := restoreFacts(backup, earlier), made != ""
	if err == nil {
		o := linkOutcome{
			title: "The restore is complete.",
			text:  "Prontosaurus read the configuration back, and it is the same as the file. Check the clock of the remote.",
			facts: facts,
		}
		if writes {
			o.title, o.text = "The remote holds the configuration of the file.", "Prontosaurus read it back and compared it. Check the clock of the remote."
		}
		return o
	}
	if errors.As(err, new(*ng.UncomparedError)) {
		return linkOutcome{
			level: 1, rescues: true, detail: err.Error(), facts: facts,
			title: "The remote accepted the configuration, but Prontosaurus could not compare it.",
			text: "The check sum of the write is correct. Take the USB cable out. Then try the remote, and check its clock." +
				"\nWhen the remote works, press Close. When it does not work, press Send Again…",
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
		if d.Family == ng.Grey { // It erases once more when the work stops.
			o.text = strings.Replace(o.text, "battery in.", "battery in, and do not press RESET.", 1)
		}
		if o.dead {
			o.text += "\n4. If the remote does not answer then, press Remote Does Not Start…"
		}
		if errors.Is(err, errTwo) {
			o.text = strings.Replace(o.text, "\n3. ", " Disconnect the other remote.\n3. ", 1)
		}
		if facts == nil {
			o.text += "\nThere is no backup from before the write."
		} else if writes {
			which := "backup"
			if facts[len(facts)-2][0] == "Earlier backup" { // From before the first try.
				which = "earlier backup"
			}
			o.text += "\nTo send the " + which + " below instead, press Close, then choose Remote › Restore…"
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
	o := linkOutcome{level: 2, title: notWritten, detail: err.Error(), facts: facts, dead: d.Family == ng.Colour && errors.Is(err, ng.ErrNoAnswer) && !errors.Is(err, ng.ErrCable)}
	var version *ng.VersionError
	var model *modelError
	verb := "restore only "
	if writes {
		verb = "write only to "
	}
	switch {
	case errors.As(err, &model):
		o.text = "The file is for the " + model.file + ", but the connected remote is the " + model.remote + ". Connect the " + model.file + ", or open a file for the " + model.remote + "."
	case writes && errors.Is(err, ng.ErrFamily): // The check of the data comes before the one of the model.
		o.text = "The file is for the " + made + ", but the connected remote is another model. Connect the " + made + ", or open a file for the connected remote."
	case writes && errors.Is(err, ng.ErrTooLarge):
		o.text = "The configuration is too large for this remote. Make it smaller, save the file, then write it again."
	case writes && errors.Is(err, ng.ErrData):
		o.text = "The remote cannot take the converted file. Save the log and send it with your report."
	case errors.As(err, &version):
		o.text = "Prontosaurus can " + verb + restorable() + " now. No write to another model or firmware is tested."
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
		o.text = "Prontosaurus does not know the form of the data in the remote, so it cannot put the data back later. Keep the copy, save the log, and send only the log with your report."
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
	known := []error{ng.ErrPermission, ng.ErrBusy, ng.ErrGone, ng.ErrCable, ng.ErrNoAnswer, ng.ErrLost, ng.ErrWorks, ng.ErrDiffer}
	if !errors.As(err, new(*ng.DescriptorError)) && !slices.ContainsFunc(known, func(k error) bool { return errors.Is(err, k) }) {
		return false
	}
	fault := usbOutcome(d, false, "", nil, err)
	o.text, o.command = fault.title+" "+fault.text, fault.command
	return true
}

// rescueOutcome returns what the dialog shows after Clear Configuration. Again is
// the button for the next step. The backup is the one from before the write, or
// empty.
func rescueOutcome(d ng.Device, again, backup string, err error) linkOutcome {
	if err == nil {
		return linkOutcome{
			rescues: true, facts: backupFacts(backup), title: "The configuration in the remote is cleared.",
			text: "The remote needs a new start before it can take a configuration." +
				"\n1. Take the battery out, then put it back." +
				"\n2. Wait until the remote has started." +
				"\n3. Press " + again,
		}
	}
	if errors.Is(err, ng.ErrStarted) {
		return linkOutcome{
			rescues: true, facts: backupFacts(backup), title: "The remote started, so nothing was erased.",
			text: "It needs no Clear Configuration. The next step is " + again,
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

// buildRestore shows the first step of Restore or Write over USB: the warning and
// the file.
func (v *link) buildRestore(a *guigui.ChildAdder, text linkText) {
	work, first, tested := "restore", "", "It is experimental, and nobody has tested it with a real remote yet."
	if v.made != "" {
		work, first = "write", " As your first write, restore a backup of this remote."
		tested = "It has worked with a real RU980, and a TSU7000 is the same device. Nobody has tested it with a real RU960 yet."
	}
	battery := " Charge the battery first, and leave it in until the end."
	if d := v.remote(); d != nil && d.Family == ng.Grey && v.unread == "" {
		battery = " Continue only with a well charged battery, and leave it in until the end. A loss of power during the erase, which takes about one second, can leave this grey remote unable to start. Philips then advises its firmware updater for Windows. We have not tested that."
	}
	v.tell(a, 1, "This replaces the whole configuration in the remote.", tested+" A "+work+" that fails can leave the remote without a usable configuration."+first+battery)
	text(&v.models, document.Capital(work)+" over USB accepts only "+restorable()+" now.", theme.subtle, smallText, false)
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
