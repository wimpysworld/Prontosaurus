package desktop

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"

	"github.com/wimpysworld/Prontosaurus/internal/classic"
	"github.com/wimpysworld/Prontosaurus/internal/ng"
	"github.com/wimpysworld/Prontosaurus/internal/settings"
)

// linkSend is what the dialog of link sends to a remote.
type linkSend int

const (
	sendNothing linkSend = iota // Identify or Back Up.
	sendFile                    // Write: the open file.
	sendAgain                   // Send Again: the file of a write without a known result.
	sendBackup                  // Restore the Backup: the one from before that write.
	sendRaw                     // Restore, or Write of a Pronto NG file: raw data to a USB remote.
	sendRescue                  // Clear Configuration, for a USB remote that does not start.
	sendLearn                   // Learn a code. It sends no file, and it changes nothing in the remote.
)

// rescue is the way out after a write without a known result. The zero value
// tells that there is no such write.
type rescue struct {
	data   []byte // What Send Again sends.
	name   string // The name of that file.
	model  classic.Model
	backup string // The path of what Restore sends, or empty.
	older  bool   // The backup is from a write before this one, maybe of another remote.
}

// errCopy tells that the known copy cannot replace a backup any more.
var errCopy = errors.New("the copy of the remote changed or went away during the question")

// linkAnswer is the answer to the question about a write.
type linkAnswer struct{ yes, backup bool }

// fits returns the models that Write accepts for a file, or why it accepts none.
// It keeps the last answer, because the check reads the whole file.
func (v *link) fits(data []byte) ([]classic.Model, string) {
	if len(data) == 0 || len(v.checked) != len(data) || &v.checked[0] != &data[0] {
		v.checked, v.unfit = data, ""
		var err error
		if v.fitted, err = classic.WriteModels(data); err != nil {
			v.unfit = "This file cannot go to a remote: " + err.Error() + "."
		}
	}
	return v.fitted, v.unfit
}

// forClassic reports whether the open file is a Classic one. Only that format has
// this word.
func (w *window) forClassic() bool { return w.doc.Traits().PanelWord == "panel" }

// usbModel returns the model of the open file when Write can send the file over
// USB, or an empty text.
func (w *window) usbModel() string {
	for _, r := range w.doc.Remotes() {
		if slices.ContainsFunc(ng.Restorables(), func(known ng.Restorable) bool { return known.Model == r.Name }) {
			return r.Name
		}
	}
	return ""
}

// writeState tells whether the open file can go to a remote. Write sends the
// file as it is on the disk, so the file must have no change that is not there.
func (w *window) writeState() commandState {
	d := &w.doc
	switch {
	case d.File().IsZero():
		return commandState{off: true}
	case !w.forClassic() && w.usbModel() == "":
		return commandState{off: true, why: "Write works only for a Classic file (CCF), and over USB for a file for the " + usbWrites() + "."}
	case !w.forClassic() && !usbHere:
		return commandState{off: true, why: "This file goes to the remote over USB, and that works only on Linux."}
	case d.Changed || d.Path == "" || w.unfinished():
		return commandState{off: true, why: "Save the changes first."}
	case !w.forClassic(): // The conversion takes too long for this function.
		return commandState{}
	}
	_, why := w.link.fits(d.Disk())
	return commandState{off: why != "", why: why}
}

// askWrite opens the dialog for Write. It chooses a model only when the person
// chose it for the file, or when the file fits one model only, because some
// models give the same answer to Identify.
func (w *window) askWrite() {
	if w.busy() {
		return
	}
	v := &w.link
	if !w.forClassic() {
		model := w.usbModel()
		w.askRestore()
		v.made, v.name = model, w.doc.FileName()
		v.convert(w.doc.Disk())
		return
	}
	models, _ := v.fits(w.doc.Disk())
	w.askLink(false)
	v.send, v.data, v.name, v.offers, v.model = sendFile, w.doc.Disk(), w.doc.FileName(), models, ""
	if at := slices.Index(models, classic.Model(w.doc.Remote())); at >= 0 || len(models) == 1 {
		v.model = models[max(at, 0)]
	}
}

