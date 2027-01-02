package desktop

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/dialog"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/classic"
	"github.com/wimpysworld/Prontosaurus/internal/ng"
	"github.com/wimpysworld/Prontosaurus/internal/settings"
)

// classicModels are the remotes that the transfer code is made for.
const classicModels = "TS1000, RU890, TSU2000, RU940, RU970 and TSU6000"

// linkStage is what the dialog of link shows.
type linkStage int

const (
	linkClosed   linkStage = iota
	linkAsks               // The person chooses a port.
	linkWorks              // The file chooser or the port is open.
	linkConfirms           // The person decides about the write.
	linkEnded              // The result or the failure is in view.
)

// linkOutcome is the result or the failure of the work on a port.
type linkOutcome struct {
	level               int // 0 for a result, 1 for a warning, 2 for a failure.
	title, text, detail string
	command             string      // For a terminal, or a web address, or empty.
	facts               [][2]string // Each with its label.
	battery             int         // The level for the meter at batteryFact, or -1 when it is not known.
	file                string      // The backup that Open opens, or empty.
	note                string      // What became of the log.
	rescues             bool        // It offers Send Again, and Restore the Backup when there is one.
	dead                bool        // It offers Remote Does Not Start.
	said                string      // For the status line, when the dialog closes without an outcome.
}

// metered reports whether a fact has the battery meter.
func (o *linkOutcome) metered(fact int) bool {
	return o.facts[fact][0] == batteryFact && o.battery >= 0
}

// link is the dialog that identifies a remote on a serial port or on USB. It
// also copies the configuration of a remote to a file, or sends one to a remote.
type link struct {
	guigui.DefaultWidget
	stage, shown linkStage   // shown is the stage of the last Build.
	backup       bool        // Back Up, not Identify.
	send         linkSend    // Write or Restore, or sendNothing.
	turns        int         // Grows with each change that another goroutine asks for.
	results      chan func() // What the other goroutines ask the window to do.

	ports   []classic.Port
	remotes []ng.Device
	port    string // The path of the chosen port or USB remote. It stays while the application runs.
	listing bool   // A list of the ports is on its way.
	noList  string // Why there is no list, or empty.

	halt        context.CancelFunc // Stops the work.
	halted      bool               // The person asked for that.
	leaving     bool               // The window closes after the work.
	usb         bool               // The work is with a USB remote.
	chooses     atomic.Bool        // The file chooser for the backup is open.
	done, total atomic.Int64       // The bytes of the backup, or of the part of a write.

	data    []byte          // What Write or Restore sends: the file as it is on the disk, or the converted one.
	name    string          // The name of that file.
	offers  []classic.Model // The models that the person can choose.
	model   classic.Model   // The chosen one, or empty.
	phase   atomic.Int64    // The classic.Stage of the work, or its ng.Stage with a USB remote.
	answer  chan linkAnswer // Takes the answer to the question.
	saves   bool            // Back up the remote before the write.
	known   string          // The copy that matches the remote, or empty.
	folder  string          // Where the backup goes.
	code    uint32          // The capability code of the remote.
	stale   bool            // The disk can have an old record of a copy.
	sent    bool            // The answer of writing for the last Build.
	rescue  rescue          // The way out after a write without a known result.
	checked []byte          // The file of the last answer of fits.
	fitted  []classic.Model // That answer.
	unfit   string

	made    string    // The model of the file that Write sends over USB, or empty for Restore.
	start   string    // What that file lacks for the start of the remote, or empty.
	notes   []string  // What the conversion of that file changes.
	picking bool      // The file chooser for the backup to restore is open, or a file loads or converts.
	unread  string    // Why that file is not there, or empty.
	earlier string    // The backup from before the first restore without a known result, or empty.
	seek    *seeker   // The remote of the last restore. The work owns it while it runs.
	since   time.Time // When the countdown before Clear Configuration started.
	hears   bool      // The remote waits for the signal that it must learn.

	log      *classic.Log // Of the last session. Nil before the first one.
	saving   bool         // The file chooser for the log is open.
	outcome  linkOutcome
	detailed bool // The detail is in view.

	title, intro, models, head, label bw.Text
	kind                              bw.Text                      // The label of the models.
	choices                           guigui.WidgetSlice[*control] // One for each model in offers.
	status, amount, hint              bw.Text
	detail, note                      bw.Text
	names, values                     guigui.WidgetSlice[*bw.Text] // Of the facts.
	meter                             battery
	none, lead                        remark // In place of the list, or about the backup. The outcome.
	list                              lines
	view                              scroller // It holds list.
	rim                               rim      // Around view, when the list scrolls.
	path, command                     entry
	again, more                       control
	cancel, accept, stop              control
	saveLog, retry, open, close       control
	decline, write, tick              control
	resend, restore                   control
	raw                               bw.Text // The name of the file for a USB remote.
	file, count, dead                 control
}

func (v *link) waits() bool { return v.stage != linkClosed }

// askLink opens the dialog for Identify or for Back Up.
func (w *window) askLink(backup bool) {
	if w.busy() {
		return
	}
	w.canvas.screen.end() // The pointer cannot go on behind a dialog.
	v := &w.link
	v.backup, v.send, v.stage = backup, sendNothing, linkAsks
	v.listPorts()
}

func (w *window) closeLink() {
	w.link.stage = linkClosed
	w.focus = w.back
}

