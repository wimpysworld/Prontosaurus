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

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/dialog"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/classic"
)

// classicModels are the remotes that the transfer code is made for.
const classicModels = "TS1000, RU890, TSU2000, RU940, RU970 and TSU6000"

// linkStage is what the dialog of link shows.
type linkStage int

const (
	linkClosed linkStage = iota
	linkAsks             // The person chooses a port.
	linkWorks            // The file chooser or the port is open.
	linkEnded            // The result or the failure is in view.
)

// linkOutcome is the result or the failure of the work on a port.
type linkOutcome struct {
	level               int // 0 for a result, 1 for a warning, 2 for a failure.
	title, text, detail string
	command             string      // For a terminal, or empty.
	facts               [][2]string // Each with its label.
	file                string      // The backup that Open opens, or empty.
	note                string      // What became of the log.
}

// link is the dialog that identifies a Classic remote on a serial port, or
// copies its configuration to a file. It never sends a configuration.
type link struct {
	guigui.DefaultWidget
	stage, shown linkStage   // shown is the stage of the last Build.
	backup       bool        // Back Up, not Identify.
	turns        int         // Grows with each change that another goroutine asks for.
	results      chan func() // What the other goroutines ask the window to do.

	ports   []classic.Port
	port    string // The path of the chosen port. It stays while the application runs.
	listing bool   // A list of the ports is on its way.
	noList  string // Why there is no list, or empty.

	halt        context.CancelFunc // Stops the work.
	halted      bool               // The person asked for that.
	leaving     bool               // The window closes after the work.
	chooses     atomic.Bool        // The file chooser for the backup is open.
	done, total atomic.Int64       // The bytes of the backup.

	log      *classic.Log // Of the last session. Nil before the first one.
	saving   bool         // The file chooser for the log is open.
	outcome  linkOutcome
	detailed bool // The detail is in view.

	title, intro, models, head, label bw.Text
	status, amount, hint              bw.Text
	detail, note                      bw.Text
	names, values                     guigui.WidgetSlice[*bw.Text] // Of the facts.
	none, lead                        remark                       // In place of the list. The outcome.
	list                              lines
	view                              scroller // It holds list.
	rim                               rim      // Around view, when the list scrolls.
	path, command                     entry
	again, more                       control
	cancel, accept, stop              control
	saveLog, retry, open, close       control
}

func (v *link) waits() bool { return v.stage != linkClosed }

// askLink opens the dialog for Identify or for Back Up.
func (w *window) askLink(backup bool) {
	if w.busy() {
		return
	}
	w.canvas.screen.end() // The pointer cannot go on behind a dialog.
	v := &w.link
	v.backup, v.stage = backup, linkAsks
	v.listPorts()
}

func (w *window) closeLink() {
	w.link.stage = linkClosed
	w.focus = w.back
}

// listPorts asks for the serial ports, away from the goroutine of the window.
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
		v.results <- func() {
			v.listing, v.ports, v.noList = false, ports, ""
			if err != nil {
				v.ports, v.noList = nil, err.Error()
			}
			// The first USB adapter is the best guess.
			if at := slices.IndexFunc(ports, func(p classic.Port) bool { return p.Name != "" }); v.port == "" && at >= 0 {
				v.port = ports[at].Path
			}
		}
	}()
}

// startLink identifies the remote or backs it up, away from the goroutine of the
// window. Back Up asks for the file first. No port opens before this.
func (w *window) startLink() {
	v := &w.link
	port := strings.TrimSpace(v.port)
	if v.stage != linkAsks || port == "" { // A press and a key can come in the same tick.
		return
	}
	ctx, halt := context.WithCancel(context.Background())
	v.stage, v.halt, v.halted = linkWorks, halt, false
	v.done.Store(0)
	v.total.Store(0)
	backup := v.backup
	v.chooses.Store(backup)
	find := choose(dialog.File().Title("Back up the remote to a file").Filter("Classic Pronto configurations (*.ccf)", "ccf", "CCF").SetStartFile("backup.ccf").Save)
	go func() {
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
			id, failed := reach(ctx, port, file, log, func(done, total int) {
				v.done.Store(int64(done))
				v.total.Store(int64(total))
			})
			if failed == nil || ctx.Err() == nil { // A stop is not a failure.
				o = outcomeOf(port, file, id, failed)
			}
		}
		v.results <- func() { w.endLink(log, o) }
	}()
}