// askAgain shows the first step for Send Again or for Restore.
func (v *link) askAgain(send linkSend) {
	if v.stage != linkAsks && v.stage != linkEnded || v.rescue.model == "" {
		return
	}
	if v.stage == linkEnded {
		v.listPorts()
	}
	v.send, v.stage = send, linkAsks
	v.data, v.name = v.rescue.data, v.rescue.name
	v.offers, v.model = []classic.Model{v.rescue.model}, v.rescue.model
}

// startSend sends the file or the backup, away from the goroutine of the window.
// No port opens before this, and nothing is written before the person answers the
// question.
func (w *window) startSend() {
	v := &w.link
	port := strings.TrimSpace(v.port)
	if v.stage != linkAsks || port == "" || v.model == "" || v.remote() != nil { // A press and a key can come in the same tick.
		return
	}
	ctx, halt := context.WithCancel(context.Background())
	v.stage, v.halt, v.halted = linkWorks, halt, false
	v.done.Store(0)
	v.total.Store(0)
	v.phase.Store(int64(classic.Checking))
	answer := make(chan linkAnswer, 1)
	v.answer = answer
	send, way, store, stale := v.send, v.rescue, w.settings, v.stale
	if send == sendFile {
		way = rescue{data: v.data, name: v.name, model: v.model}
		if v.rescue.model == v.model { // A second failure must not lose the backup.
			way.backup, way.older = v.rescue.backup, v.rescue.backup != ""
		}
	}
	go func() {
		log, folder := &classic.Log{}, backupFolder()
		var backup, sum string // The backup of this write, or the one that Restore sends with its checksum.
		var code uint32
		var refused error // Why the write does not start after a yes.
		if send == sendBackup {
			backup = way.backup
			sum, _ = checksum(backup) // Without one, the file does not count as a copy.
		}
		status, err := transfer(ctx, port, send, way, log, func(s classic.Stage, done, total int) {
			v.phase.Store(int64(s))
			v.done.Store(int64(done))
			v.total.Store(int64(total))
		}, func(t classic.Target) (string, bool) {
			code = t.Code
			var known string
			var copied settings.Copy
			if send == sendFile && !stale {
				copied = settings.Load(store).Copies[code]
				known = knownCopy(copied, t.Status)
			}
			if known != "" {
				way.backup, way.older = known, false
			}
			v.results <- func() { v.ask(port, t, known, folder) }
			var a linkAnswer
			select {
			case a = <-answer:
			case <-ctx.Done(): // A stop is an answer too.
			}
			switch {
			case a.yes && a.backup:
				var unmade error
				if backup, unmade = newFile(folder, "backup", t.Model, "ccf"); unmade != nil {
					refused = fmt.Errorf("%w: %w", classic.ErrSave, unmade)
				}
			case a.yes && known != "" && knownCopy(copied, t.Status) == "": // The question can be open for a long time.
				refused = errCopy
			}
			return backup, a.yes && refused == nil
		})
		if refused != nil {
			err = refused
		}
		var sent settings.Copy
		var kept bool
		var written string // The copy of the file that went out.
		var lost error     // Why there is none.
		switch {
		case err != nil:
		case send == sendBackup:
			sent, kept = copyAt(backup, status)
			kept = kept && sent.Sum == sum // Another program can change the file during the write.
		default:
			if written, lost = keepSent(folder, way.model, way.data); lost == nil {
				sent, kept = copyAt(written, status)
			}
		}
		if uncertain := (*classic.UncertainError)(nil); errors.As(err, &uncertain) {
			if backup != "" {
				way.backup, way.older = backup, false
			}
			backup = way.backup
		}
		o := sendOutcome(port, backup, send, err, ctx.Err() != nil)
		if o.rescues && way.older {
			o.text += " That backup is from an earlier write, so send it only to the remote that it is from."
		}
		switch {
		case lost != nil:
			o.text += " Prontosaurus could not save its copy of the file that it sent, so the next write starts with a backup."
		case written != "":
			o.facts = [][2]string{{"Copy of the file", filepath.Base(written)}, {"Folder", folder}}
			if backup != "" {
				o.facts = slices.Insert(o.facts, 0, [2]string{"Backup", filepath.Base(backup)})
			}
		}
		v.results <- func() {
			if v.writing() {
				v.leaving = false // The write went on, so the person must see its result.
			}
			switch {
			case o.rescues:
				v.rescue = way
			case o.level == 0 && o.title != "": // The remote has what the person sent.
				v.rescue = rescue{}
			}
			if kept {
				w.keepCopies(func(s *settings.Settings) { s.SetCopy(code, sent) })
			}
			w.endLink(log, o)
		}
	}()
}