// listPorts asks for the serial ports and the USB remotes, away from the goroutine of the window.
func (v *link) listPorts() {
	if v.listing {
		return
	}
	if v.results == nil {
		v.results = make(chan func(), 3) // One for the list, one for the work and one for the log.
	}
	v.listing = true
	go func() {
		ports, err := classic.Ports()
		remotes, usbErr := ng.Devices()
		v.results <- func() {
			usb := v.remote() != nil
			v.listing, v.ports, v.remotes, v.noList = false, ports, remotes, ""
			if v.sendsUSB() {
				err = nil // The serial ports are not in the list.
			}
			if err := errors.Join(err, usbErr); err != nil {
				v.noList = err.Error()
			}
			// A USB remote gets another path when it comes back.
			if (usb || v.sendsUSB()) && (v.remote() == nil || !v.takesUSB()) {
				v.port = ""
			}
			// The first USB remote or USB adapter is the best guess. Restore over USB
			// replaces what the remote holds, so it does not guess between two.
			places := v.places()
			if v.sendsUSB() && len(places) > 1 {
				return
			}
			if at := slices.IndexFunc(places, func(p classic.Port) bool { return p.Name != "" }); v.port == "" && at >= 0 {
				v.port = places[at].Path
			}
		}
	}()
}

// startLink identifies the remote or backs it up, away from the goroutine of the
// window. Back Up of a Classic remote asks for the file first. No port opens
// before this.
func (w *window) startLink() {
	v := &w.link
	port := strings.TrimSpace(v.port)
	if v.stage != linkAsks || port == "" { // A press and a key can come in the same tick.
		return
	}
	backup := v.backup
	var remote *ng.Device
	if chosen := v.remote(); chosen != nil {
		d := *chosen // The list can change during the work.
		remote = &d
	}
	ctx, halt := context.WithCancel(context.Background())
	v.stage, v.halt, v.halted, v.usb = linkWorks, halt, false, remote != nil
	v.done.Store(0)
	v.total.Store(0)
	v.chooses.Store(backup && remote == nil)
	find := choose(dialog.File().Title("Back up the remote to a file").Filter("Classic Pronto configurations (*.ccf)", "ccf", "CCF").SetStartFile(startName("", "ccf")).Save)
	progress := func(done, total int) {
		v.done.Store(int64(done))
		v.total.Store(int64(total))
	}
	go func() {
		if remote != nil {
			log := &classic.Log{}
			o := v.workUSB(ctx, *remote, backup, log, progress)
			v.results <- func() { w.endLink(log, o) }
			return
		}
		var file string
		var err error
		if backup {
			file, err = find()
			v.chooses.Store(false)
		}
		var log *classic.Log
		var o linkOutcome
		switch {
		case errors.Is(err, dialog.ErrCancelled): // The dialog asks for the port again.
		case err != nil:
			o = linkOutcome{level: 2, title: "Prontosaurus cannot open the file chooser.", text: "Nothing was copied from the remote.", detail: err.Error()}
		case ctx.Err() == nil:
			log = &classic.Log{}
			id, failed := reach(ctx, port, file, log, progress)
			if failed == nil || ctx.Err() == nil { // A stop is not a failure.
				o = outcomeOf(port, file, id, failed)
			}
			if backup && v.done.Load() > 0 { // Without a block, the remote is as it was.
				w.keepBackup(file, id)
			}
		}
		v.results <- func() { w.endLink(log, o) }
	}()
}

// startName returns the name that the file chooser proposes for a backup. The date
// keeps the backups apart. The model is empty when it is not known.
func startName(model, end string) string {
	if model != "" {
		model += "-"
	}
	return "backup-" + model + time.Now().Format(time.DateOnly) + "." + end
}

// reach opens the port and does the work: a backup to file, or the questions of
// Identify when file is empty. After a backup, the identity is nil when the remote
// did not tell it.
func reach(ctx context.Context, port, file string, log *classic.Log, progress func(done, total int)) (*classic.Identity, error) {
	r, err := classic.Open(port, log)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	if file == "" {
		return r.Identify(ctx)
	}
	if err := r.Backup(ctx, file, progress); err != nil {
		return nil, err
	}
	id, err := r.Identify(ctx)
	if err != nil { // The log has the reason, and the backup is complete.
		return nil, nil //nolint:nilnil // The comment above describes it.
	}
	return id, nil
}

// endLink shows the outcome of the work. An outcome without a title has nothing
// to show.
func (w *window) endLink(log *classic.Log, o linkOutcome) {
	v := &w.link
	stopped := v.halted || v.leaving
	v.halt() // It frees the context.
	if log != nil {
		v.log = log
	}
	switch {
	case v.leaving:
		v.leaving = false
		w.closeLink()
		w.close()
	case o.title != "":
		v.stage, v.outcome, v.detailed = linkEnded, o, false
	case o.said != "":
		w.closeLink()
		w.message = o.said
	case stopped:
		w.closeLink()
		if w.message = "Stopped."; v.backup {
			w.message = "Stopped. " + noBackup
			if v.usb {
				w.message += " Wait at least 10 seconds, until the remote shows its normal screen."
			}
		}
	default:
		v.stage = linkAsks
	}
}

// tickLink takes what the other goroutines ask for. A person who closes the
// window during the work stops the work first. After the write command, the window
// stays until the result is there.
func (w *window) tickLink() {
	v := &w.link
	select {
	case act := <-v.results:
		act()
		v.turns++
	default:
	}
	if !ebiten.IsWindowBeingClosed() {
		return
	}
	switch {
	case v.stage == linkConfirms:
		v.leaving = true
		v.reply(false)
	case v.stage == linkWorks && !v.writing():
		v.leaving = true
		v.halt()
	}
}

func logFiles() *dialog.FileBuilder {
	return dialog.File().Title("Save the log").Filter("Text files (*.txt)", "txt", "TXT").SetStartFile("prontosaurus-log.txt")
}

// logWriter returns a function that writes the log of the last session. The
// first line is about the application. It names no computer and no person.
func (w *window) logWriter() func(path string) error {
	text := fmt.Sprintf("%s %s, %s, %s\n", appName, w.question.version, runtime.GOOS, runtime.GOARCH) + w.link.log.String()
	return func(path string) error {
		return ccf.WriteChecked(path, []byte(text), nil, func([]byte) error { return nil })
	}
}