// reach opens the port and does the work: a backup to file, or the questions of
// Identify when file is empty.
func reach(ctx context.Context, port, file string, log *classic.Log, progress func(done, total int)) (*classic.Identity, error) {
	r, err := classic.Open(port, log)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	if file == "" {
		return r.Identify(ctx)
	}
	return nil, r.Backup(ctx, file, progress)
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
	case stopped:
		w.closeLink()
		if w.message = "Stopped."; v.backup {
			w.message = "Stopped. No backup was saved."
		}
	default:
		v.stage = linkAsks
	}
}

// tickLink takes what the other goroutines ask for. A person who closes the
// window during the work stops the work first.
func (w *window) tickLink() {
	v := &w.link
	select {
	case act := <-v.results:
		act()
		v.turns++
	default:
	}
	if ebiten.IsWindowBeingClosed() && v.stage == linkWorks {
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
	var denied *classic.PermissionError
	switch {
	case errors.As(err, &unreadable):
		o.level, o.title = 1, "The copy is saved, but Prontosaurus cannot read it."
		o.text = "The file holds what the remote sent. Keep it. Save the log, and send only the log with your report."
		if unreadable.Path != file {
			o.text = "The file that you chose is there already, so the copy has another name. " + o.text
		}
		o.facts = fileFacts(unreadable.Path)
		return o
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
	case file == "":
		o.title = "Prontosaurus cannot identify the remote."
		o.text = "Try again. If it fails again, save the log and send it with your report."
	default:
		o.title = "Prontosaurus cannot back up the remote."
		o.text = "Try again. If it fails again, save the log and send it with your report."
	}
	if file != "" {
		o.text += " No backup was saved."
	}
	return o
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
	when := id.Date + " " + id.Time // As the remote sent them.
	if d, t := id.Date, id.Time; len(d) == 8 && len(t) == 6 {
		when = d[:4] + "-" + d[4:6] + "-" + d[6:] + " " + t[:2] + ":" + t[2:4] + ":" + t[4:]
	}
	changed := "No"
	if id.Dirty {
		changed = "Yes"
	}
	return [][2]string{
		{"Possible models", models},
		{"Capability codes", codes},
		{"Configuration size", sizeText(int64(id.Size))},
		{"Date and time", when},
		{"Changed on the remote", changed},
	}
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
	v.accept.act = w.startLink
	v.again.act = v.listPorts
	v.stop.act = func() {
		v.halted = true
		v.halt()
	}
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
	k.WriteInt64(v.done.Load() >> 10)
	k.WriteInt64(v.total.Load())
}

func (v *link) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	c.SetButtonInputReceptive(v, true)
	v.shown = v.stage
	text := func(t *bw.Text, value string, clr color.Color, scale float64, bold bool) {
		a.AddWidget(t)
		setNote(t, value)
		setText(t, value, clr, scale, bold)
	}
	title, verb := "Identify a Classic remote", "Identify"
	if v.backup {
		title, verb = "Back up a Classic remote", "Back Up…"
	}
	text(&v.title, title, theme.ink, 1.25, true)

	switch v.stage {
	case linkAsks:
		text(&v.intro, "Connect the cable to the remote and turn the remote on. Close other programs that use the port.", theme.ink, 1, false)
		text(&v.models, "Experimental. It is made for the "+classicModels+", and nobody has tested it with a real remote yet.", theme.subtle, smallText, false)
		text(&v.head, "Serial port", theme.ink, 1, true)
		text(&v.label, "Port", theme.subtle, 1, false)
		v.head.SetVerticalAlign(bw.VerticalAlignMiddle)
		v.label.SetVerticalAlign(bw.VerticalAlignMiddle)
		v.buildPorts(c, a)
	case linkWorks:
		v.buildWork(text)
	case linkEnded:
		v.buildOutcome(a, text)
	}

	v.again.text, v.again.icon, v.again.off = "List Again", "restart", v.listing
	v.cancel.text, v.stop.text, v.close.text = "Cancel", "Cancel", "Close"
	v.accept.text, v.accept.off, v.accept.hint = verb, strings.TrimSpace(v.port) == "", ""
	if v.accept.off {
		v.accept.hint = "Choose a port first."
	}
	v.accept.primary = !v.accept.off // The text of a control that is off is faint.
	v.stop.off, v.stop.hint = v.halted || v.chooses.Load(), ""
	if v.chooses.Load() {
		v.stop.hint = "Close the file chooser first."
	}
	v.more.text = "Show detail"
	if v.detailed {
		v.more.text = "Hide detail"
	}
	v.saveLog.text, v.retry.text, v.open.text = "Save Log…", "Try Again", "Open"
	for _, b := range []*control{&v.saveLog, &v.retry, &v.open, &v.close} {
		b.off, b.primary = v.saving, false
	}
	if main := v.main(); v.stage == linkEnded && main != &v.close {
		main.primary = !v.saving
	}
	for _, b := range v.controls() {
		a.AddWidget(b)
		b.ring = true // The keys work at once, so show where.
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

// buildPorts shows the list of the ports and the entry for a path.
func (v *link) buildPorts(c *guigui.Context, a *guigui.ChildAdder) {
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

	if len(v.ports) == 0 {
		a.AddWidget(&v.none)
		v.none.icon, v.none.mark, v.none.scale = "info", theme.subtle, 1
		setNote(&v.none.text, "")
		switch {
		case v.listing:
			setLead(&v.none.text, "Looking for serial ports…", "", theme.ink, theme.ink)
		case v.noList != "":
			setLead(&v.none.text, "Prontosaurus cannot list the serial ports.", " Type the path of the port below. "+v.noList, theme.ink, theme.ink)
		default:
			setLead(&v.none.text, "No serial ports found.", " Connect the USB to serial adapter, then press List Again. You can also type the path of the port below.", theme.ink, theme.ink)
		}
		return
	}
	v.view.content = &v.list
	a.AddWidget(&v.view)
	if len(v.ports) > linkRows {
		a.AddWidget(&v.rim)
		c.SetPassthrough(&v.rim, true)
	}
	list := &v.list
	list.rows, list.ring = list.rows[:0], true
	for _, p := range v.ports {
		row := line{icon: "link", text: p.Name, note: p.Path}
		if p.Name == "" {
			row.text, row.note = p.Path, ""
		}
		list.rows = append(list.rows, row)
	}
	at := slices.IndexFunc(v.ports, func(p classic.Port) bool { return p.Path == strings.TrimSpace(v.port) })
	if at >= 0 && at != list.at {
		v.view.show(list.row(c, at), 0)
	}
	list.at = at
	list.pick = func(i int) { v.port = v.ports[i].Path }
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
	text(&v.status, status, theme.ink, 1, false)
	text(&v.hint, hint, theme.subtle, smallText, false)
	if v.percent() >= 0 {
		text(&v.amount, fmt.Sprintf("%d%%", v.percent()), theme.ink, 1, false)
		v.amount.SetHorizontalAlign(bw.HorizontalAlignEnd)
		v.amount.SetVerticalAlign(bw.VerticalAlignMiddle)
	}
}

// buildOutcome shows the result or the failure.
func (v *link) buildOutcome(a *guigui.ChildAdder, text linkText) {
	o := &v.outcome
	a.AddWidget(&v.lead)
	v.lead.icon, v.lead.mark, v.lead.scale = "ok", theme.accent.fill, 1
	if o.level > 0 {
		var t tone
		v.lead.icon, t = severity(o.level)
		v.lead.mark = t.fill
	}
	setNote(&v.lead.text, "")
	rest := ""
	if o.text != "" {
		rest = " " + o.text
	}
	setLead(&v.lead.text, breakable(o.title), rest, theme.ink, theme.ink)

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
	v.names.SetLen(len(o.facts))
	v.values.SetLen(len(o.facts))
	for i, f := range o.facts {
		text(v.names.At(i), f[0], theme.subtle, 1, false)
		text(v.values.At(i), breakable(f[1]), theme.ink, 1, false)
	}
	if v.detailed {
		text(&v.detail, breakable(o.detail), theme.ink, smallText, false)
	}
	if o.note != "" {
		text(&v.note, o.note, theme.ink, smallText, false)
	}
}

// main returns the control that Enter runs, or nil.
func (v *link) main() *control {
	switch {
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
		return &v.stop
	}
	return &v.close
}

// controls returns the buttons of the stage in the order that Tab visits them.
func (v *link) controls() []*control {
	switch v.stage {
	case linkAsks:
		return []*control{&v.again, &v.cancel, &v.accept}
	case linkWorks:
		return []*control{&v.stop}
	case linkEnded:
		var controls []*control
		if v.outcome.detail != "" {
			controls = append(controls, &v.more)
		}
		controls = append(controls, &v.saveLog, &v.close)
		if main := v.main(); main != &v.close {
			controls = append(controls, main)
		}
		return controls
	}
	return nil
}

// stops returns the widgets in the order that Tab visits them.
func (v *link) stops() []guigui.Widget {
	var stops []guigui.Widget
	switch {
	case v.stage == linkAsks && len(v.ports) > 0:
		stops = append(stops, &v.list)
	case v.stage == linkEnded && v.outcome.command != "":
		stops = append(stops, &v.command)
	}
	for _, b := range v.controls() {
		stops = append(stops, b)
		if b == &v.again {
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
	case v.stage == linkEnded:
		return v.main()
	case len(v.ports) > 0:
		return &v.list
	}
	return &v.again
}

// linkPlaces are the parts of the dialog that Draw fills.
type linkPlaces struct {
	height   int
	box, bar image.Rectangle // The box behind the note about the ports or behind the command. The progress.
	foot     int             // The y of the line above the buttons.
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
		text(&v.intro, u/3, left)
		text(&v.models, px(3), left)
		head := row(u / 3)
		head.Max.X -= button(&v.again, head, true) + u/3
		put(&v.head, head)
		y += px(4)
		if len(v.ports) == 0 {
			top := y
			y += px(10)
			text(&v.none, 0, left+px(10))
			y += px(10)
			p.box = image.Rect(left, top, right, y)
		} else {
			height := min(len(v.ports), linkRows)*u + 2*boxEdge(c)
			put(&v.view, image.Rect(left, y, right, y+height))
			put(&v.rim, image.Rect(left, y, right, y+height))
			y += height
		}
		path := row(px(9))
		put(&v.label, image.Rect(left, path.Min.Y, left+2*u, path.Max.Y))
		path.Min.X += 2 * u
		put(&v.path, path)
	case linkWorks:
		text(&v.status, u/3, left)
		if v.percent() >= 0 {
			bar := row(px(3))
			put(&v.amount, image.Rect(bar.Max.X-2*u, bar.Min.Y, bar.Max.X, bar.Max.Y))
			p.bar = image.Rect(bar.Min.X, bar.Min.Y+(u-px(8))/2, bar.Max.X-2*u, bar.Min.Y+(u+px(8))/2)
		}
		text(&v.hint, px(3), left)
	case linkEnded:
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
			height := v.values.At(i).Measure(c, guigui.FixedWidthConstraints(right-name)).Y
			put(v.names.At(i), image.Rect(left, top, name-u/3, top+height))
			put(v.values.At(i), image.Rect(name, top, right, top+height))
			y = top + height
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

	p.foot = y + u/2
	buttons := image.Rect(left, p.foot+lineWidth(c)+u/2, right, p.foot+lineWidth(c)+u/2+u)
	p.height = buttons.Max.Y + u/2 - at.Y
	for _, b := range slices.Backward(v.controls()) {
		switch b {
		case &v.again, &v.more: // They are in the body.
		case &v.saveLog: // Away from the others, as it does not close the dialog.
			button(b, buttons, false)
		default:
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
	fillRect(dst, image.Rect(r.Min.X, p.foot, r.Max.X, p.foot+lineWidth(c)), theme.line)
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
	case pressed(ebiten.KeyTab):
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