// writing reports whether the write command went out. Nothing stops the work
// after that.
func (v *link) writing() bool {
	switch v.send {
	case sendRaw:
		return v.stage == linkWorks && ng.Stage(v.phase.Load()) >= ng.Erasing
	case sendRescue:
		return v.stage == linkWorks
	case sendLearn:
		return false
	}
	return v.stage == linkWorks && v.send != sendNothing && classic.Stage(v.phase.Load()) >= classic.Sending
}

// transfer opens the port, and sends the file or the backup.
func transfer(ctx context.Context, port string, send linkSend, way rescue, log *classic.Log, progress func(classic.Stage, int, int), confirm func(classic.Target) (string, bool)) (classic.Status, error) {
	r, err := classic.Open(port, log)
	if err != nil {
		return classic.Status{}, err
	}
	defer func() { _ = r.Close() }()
	sure := func(t classic.Target) bool {
		_, yes := confirm(t)
		return yes
	}
	switch send {
	case sendAgain:
		return r.SendAgain(ctx, way.data, way.model, progress, sure)
	case sendBackup:
		return r.Restore(ctx, way.model, way.backup, progress, sure)
	}
	return r.Write(ctx, way.data, way.model, progress, confirm)
}

// ask shows the question about the write. Known is the path of a copy that matches
// the remote, or empty. After a stop, the work has its answer already.
func (v *link) ask(port string, t classic.Target, known, folder string) {
	if v.stage != linkWorks || v.halted || v.leaving {
		return
	}
	v.code, v.known, v.folder, v.saves = t.Code, known, folder, v.send == sendFile && known == ""
	model := string(t.Model)
	o := linkOutcome{level: 1, title: "Replace the whole configuration in the " + model + "?"}
	o.text = "You cannot stop the write after it starts."
	o.facts = [][2]string{{"Port", port}, {"Model", model}}
	switch v.send {
	case sendFile:
		now := sizeText(int64(t.Size)) + "\n" + whenText(t.Date, t.Time)
		if t.Dirty {
			now += "\nIt has changes that were made on the remote."
		}
		o.facts = append(o.facts, [2]string{"In the remote now", now}, [2]string{"New configuration", v.name + "\n" + sizeText(int64(t.NewSize))})
	case sendAgain:
		o.title = "Send the file to the " + model + " again?"
		o.text = "This replaces what the remote holds now. " + o.text
		o.facts = append(o.facts, [2]string{"New configuration", v.name + "\n" + sizeText(int64(t.NewSize))})
	default:
		o.title = "Send the backup to the " + model + "?"
		o.text = "This replaces what the remote holds now. " + o.text
		o.facts = append(o.facts,
			[2]string{"Backup", filepath.Base(v.rescue.backup) + "\n" + sizeText(int64(t.NewSize))},
			[2]string{"Folder", filepath.Dir(v.rescue.backup)})
	}
	v.outcome, v.detailed, v.stage = o, false, linkConfirms
}