// saveLog is the command of the menu.
func (w *window) saveLog() {
	w.exportFile(logFiles(), w.logWriter(), func(file string) string { return "Saved the log as " + file })
}

// saveLogHere does the same while the dialog is open, and shows the result there.
func (w *window) saveLogHere() {
	v := &w.link
	if v.stage != linkEnded || v.saving || v.log == nil {
		return
	}
	v.saving = true
	find, write := choose(logFiles().Save), w.logWriter()
	go func() {
		note := ""
		path, err := find()
		switch {
		case errors.Is(err, dialog.ErrCancelled):
		case err != nil:
			note = "Prontosaurus cannot open the file chooser, so the log is not saved."
		case write(path) != nil:
			note = "The disk did not take the log. Choose another folder or another name."
		default:
			note = "Saved the log as " + filepath.Base(path) + "."
		}
		v.results <- func() { v.saving, v.outcome.note = false, note }
	}()
}

// outcomeOf returns what the dialog shows after the work on a port. The file is
// the backup, or empty for Identify.
func outcomeOf(port, file string, id *classic.Identity, err error) linkOutcome {
	if err == nil && file == "" {
		return linkOutcome{title: "A Classic remote answered on " + port + ".", facts: identityFacts(id)}
	}
	if err == nil {
		return linkOutcome{title: "The backup is complete.", facts: fileFacts(file), file: file}
	}
	o := linkOutcome{level: 2, detail: err.Error()}
	var unreadable *classic.UnreadableError
	switch {
	case errors.As(err, &unreadable):
		o.level, o.title = 1, "The copy is saved, but Prontosaurus cannot read it."
		o.text = "The file holds what the remote sent. Keep it. Save the log, and send only the log with your report."
		if unreadable.Path != file {
			o.text = "The file that you chose is there already, so the copy has another name. " + o.text
		}
		o.facts = fileFacts(unreadable.Path)
		return o
	case o.portFault(port, err):
	case file == "":
		o.title = "Prontosaurus cannot identify the remote."
		o.text = "Try again. If it fails again, save the log and send it with your report."
	default:
		o.title = "Prontosaurus cannot back up the remote."
		o.text = "Try again. If it fails again, save the log and send it with your report."
	}
	if file != "" {
		o.text += " " + noBackup
	}
	return o
}

// portFault fills the title, the text and the command for a failure of the port
// or of the disk. It reports whether err is one.
func (o *linkOutcome) portFault(port string, err error) bool {
	var denied *classic.PermissionError
	switch {
	case errors.As(err, &denied):
		o.title = "You do not have permission to use " + port + "."
		o.text = "Give your account access to the serial port, then try again."
		if runtime.GOOS == "linux" && denied.Group != "" {
			o.text = "The port belongs to the group " + denied.Group + ". Run this command in a terminal, then log out and log in again."
			o.command = "sudo usermod -aG " + denied.Group + " $USER"
			if _, err := os.Stat("/etc/NIXOS"); err == nil {
				o.text = "The port belongs to the group " + denied.Group + ". Add this to your NixOS configuration with your account name, rebuild, then log out and log in again."
				o.command = `users.users.NAME.extraGroups = [ "` + denied.Group + `" ];`
			}
		}
	case errors.Is(err, classic.ErrBusy):
		o.title = "Another program uses " + port + "."
		o.text = "Close the other program, then try again. A serial terminal or another Pronto editor can hold the port."
	case errors.Is(err, classic.ErrNoPort):
		o.title = port + " is not a serial port of this computer."
		o.text = "Connect the adapter, press Try Again, and choose a port from the list."
	case errors.Is(err, classic.ErrNoAnswer):
		o.title = "The remote did not answer."
		o.text = "Check that the cable is in the remote and in the adapter, and that the remote is on. Then try another port. Only Classic models have this connection: the " + classicModels + "."
	case errors.Is(err, classic.ErrLost):
		o.title = "The port went away during the work."
		o.text = "The adapter or its cable came loose. Connect it again, then try again."
	case errors.Is(err, classic.ErrSave):
		o.title = "Prontosaurus cannot save the copy."
		o.text = "The disk is full, or you cannot write to this folder. Make free space or choose another folder, then try again."
	default:
		return false
	}
	return true
}

func identityFacts(id *classic.Identity) [][2]string {
	models := "Not known to Prontosaurus"
	if names := classic.Models(id.Possible); len(names) > 1 {
		last := len(names) - 1
		models = strings.Join(names[:last], ", ") + " or " + names[last]
	} else if len(names) == 1 {
		models = names[0]
	}
	codes := "cap:" // The names of the two questions to the remote.
	for _, code := range id.Capabilities {
		codes += fmt.Sprintf(" 0x%08x", code)
	}
	codes += fmt.Sprintf("\npossible: 0x%08x", id.Possible)
	changed := "No"
	if id.Dirty {
		changed = "Yes"
	}
	return [][2]string{
		{"Possible models", models},
		{"Capability codes", codes},
		{"Configuration size", sizeText(int64(id.Size))},
		{"Date and time", whenText(id.Date, id.Time)},
		{"Changed on the remote", changed},
	}
}

// whenText returns the date and the time of a configuration in a remote.
func whenText(d, t string) string {
	if len(d) == 8 && len(t) == 6 {
		return d[:4] + "-" + d[4:6] + "-" + d[6:] + " " + t[:2] + ":" + t[2:4] + ":" + t[4:]
	}
	return d + " " + t // As the remote sent them.
}

// fileFacts reads the size of the backup, so it runs away from the goroutine of
// the window.
func fileFacts(path string) [][2]string {
	facts := [][2]string{{"File", filepath.Base(path)}, {"Folder", filepath.Dir(path)}}
	if info, err := os.Stat(path); err == nil {
		facts = append(facts, [2]string{"Size", sizeText(info.Size())})
	}
	return facts
}

func sizeText(bytes int64) string {
	return fmt.Sprintf("%d KiB (%d bytes)", (bytes+1023)/1024, bytes)
}

func (w *window) buildLink() {
	v := &w.link
	v.cancel.act, v.close.act = w.closeLink, w.closeLink
	v.accept.act = func() {
		switch v.send {
		case sendNothing:
			w.startLink()
		case sendRaw:
			w.startRestore()
		case sendRescue:
			w.startRescue()
		case sendLearn:
			w.startLearn()
		default:
			w.startSend()
		}
	}
	v.again.act = v.listPorts
	v.stop.act = func() {
		if v.stage != linkWorks || v.writing() { // A press and a key can come in the same tick.
			return
		}
		v.halted = true
		v.halt()
	}
	v.decline.act = func() { v.reply(false) }
	v.write.act = func() {
		// The copy no longer matches when the read or the write starts.
		if !v.sendsUSB() {
			w.keepCopies(func(s *settings.Settings) { delete(s.Copies, v.code) })
		}
		v.reply(true)
	}
	v.resend.act = func() {
		if v.sendsUSB() {
			v.restoreAgain()
		} else {
			v.askAgain(sendAgain)
		}
	}
	v.dead.act = v.askRescue
	v.restore.act = func() { v.askAgain(sendBackup) }
	v.retry.act = func() {
		if v.stage == linkEnded { // A press and a key can come in the same tick.
			v.stage = linkAsks
			v.listPorts()
		}
	}
	v.open.act = func() {
		if v.stage == linkEnded {
			w.closeLink()
			w.openPath(v.outcome.file)
		}
	}
	v.saveLog.act = w.saveLogHere
	v.more.act = func() { v.detailed = !v.detailed }
}

// percent returns how far the backup is, or -1 before its first block.
func (v *link) percent() int {
	total := v.total.Load()
	if total <= 0 {
		return -1
	}
	return int(min(v.done.Load(), total) * 100 / total)
}

func (v *link) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteInt(int(v.stage))
	k.WriteInt(v.turns)
	k.WriteBool(v.chooses.Load())
	k.WriteInt(int(v.phase.Load()))
	k.WriteInt64(v.done.Load() >> 10)
	k.WriteInt(v.percent()) // A small configuration has few KiB.
	k.WriteInt64(v.total.Load())
	k.WriteInt(v.left())
}

func (v *link) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	c.SetButtonInputReceptive(v, true)
	v.shown, v.sent = v.stage, v.writing()
	text := func(t *bw.Text, value string, clr color.Color, scale float64, bold bool) {
		a.AddWidget(t)
		setNote(t, value)
		setText(t, value, clr, scale, bold)
	}
	title, verb := "Identify a remote", "Identify"
	switch {
	case v.send == sendFile:
		title, verb = "Write to a Classic remote", "Continue…"
	case v.send == sendAgain:
		title, verb = "Send the file to a Classic remote again", "Continue…"
	case v.send == sendBackup:
		title, verb = "Restore the backup to a Classic remote", "Continue…"
	case v.send == sendRaw:
		if title, verb = "Restore a backup to a Pronto NG over USB", "Continue…"; v.made != "" {
			title = "Write to a Pronto NG over USB"
		}
	case v.send == sendRescue:
		title, verb = "The remote does not start", "Clear Configuration"
	case v.send == sendLearn:
		title, verb = "Learn a code with a Pronto NG over USB", "Learn"
	case v.backup && usbHere:
		title, verb = "Back up a remote", "Back Up…"
	case v.backup:
		title, verb = "Back up a Classic remote", "Back Up…"
	}
	text(&v.title, title, theme.ink, 1.25, true)

	switch v.stage {
	case linkAsks:
		if v.send == sendRescue {
			v.buildRescue(a, text)
			break
		}
		program := "port"
		switch v.send {
		case sendNothing:
			made, tested := classicModels, "Only a real RU940 has"
			if v.takesUSB() {
				made += " on a serial port, and for the " + usbModels + " on USB"
				tested = "Only a real RU940, RU960, RU980 and TSU7000 have"
			}
			text(&v.models, "Experimental. It is made for the "+made+". "+tested+" passed a test.", theme.subtle, smallText, false)
		case sendRaw:
			program = "remote"
			v.buildRestore(a, text)
		case sendLearn:
			program = "remote"
			v.buildLearn(a, text)
		default:
			v.buildSend(a, text)
		}
		if v.warnsUSB() {
			title, rest := usbWarning(v.remote().Family)
			v.tell(a, 1, title, rest)
		}
		text(&v.intro, "Connect the cable to the remote and turn the remote on. Close other programs that use the "+program+".", theme.ink, 1, false)
		head := "Serial port"
		switch {
		case v.sendsUSB():
			head = "USB remote"
		case v.takesUSB():
			head = "USB remote or serial port"
		}
		text(&v.head, head, theme.ink, 1, true)
		if !v.sendsUSB() {
			text(&v.label, "Port", theme.subtle, 1, false)
		}
		v.head.SetVerticalAlign(bw.VerticalAlignMiddle)
		v.label.SetVerticalAlign(bw.VerticalAlignMiddle)
		v.buildPorts(c, a)
	case linkWorks:
		v.buildWork(text)
	case linkConfirms, linkEnded:
		v.buildOutcome(a, text)
	}
	if v.stage == linkConfirms && v.send == sendFile {
		v.buildBackup(a)
	}

	v.again.text, v.again.icon, v.again.off = "List Again", "restart", v.listing || v.picking
	v.cancel.text, v.stop.text, v.close.text = "Cancel", "Cancel", "Close"
	v.cancel.off = v.picking
	v.decline.text, v.write.text, v.write.danger = "Cancel", "Write", true
	if v.send == sendRaw && v.made == "" {
		v.write.text = "Restore"
	}
	v.accept.text, v.accept.off, v.accept.hint = verb, false, ""
	switch {
	case v.send == sendRescue:
		if v.accept.off = v.left() != 0; v.accept.off {
			v.accept.hint = "Do the steps first, and wait until the countdown ends."
		}
	case v.sendsUSB() && v.remote() == nil:
		v.accept.off, v.accept.hint = true, "Choose a remote first."
	case v.send == sendRaw && (v.data == nil || v.picking):
		if v.accept.off, v.accept.hint = true, "Choose a file first."; v.made != "" {
			v.accept.hint = "The file must convert first."
		}
	case v.send == sendLearn:
		if v.accept.off = v.remote().Family != ng.Grey; v.accept.off {
			v.accept.hint = "Prontosaurus can learn a code only with a grey remote now."
		}
	case strings.TrimSpace(v.port) == "":
		v.accept.off, v.accept.hint = true, "Choose a port first."
	case v.toClassic() && v.remote() != nil:
		v.accept.off, v.accept.hint = true, "Choose a serial port. Only a Classic remote can take this file."
	case v.toClassic() && v.model == "":
		v.accept.off, v.accept.hint = true, "Choose the model of the remote first."
	}
	v.accept.danger = v.send == sendRescue
	v.accept.primary = !v.accept.off && !v.accept.danger // The text of a control that is off is faint.
	v.stop.off, v.stop.hint = v.halted || v.chooses.Load(), ""
	if v.chooses.Load() {
		v.stop.hint = "Close the file chooser first."
	}
	v.more.text = "Show detail"
	if v.detailed {
		v.more.text = "Hide detail"
	}
	v.saveLog.text, v.retry.text, v.open.text = "Save Log…", "Try Again", "Open"
	v.resend.text, v.restore.text, v.resend.hint, v.restore.hint = "Send Again…", "Restore the Backup…", "", ""
	v.dead.text = "Remote Does Not Start…"
	if v.send == sendRescue && v.made == "" {
		v.resend.text = "Restore…"
	}
	if v.stage == linkAsks {
		const why = "The last write has no known result. This sends "
		v.resend.hint = why + v.rescue.name + " to the " + string(v.rescue.model) + " again."
		v.restore.hint = why + filepath.Base(v.rescue.backup) + " back to the " + string(v.rescue.model) + "."
	}
	for _, b := range []*control{&v.saveLog, &v.retry, &v.open, &v.close, &v.resend, &v.restore, &v.dead} {
		b.off, b.primary = v.saving, false
	}
	if v.saveLog.hint = ""; v.log == nil {
		v.saveLog.off, v.saveLog.hint = true, "No port was open, so there is no log."
	}
	if main := v.main(); v.stage == linkEnded && main != &v.close {
		main.primary = !v.saving
	}
	for _, b := range v.controls() {
		a.AddWidget(b)
		b.ring = true // The keys work at once, so show where.
		// At the start of a stage, the dialog still has the focus, and Guigui offers
		// a key to all its buttons. That key must not answer a question.
		b.strict = true
	}
	return nil
}