// buildBackup shows the choice of a backup, and what it means.
func (v *link) buildBackup(a *guigui.ChildAdder) {
	v.tick.text, v.tick.icon, v.tick.flat = "Back up the remote first", "unticked", true
	v.tick.act = func() { v.saves = !v.saves }
	a.AddWidget(&v.none)
	v.none.icon, v.none.mark, v.none.scale = "info", theme.subtle, 1
	setNote(&v.none.text, "")
	switch {
	case v.saves:
		v.tick.icon = "ticked"
		setLead(&v.none.text, "", "The backup goes to "+breakable(v.folder)+", and it never replaces a file.", theme.ink, theme.ink)
	case v.known != "":
		setLead(&v.none.text, "You have a copy with the same size, date and time:", " "+breakable(v.known)+". If you used another program, computer or remote since then, back up first.", theme.ink, theme.ink)
	default:
		v.none.icon, v.none.mark = "warn", theme.warning.fill
		setLead(&v.none.text, "Changes that were made on the remote are lost, such as learned codes.", " Prontosaurus knows no copy that matches the remote.", theme.ink, theme.ink)
	}
}

// reply gives the work the answer to the question. The work goes on to its end
// in both cases.
func (v *link) reply(yes bool) {
	if v.stage != linkConfirms { // A press and a key can come in the same tick.
		return
	}
	v.stage, v.halted = linkWorks, !yes
	v.answer <- linkAnswer{yes, v.saves}
}

// backupFacts tells where the backup is, or returns nil when there is none.
func backupFacts(path string) [][2]string {
	if _, err := os.Stat(path); err != nil {
		return nil
	}
	return [][2]string{{"Backup", filepath.Base(path)}, {"Folder", filepath.Dir(path)}}
}

// sendOutcome returns what the dialog shows after the work. The backup is the one
// that can go back to the remote, or empty. After a stop or the answer Cancel, the
// outcome has only a text for the status line.
func sendOutcome(port, backup string, send linkSend, err error, stopped bool) linkOutcome {
	var uncertain *classic.UncertainError
	switch {
	case err == nil && send == sendBackup:
		return linkOutcome{title: "The remote has the backup again.", text: "To check it, back up the remote again.", facts: backupFacts(backup)}
	case err == nil:
		return linkOutcome{title: "The remote has the new configuration.", text: "To check it, back up the remote again.", facts: backupFacts(backup)}
	case errors.As(err, &uncertain):
		o := linkOutcome{
			level: 1, rescues: true, detail: err.Error(), facts: backupFacts(backup),
			title: "Prontosaurus cannot tell whether the write worked.",
			text: "The remote did not confirm the new configuration, but it can still have it." +
				"\n1. Do not remove the batteries." +
				"\n2. Wait one minute, then look at the remote." +
				"\n3. If the remote works, back it up again and compare the copy with the file that you sent." +
				"\n4. If the remote does not work, press Send Again…",
		}
		if backup != "" {
			o.text += " You can also press Restore the Backup…"
		} else {
			o.text += " There is no backup."
		}
		return o
	}
	const nothing = "Nothing was written."
	if errors.Is(err, fs.ErrExist) { // The file at this path is not the backup.
		backup = ""
	}
	if stopped || errors.Is(err, classic.ErrDeclined) {
		o := linkOutcome{said: nothing}
		if stopped {
			o.said = "Stopped. " + nothing
		}
		if send == sendFile && backupFacts(backup) != nil {
			o.said += " The backup is " + filepath.Base(backup) + "."
		}
		return o
	}
	o := linkOutcome{level: 2, title: nothing, detail: err.Error()}
	var unreadable *classic.UnreadableError
	var fault linkOutcome
	switch {
	case errors.Is(err, classic.ErrModel) && send == sendBackup:
		o.text = "The remote on " + port + " is another model than the backup is for. Connect the remote that the backup is from."
	case errors.Is(err, classic.ErrModel):
		o.text = "The remote on " + port + " is another model than the file is for. Open the configuration of this remote, or connect the other remote."
	case errors.Is(err, classic.ErrChanged):
		o.text = "The remote or its configuration changed since the last step. Try again."
	case errors.As(err, &unreadable):
		o.text = "The copy of the remote is saved, but Prontosaurus cannot read it, so it cannot go back to the remote after a write. Keep the file. Save the log, and send only the log with your report."
		o.facts = fileFacts(unreadable.Path)
		return o
	case errors.Is(err, errCopy):
		o.text = "The copy that matches the remote changed or went away while the question was open. Try again, and back up the remote first."
	case errors.Is(err, fs.ErrExist):
		o.text = "Another file has the name of the backup. Prontosaurus did not change that file. Try again."
	case errors.Is(err, classic.ErrSave):
		o.text = "Prontosaurus cannot save the backup in " + breakable(backupFolder()) + ". Make free space on the disk, and check that you can write to this folder. Then try again."
	case fault.portFault(port, err):
		o.text, o.command = fault.title+" "+fault.text, fault.command
	case send == sendBackup:
		o.text = "Prontosaurus cannot restore the backup. Try again. If it fails again, save the log and send it with your report."
	default:
		o.text = "Prontosaurus stopped before the write. Try again. If it fails again, save the log and send it with your report."
	}
	if o.facts = backupFacts(backup); o.facts != nil && send == sendFile {
		o.text += " The backup of the remote is saved."
	}
	return o
}