// linkRows is the number of ports in view. More ports scroll.
const linkRows = 5

// rim draws the border of a list above its rows, which scroll under it.
type rim struct{ guigui.DefaultWidget }

func (v *rim) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	border(c, dst, b.Bounds(), theme.edge, 2*bw.UnitSize(c)/9, 1)
}

// linkText adds a text of the dialog. It can have many lines.
type linkText func(t *bw.Text, value string, clr color.Color, scale float64, bold bool)

// toClassic reports whether the dialog sends a file to a Classic remote.
func (v *link) toClassic() bool { return v.send != sendNothing && !v.sendsUSB() }

// buildPorts shows the list of the ports and the entry for a path.
func (v *link) buildPorts(c *guigui.Context, a *guigui.ChildAdder) {
	if !v.sendsUSB() {
		v.buildPath(a)
	}
	v.buildPlaces(c, a)
}

func (v *link) buildPath(a *guigui.ChildAdder) {
	a.AddWidget(&v.path)
	v.path.mono, v.path.hint = true, "Path of the port"
	v.path.SetVerticalAlign(bw.VerticalAlignMiddle)
	if v.path.Value() != v.port { // No handler is present yet.
		v.path.load(v.port)
	}
	v.path.OnValueChanged(func(_ *guigui.Context, text string, _ bool) { v.port = text })
	v.path.command = func(*guigui.Context) bool { return false }
	v.path.OnHandleButtonInput(func(*guigui.Context, *guigui.WidgetBounds) guigui.HandleInputResult {
		if !inpututil.IsKeyJustPressed(ebiten.KeyEnter) {
			return guigui.HandleInputResult{}
		}
		if !v.accept.off {
			v.accept.act()
		}
		return guigui.HandleInputByWidget(&v.path)
	})
}

func (v *link) buildPlaces(c *guigui.Context, a *guigui.ChildAdder) {
	if len(v.places()) == 0 {
		a.AddWidget(&v.none)
		v.none.icon, v.none.mark, v.none.scale = "info", theme.subtle, 1
		setNote(&v.none.text, "")
		things, connect := "serial ports", "the USB to serial adapter"
		if v.takesUSB() {
			things, connect = "USB remotes or serial ports", "the USB cable of the remote or the USB to serial adapter"
		}
		listed, typed := " Type the path of the port below. ", " You can also type the path of the port below."
		if v.sendsUSB() {
			things, connect, listed, typed = "USB remotes", "the USB cable of the remote", " ", ""
		}
		switch {
		case v.listing:
			setLead(&v.none.text, "Looking for "+things+"…", "", theme.ink, theme.ink)
		case v.noList != "":
			setLead(&v.none.text, "Prontosaurus cannot list the "+things+".", listed+v.noList, theme.ink, theme.ink)
		default:
			setLead(&v.none.text, "No "+things+" found.", " Connect "+connect+", then press List Again."+typed, theme.ink, theme.ink)
		}
		return
	}
	v.view.content = &v.list
	a.AddWidget(&v.view)
	if len(v.places()) > linkRows {
		a.AddWidget(&v.rim)
		c.SetPassthrough(&v.rim, true)
	}
	list := &v.list
	list.rows, list.ring = list.rows[:0], true
	for _, p := range v.places() {
		row := line{icon: "link", text: p.Name, note: p.Path}
		if p.Name == "" {
			row.text, row.note = p.Path, ""
		}
		list.rows = append(list.rows, row)
	}
	at := slices.IndexFunc(v.places(), func(p classic.Port) bool { return p.Path == strings.TrimSpace(v.port) })
	if at >= 0 && at != list.at {
		v.view.show(list.row(c, at), 0)
	}
	list.at = at
	list.pick = func(i int) { v.port = v.places()[i].Path }
}

// buildWork shows what happens now.
func (v *link) buildWork(text linkText) {
	port := strings.TrimSpace(v.port)
	status, hint := "Waiting for the remote to answer on "+port+"…", "Keep the cable connected."
	done, total := v.done.Load(), v.total.Load()
	switch {
	case v.halted:
		status, hint = "Stopping…", "This can take some seconds."
	case v.chooses.Load():
		status, hint = "Choose a name for the backup in the file chooser.", "The port opens after that."
	case v.percent() >= 0:
		status = "Copying the configuration from the remote…"
		hint = fmt.Sprintf("%d of %d KiB. Keep the cable connected. A full RU940 takes about two minutes.", done>>10, (total+1023)>>10)
	}
	switch {
	case v.send == sendLearn:
		status, hint = v.learnTexts()
	case v.sendsUSB():
		status, hint = v.restoreTexts()
	case v.send != sendNothing:
		status, hint = v.sendTexts()
	case v.backup && v.usb && !v.halted:
		status, hint = v.usbTexts()
	}
	text(&v.status, status, theme.ink, 1, false)
	if v.sent { // The person cannot stop now, and must see why.
		text(&v.hint, hint, theme.ink, 1, false)
	} else {
		text(&v.hint, hint, theme.subtle, smallText, false)
	}
	if v.percent() >= 0 {
		text(&v.amount, fmt.Sprintf("%d%%", v.percent()), theme.ink, 1, false)
		v.amount.SetHorizontalAlign(bw.HorizontalAlignEnd)
		v.amount.SetVerticalAlign(bw.VerticalAlignMiddle)
	}
}

// buildOutcome shows the result or the failure.
func (v *link) buildOutcome(a *guigui.ChildAdder, text linkText) {
	o := &v.outcome
	v.tell(a, o.level, o.title, o.text)

	if o.command != "" {
		e := &v.command
		a.AddWidget(e)
		e.mono, e.bare = true, true
		e.SetEditable(false)
		e.SetVerticalAlign(bw.VerticalAlignMiddle)
		e.command = func(*guigui.Context) bool { return false }
		e.OnHandleButtonInput(func(*guigui.Context, *guigui.WidgetBounds) guigui.HandleInputResult {
			return guigui.HandleInputResult{}
		})
		if e.Value() != o.command {
			e.load(o.command)
		}
	}
	facts := o.facts
	if v.detailed && v.stage == linkConfirms { // Both together can push the buttons out of a small window.
		facts = nil
	}
	v.names.SetLen(len(facts))
	v.values.SetLen(len(facts))
	for i, f := range facts {
		text(v.names.At(i), f[0], theme.subtle, 1, false)
		text(v.values.At(i), breakable(f[1]), theme.ink, 1, false)
		if o.metered(i) {
			a.AddWidget(&v.meter)
			v.meter.level = o.battery
		}
	}
	if v.detailed {
		text(&v.detail, breakable(o.detail), theme.ink, smallText, false)
	}
	if o.note != "" {
		text(&v.note, o.note, theme.ink, smallText, false)
	}
}

// tell shows the first text of a stage, with the icon of its level. The title is
// bold.
func (v *link) tell(a *guigui.ChildAdder, level int, title, rest string) {
	a.AddWidget(&v.lead)
	v.lead.icon, v.lead.mark, v.lead.scale = "ok", theme.accent.fill, 1
	if level > 0 {
		var t tone
		v.lead.icon, t = severity(level)
		v.lead.mark = t.fill
	}
	setNote(&v.lead.text, "")
	if rest != "" {
		rest = " " + rest
	}
	setLead(&v.lead.text, breakable(title), rest, theme.ink, theme.ink)
}

// main returns the control that Enter runs, or nil. The question has none, so
// that Enter starts a write only on its own button.
func (v *link) main() *control {
	switch {
	case v.stage == linkAsks && v.send == sendRescue:
		return nil // This erases, so Enter starts it only on its own button.
	case v.stage == linkAsks:
		return &v.accept
	case v.stage != linkEnded:
		return nil
	case v.outcome.file != "":
		return &v.open
	case v.outcome.level == 2:
		return &v.retry
	}
	return &v.close
}

// leave returns the control that Esc runs.
func (v *link) leave() *control {
	switch v.stage {
	case linkAsks:
		return &v.cancel
	case linkWorks:
		if v.sent {
			return nil
		}
		return &v.stop
	case linkConfirms:
		return &v.decline
	}
	return &v.close
}