// buildSend shows the warning of the first step, and the models.
func (v *link) buildSend(a *guigui.ChildAdder, text linkText) {
	const untested = "It is experimental, and nobody has tested it with a real remote yet."
	switch v.send {
	case sendFile:
		v.tell(a, 1, "This replaces the whole configuration in the remote with "+v.name+".", "It has worked with a real RU940, and the TS1000, RU890 and TSU2000 have the same hardware. Nobody has tested it with a real RU970 or TSU6000 yet. A write that fails can leave the remote without a usable configuration. You can back up the remote in the next step.")
	case sendAgain:
		v.tell(a, 1, "This sends "+v.name+" again, and replaces what the remote holds now.", untested)
	default:
		v.tell(a, 1, "This sends the backup to the remote, and replaces what the remote holds now.", untested+" The backup is "+breakable(v.rescue.backup)+".")
	}
	text(&v.kind, "Model", theme.subtle, 1, false)
	v.kind.SetVerticalAlign(bw.VerticalAlignMiddle)
	v.choices.SetLen(len(v.offers))
	for i, m := range v.offers {
		b := v.choices.At(i)
		b.text, b.selected = string(m), m == v.model
		b.act = func() { v.model = m }
	}
}

// sendTexts returns what Write or Restore does now, and what the person must
// know about it.
func (v *link) sendTexts() (status, hint string) {
	amount := ""
	if v.percent() >= 0 {
		amount = fmt.Sprintf("%d of %d KiB. ", v.done.Load()>>10, (v.total.Load()+1023)>>10)
	}
	const stays = "Do not touch the cable, the remote or the computer. This window stays open until the remote has answered."
	switch stage := classic.Stage(v.phase.Load()); {
	case stage == classic.Restarting:
		return "The remote restarts. This can take a minute.", stays
	case stage == classic.Sending && v.send == sendBackup:
		return "Writing the backup to the " + string(v.model) + "…", amount + stays
	case stage == classic.Sending:
		return "Writing the new configuration to the " + string(v.model) + "…", amount + stays
	case v.halted:
		return "Stopping…", "This can take some seconds. Nothing was written."
	case stage == classic.BackingUp:
		return "Backing up the remote…", amount + "Keep the cable connected. Nothing is written yet."
	}
	return "Checking the remote on " + strings.TrimSpace(v.port) + "…", "Keep the cable connected. Nothing is written yet."
}