// controls returns the buttons of the stage in the order that Tab visits them.
func (v *link) controls() []*control {
	switch v.stage {
	case linkAsks:
		if v.send == sendRescue {
			return []*control{&v.count, &v.cancel, &v.accept}
		}
		controls := []*control{&v.again}
		if v.send == sendRaw && v.made == "" {
			controls = append(controls, &v.file)
		}
		if v.toClassic() {
			for i := range v.choices.Len() {
				controls = append(controls, v.choices.At(i))
			}
		}
		if v.send == sendFile {
			controls = append(controls, v.ways()...)
		}
		return append(controls, &v.cancel, &v.accept)
	case linkWorks:
		if v.sent {
			return nil
		}
		return []*control{&v.stop}
	case linkConfirms:
		if v.send == sendFile {
			return []*control{&v.tick, &v.decline, &v.write}
		}
		if v.outcome.detail != "" {
			return []*control{&v.more, &v.decline, &v.write}
		}
		return []*control{&v.decline, &v.write}
	case linkEnded:
		var controls []*control
		if v.outcome.detail != "" {
			controls = append(controls, &v.more)
		}
		controls = append(controls, &v.saveLog, &v.close)
		if v.outcome.dead {
			controls = append(controls, &v.dead)
		}
		if v.outcome.rescues {
			controls = append(controls, v.ways()...)
		}
		if main := v.main(); main != &v.close {
			controls = append(controls, main)
		}
		return controls
	}
	return nil
}

// ways returns the buttons for the way out after a write without a known result.
func (v *link) ways() []*control {
	switch {
	case v.sendsUSB():
		return []*control{&v.resend}
	case v.rescue.model == "":
		return nil
	case v.rescue.backup == "":
		return []*control{&v.resend}
	}
	return []*control{&v.resend, &v.restore}
}

// inBody reports whether a control is above the line, not in the row of buttons.
func (v *link) inBody(b *control) bool {
	for i := range v.choices.Len() {
		if v.choices.At(i) == b {
			return true
		}
	}
	return b == &v.again || b == &v.more || b == &v.tick || b == &v.file || b == &v.count
}

// stops returns the widgets in the order that Tab visits them.
func (v *link) stops() []guigui.Widget {
	var stops []guigui.Widget
	switch {
	case v.stage == linkAsks && v.send == sendRescue:
	case v.stage == linkAsks && len(v.places()) > 0:
		stops = append(stops, &v.list)
	case v.stage == linkEnded && v.outcome.command != "":
		stops = append(stops, &v.command)
	}
	for _, b := range v.controls() {
		stops = append(stops, b)
		if b == &v.again && !v.sendsUSB() {
			stops = append(stops, &v.path)
		}
	}
	return stops
}

// first returns the widget that has the focus when a stage starts. During the
// work it is the dialog, so that a key that is still down does not stop the work.
func (v *link) first() guigui.Widget {
	switch {
	case v.stage == linkWorks:
		return v
	case v.stage == linkConfirms:
		return &v.decline // Enter must not start a write at once.
	case v.stage == linkEnded:
		return v.main()
	case v.send == sendRescue:
		return &v.count
	case len(v.places()) > 0:
		return &v.list
	}
	return &v.again
}

// linkPlaces are the parts of the dialog that Draw fills.
type linkPlaces struct {
	height   int
	box, bar image.Rectangle // The box behind the note about the ports or behind the command. The progress.
	foot     int             // The y of the line above the buttons, or 0 without buttons.
}

// place gives put the bounds of each widget for a dialog with this corner and
// width.
func (v *link) place(c *guigui.Context, at image.Point, width int, put func(w guigui.Widget, r image.Rectangle)) linkPlaces {
	u, room := bw.UnitSize(c), ringRoom(c)
	px := func(n int) int { return n * u / 27 }
	left, right, y := at.X+px(20), at.X+width-px(20), at.Y+u/2
	var p linkPlaces
	text := func(w guigui.Widget, gap, left int) { // A text of any number of lines.
		y += gap
		height := w.Measure(c, guigui.FixedWidthConstraints(right-left)).Y
		put(w, image.Rect(left, y, right, y+height))
		y += height
	}
	row := func(gap int) image.Rectangle {
		y += gap + u
		return image.Rect(left, y-u, right, y)
	}
	button := func(b *control, r image.Rectangle, end bool) int { // It returns the width.
		_, _, _, width := b.place(c, image.Rectangle{})
		if end {
			r.Min.X = r.Max.X - width
		}
		r.Max.X = r.Min.X + width
		put(b, r.Inset(-room))
		return width
	}

	text(&v.title, 0, left)
	switch v.shown {
	case linkAsks:
		if v.send != sendNothing {
			text(&v.lead, u/3, left)
		}
		text(&v.intro, u/3, left)
		if v.send == sendRescue {
			count := row(u / 3)
			count.Min.X += button(&v.count, count, false) + u/3
			put(&v.status, count)
			break
		}
		if !v.toClassic() {
			text(&v.models, px(3), left)
		}
		head := row(u / 3)
		head.Max.X -= button(&v.again, head, true) + u/3
		put(&v.head, head)
		y += px(4)
		if len(v.places()) == 0 {
			top := y
			y += px(10)
			text(&v.none, 0, left+px(10))
			y += px(10)
			p.box = image.Rect(left, top, right, y)
		} else {
			height := min(len(v.places()), linkRows)*u + 2*boxEdge(c)
			put(&v.view, image.Rect(left, y, right, y+height))
			put(&v.rim, image.Rect(left, y, right, y+height))
			y += height
		}
		if v.send == sendLearn {
			break
		}
		path := row(px(9))
		put(&v.label, image.Rect(left, path.Min.Y, left+2*u, path.Max.Y))
		path.Min.X += 2 * u
		if v.send == sendRaw {
			if v.made == "" {
				path.Min.X += button(&v.file, path, false) + u/3
			}
			put(&v.raw, path)
			if v.unread != "" {
				text(&v.note, px(9), left)
			}
		} else {
			put(&v.path, path)
		}
		if v.warnsUSB() {
			text(&v.lead, u/3, left)
		}
		if v.toClassic() {
			kind := row(px(9))
			put(&v.kind, image.Rect(left, kind.Min.Y, left+2*u, kind.Max.Y))
			kind.Min.X += 2 * u
			for i := range v.choices.Len() {
				kind.Min.X += button(v.choices.At(i), kind, false) + px(6)
			}
		}
	case linkWorks:
		text(&v.status, u/3, left)
		if v.percent() >= 0 {
			bar := row(px(3))
			put(&v.amount, image.Rect(bar.Max.X-2*u, bar.Min.Y, bar.Max.X, bar.Max.Y))
			p.bar = image.Rect(bar.Min.X, bar.Min.Y+(u-px(8))/2, bar.Max.X-2*u, bar.Min.Y+(u+px(8))/2)
		}
		text(&v.hint, px(3), left)
	case linkConfirms, linkEnded:
		text(&v.lead, u/3, left)
		left += v.lead.indent(c) // The rest is under the text, not under the icon.
		if v.outcome.command != "" {
			p.box = row(px(9))
			put(&v.command, p.box)
		}
		y += u / 3
		for i := range v.names.Len() {
			name := left + px(170)
			top := y + px(3)
			if v.outcome.metered(i) {
				size, line := v.meter.Measure(c, guigui.Constraints{}), v.names.At(i).Measure(c, guigui.Constraints{}).Y
				at := image.Pt(name, top+(line-size.Y)/2)
				put(&v.meter, image.Rectangle{Min: at, Max: at.Add(size)})
				name += size.X + px(9)
			}
			height := v.values.At(i).Measure(c, guigui.FixedWidthConstraints(right-name)).Y
			put(v.names.At(i), image.Rect(left, top, left+px(161), top+height))
			put(v.values.At(i), image.Rect(name, top, right, top+height))
			y = top + height
		}
		if v.shown == linkConfirms && v.send == sendFile {
			tick := row(u / 3)
			tick.Min.X -= u / 2 // The icon starts where the texts start.
			button(&v.tick, tick, false)
			text(&v.none, px(3), left)
		}
		if v.outcome.detail != "" {
			button(&v.more, row(px(6)), false)
		}
		if v.detailed {
			text(&v.detail, px(6), left)
		}
		if v.outcome.note != "" {
			text(&v.note, u/3, left)
		}
		left = at.X + px(20)
	}

	controls := v.controls()
	if len(controls) == 0 {
		p.height = y + u/2 - at.Y
		return p
	}
	p.foot = y + u/2
	buttons := image.Rect(left, p.foot+lineWidth(c)+u/2, right, p.foot+lineWidth(c)+u/2+u)
	p.height = buttons.Max.Y + u/2 - at.Y
	// These are away from the others, as they do not go on.
	apart := func(b *control) bool {
		return b == &v.saveLog || v.shown == linkAsks && (b == &v.resend || b == &v.restore)
	}
	for _, b := range controls {
		if apart(b) {
			buttons.Min.X += button(b, buttons, false) + u/3
		}
	}
	for _, b := range slices.Backward(controls) {
		if !apart(b) && !v.inBody(b) {
			buttons.Max.X -= button(b, buttons, true) + u/3
		}
	}
	return p
}

func (v *link) Measure(c *guigui.Context, _ guigui.Constraints) image.Point {
	width := 560 * bw.UnitSize(c) / 27
	return image.Pt(width, v.place(c, image.Point{}, width, func(guigui.Widget, image.Rectangle) {}).height)
}

func (v *link) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	v.place(c, b.Bounds().Min, b.Bounds().Dx(), l.LayoutWidget)
}

func (v *link) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	r, u := b.Bounds(), bw.UnitSize(c)
	p := v.place(c, r.Min, r.Dx(), func(guigui.Widget, image.Rectangle) {})
	if p.foot > 0 {
		fillRect(dst, image.Rect(r.Min.X, p.foot, r.Max.X, p.foot+lineWidth(c)), theme.line)
	}
	if !p.box.Empty() {
		basicwidgetdraw.DrawRoundedRect(c, dst, p.box, theme.paper, 2*u/9)
		border(c, dst, p.box, theme.line, 2*u/9, 1)
	}
	if !p.bar.Empty() {
		radius := p.bar.Dy() / 2
		basicwidgetdraw.DrawRoundedRect(c, dst, p.bar, theme.raised, radius)
		done := p.bar
		done.Max.X = done.Min.X + max(done.Dy(), done.Dx()*v.percent()/100)
		basicwidgetdraw.DrawRoundedRect(c, dst, done, theme.accent.fill, radius)
		border(c, dst, p.bar, theme.edge, radius, 1)
	}
}

// Tick takes the focus from the widgets behind the dialog, and gives it to the
// first widget of each stage.
func (v *link) Tick(c *guigui.Context, _ *guigui.WidgetBounds) error {
	inside := slices.ContainsFunc(v.stops(), c.IsFocusedOrHasFocusedDescendant) || v.stage == linkWorks && c.IsFocused(v)
	if v.shown == v.stage && !inside {
		focusOn(c, v.first())
	}
	return nil
}

func (v *link) HandleButtonInput(c *guigui.Context, _ *guigui.WidgetBounds) guigui.HandleInputResult {
	pressed := inpututil.IsKeyJustPressed
	run := func(b *control) {
		if b != nil && !b.off {
			b.act()
		}
	}
	switch {
	case v.shown != v.stage: // A key and a press can come in the same tick.
	case pressed(ebiten.KeyEscape):
		run(v.leave())
	case pressed(ebiten.KeyTab) && len(v.stops()) > 0:
		stops := v.stops()
		step := 1
		if ebiten.IsKeyPressed(ebiten.KeyShift) {
			step = len(stops) - 1
		}
		focusOn(c, stops[(max(slices.IndexFunc(stops, c.IsFocusedOrHasFocusedDescendant), 0)+step)%len(stops)])
	case pressed(ebiten.KeyEnter) || pressed(ebiten.KeyNumpadEnter):
		run(v.main())
	}
	// Nothing behind the dialog can have the other keys.
	return guigui.AbortHandlingInputByWidget(v)
}
