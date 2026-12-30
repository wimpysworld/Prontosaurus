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
	"github.com/hajimehoshi/dialog"

	"github.com/wimpysworld/Prontosaurus/internal/classic"
)

// linkSend is what the dialog of link sends to a remote.
type linkSend int

const (
	sendNothing linkSend = iota // Identify or Back Up.
	sendFile                    // Write: the open file, after a backup.
	sendBackup                  // Restore: the backup of a write without a known result.
)

// rescue is the backup that Restore sends, and the model that it is for.
type rescue struct {
	model  classic.Model
	backup string
}

// errOpenFile tells that the person chose the open file for the backup.
var errOpenFile = errors.New("the backup cannot have the name of the open file")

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

// writeState tells whether the open file can go to a remote. Write sends the
// file as it is on the disk, so the file must have no change that is not there.
func (w *window) writeState() commandState {
	d := &w.doc
	switch {
	case d.File().IsZero():
		return commandState{off: true}
	case d.Traits().PanelWord != "panel": // Only the Classic format has this word.
		return commandState{off: true, why: "Only a Classic configuration (CCF) can go to a remote."}
	case d.Changed || d.Path == "" || w.unfinished():
		return commandState{off: true, why: "Save the changes first."}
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
	models, _ := v.fits(w.doc.Disk())
	w.askLink(false)
	v.send, v.data, v.name, v.offers, v.model = sendFile, w.doc.Disk(), w.doc.FileName(), models, ""
	if at := slices.Index(models, classic.Model(w.doc.Remote())); at >= 0 || len(models) == 1 {
		v.model = models[max(at, 0)]
	}
}

// askRestore shows the first step for the backup of the last write without a
// known result.
func (v *link) askRestore() {
	if v.stage != linkAsks && v.stage != linkEnded || v.rescue.backup == "" {
		return
	}
	if v.stage == linkEnded {
		v.listPorts()
	}
	v.send, v.stage = sendBackup, linkAsks
	v.offers, v.model = []classic.Model{v.rescue.model}, v.rescue.model
}

// startSend writes the file or restores the backup, away from the goroutine of
// the window. Write asks for the name of its backup first. No port opens before
// this, and nothing goes to the remote before the person answers the question.
func (w *window) startSend() {
	v := &w.link
	port := strings.TrimSpace(v.port)
	if v.stage != linkAsks || port == "" || v.model == "" || v.remote() != nil { // A press and a key can come in the same tick.
		return
	}
	ctx, halt := context.WithCancel(context.Background())
	v.stage, v.halt, v.halted, v.sent = linkWorks, halt, false, false
	v.done.Store(0)
	v.total.Store(0)
	v.phase.Store(int64(classic.Checking))
	answer := make(chan bool, 1)
	v.answer = answer
	restore, data, model, backup, open := v.send == sendBackup, v.data, v.model, v.rescue.backup, w.doc.Path
	v.chooses.Store(!restore)
	find := choose(dialog.File().Title("Back up the remote before the write").Filter("Classic Pronto configurations (*.ccf)", "ccf", "CCF").SetStartFile(startName(string(model), "ccf")).Save)
	go func() {
		var err error
		if !restore {
			backup, err = find()
			v.chooses.Store(false)
		}
		var log *classic.Log
		var o linkOutcome
		switch {
		case errors.Is(err, dialog.ErrCancelled): // The dialog asks for the port again.
		case err != nil:
			o = linkOutcome{level: 2, title: "Prontosaurus cannot open the file chooser.", text: "Nothing was written.", detail: err.Error()}
		case ctx.Err() == nil:
			agreed := false
			failed := backupName(backup, open, restore)
			if failed == nil {
				log = &classic.Log{}
				failed = transfer(ctx, port, data, model, backup, restore, log, func(s classic.Stage, done, total int) {
					v.phase.Store(int64(s))
					v.done.Store(int64(done))
					v.total.Store(int64(total))
				}, func(t classic.Target) bool {
					v.results <- func() { v.ask(port, t) }
					select {
					case agreed = <-answer:
					case <-ctx.Done(): // A stop is an answer too.
					}
					return agreed
				})
			}
			o = sendOutcome(port, backup, restore, failed, classic.Stage(v.phase.Load()), agreed, ctx.Err() != nil)
		}
		v.results <- func() {
			switch {
			case o.restores:
				v.rescue = rescue{model, backup}
			case o.level == 0 && o.title != "": // The remote has what the person sent.
				v.rescue = rescue{}
			}
			w.endLink(log, o)
		}
	}()
}

// backupName refuses a name that a write must not use for its backup: the open
// file, or a file that is there already.
func backupName(backup, open string, restore bool) error {
	if restore {
		return nil
	}
	if a, err := filepath.Abs(backup); err == nil && open != "" {
		if b, err := filepath.Abs(open); err == nil && a == b {
			return errOpenFile
		}
	}
	if _, err := os.Lstat(backup); err == nil {
		return &fs.PathError{Op: "backup", Path: backup, Err: fs.ErrExist}
	}
	return nil
}

// transfer opens the port, and writes the file or restores the backup.
func transfer(ctx context.Context, port string, data []byte, model classic.Model, backup string, restore bool, log *classic.Log, progress func(classic.Stage, int, int), confirm func(classic.Target) bool) error {
	r, err := classic.Open(port, log)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	if restore {
		return r.Restore(ctx, model, backup, progress, confirm)
	}
	return r.Write(ctx, data, model, backup, progress, confirm)
}

// ask shows the question about the write. After a stop, the work has its answer
// already.
func (v *link) ask(port string, t classic.Target) {
	if v.stage != linkWorks || v.halted || v.leaving {
		return
	}
	model := string(t.Model)
	o := linkOutcome{level: 1, title: "Replace the whole configuration in the " + model + "?"}
	o.text = "The backup is complete, and a second copy of the remote is the same. Nothing can stop the write after you press the button."
	o.facts = [][2]string{{"Model", model}, {"Port", port}}
	if v.send == sendBackup {
		o.title = "Send the backup to the " + model + "?"
		o.text = "This replaces what the remote holds now. Nothing can stop the write after you press the button."
		o.facts = append(o.facts, [2]string{"Backup", filepath.Base(t.Backup) + "\n" + sizeText(int64(t.NewSize))})
	} else {
		o.facts = append(o.facts,
			[2]string{"In the remote now", sizeText(int64(t.Size)) + "\n" + whenText(t.Date, t.Time)},
			[2]string{"New configuration", v.name + "\n" + sizeText(int64(t.NewSize))},
			[2]string{"Backup", filepath.Base(t.Backup)})
	}
	o.facts = append(o.facts, [2]string{"Folder", filepath.Dir(t.Backup)})
	v.outcome, v.detailed, v.stage = o, false, linkConfirms
}

// reply gives the work the answer to the question. The work goes on to its end
// in both cases.
func (v *link) reply(yes bool) {
	if v.stage != linkConfirms { // A press and a key can come in the same tick.
		return
	}
	v.stage, v.sent, v.halted = linkWorks, yes, !yes
	v.answer <- yes
}

// backupFacts tells where the backup is, or returns nil when there is none.
func backupFacts(path string) [][2]string {
	if _, err := os.Stat(path); err != nil {
		return nil
	}
	return [][2]string{{"Backup", filepath.Base(path)}, {"Folder", filepath.Dir(path)}}
}

// sendOutcome returns what the dialog shows after Write or Restore. The stage is
// the last one that the work reached. After a stop or the answer Cancel, the
// outcome has only a text for the status line.
func sendOutcome(port, backup string, restore bool, err error, stage classic.Stage, agreed, stopped bool) linkOutcome {
	var uncertain *classic.UncertainError
	switch {
	case err == nil && restore:
		return linkOutcome{title: "The remote has the backup again.", text: "To check it, back up the remote again.", facts: backupFacts(backup)}
	case err == nil:
		return linkOutcome{title: "The remote has the new configuration.", text: "To check it, back up the remote again.", facts: backupFacts(backup)}
	case errors.As(err, &uncertain):
		return linkOutcome{
			level: 1, restores: true, detail: err.Error(), facts: backupFacts(backup),
			title: "Prontosaurus cannot tell whether the write worked.",
			text: "The remote did not confirm the new configuration, but it can still have it." +
				"\n1. Do not remove the batteries." +
				"\n2. Wait one minute, then look at the remote." +
				"\n3. If the remote works, back it up again and compare the copy with the file that you sent." +
				"\n4. If the remote does not work, press Restore the Backup…",
		}
	}
	const nothing = "Nothing was written."
	o := linkOutcome{level: 2, title: nothing, detail: err.Error()}
	var unreadable *classic.UnreadableError
	var fault linkOutcome
	named := errors.Is(err, errOpenFile) || errors.Is(err, fs.ErrExist) // The file at this name is not a backup.
	if !named && (stopped || errors.Is(err, classic.ErrDeclined)) {
		o = linkOutcome{said: nothing}
		if stopped {
			o.said = "Stopped. " + nothing
		}
		if !restore && backupFacts(backup) != nil {
			o.said += " The backup is " + filepath.Base(backup) + "."
		}
		return o
	}
	switch {
	case errors.Is(err, errOpenFile):
		o.text = "The backup cannot have the name of the open file. Try again, and choose a new name."
	case named:
		o.text = "A file with this name is there already, and a backup before a write never replaces a file. Try again, and choose a new name."
	case errors.Is(err, classic.ErrModel) && restore:
		o.text = "The remote on " + port + " is another model than the backup is for. Connect the remote that the backup is from."
	case errors.Is(err, classic.ErrModel):
		o.text = "The remote on " + port + " is another model than the file is for. Open the configuration of this remote, or connect the other remote."
	case errors.As(err, &unreadable):
		o.text = "The copy of the remote is saved, but Prontosaurus cannot read it, so it cannot go back to the remote after a write. Keep the file. Save the log, and send only the log with your report."
		o.facts = fileFacts(unreadable.Path)
		return o
	case fault.portFault(port, err):
		o.text, o.command = fault.title+" "+fault.text, fault.command
	case stage == classic.Comparing:
		o.text = "The comparison of the backup with a second copy of the remote did not pass. Try again. If it fails again, save the log and send it with your report."
	case agreed:
		o.text = "The remote did not pass the last check before the write. The remote or its configuration can have changed after the backup. Try again."
	case restore:
		o.text = "Prontosaurus cannot restore the backup. Try again. If it fails again, save the log and send it with your report."
	default:
		o.text = "Prontosaurus stopped before the write. Try again. If it fails again, save the log and send it with your report."
	}
	if !named {
		if o.facts = backupFacts(backup); o.facts != nil && !restore {
			o.text += " The backup of the remote is saved."
		}
	}
	return o
}

// buildSend shows the warning of the first step of Write or Restore, and the
// models.
func (v *link) buildSend(a *guigui.ChildAdder, text linkText) {
	if v.send == sendFile {
		v.tell(a, 1, "This replaces the whole configuration in the remote with "+v.name+".", "It is experimental, and only a real RU940 has passed a test. A write that fails can leave the remote without a usable configuration, so Prontosaurus backs up the remote first.")
	} else {
		v.tell(a, 1, "This sends the backup to the remote, and replaces what the remote holds now.", "It is experimental, and nobody has tested it with a real remote yet. The backup is "+breakable(v.rescue.backup)+".")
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
	case v.sent:
		return "Checking the remote once more…", stays
	case v.halted:
		return "Stopping…", "This can take some seconds. Nothing was written."
	case v.chooses.Load():
		return "Choose a new name for the backup in the file chooser.", "The port opens after that."
	case stage == classic.BackingUp:
		return "Backing up the remote…", amount + "Keep the cable connected. Nothing is written yet."
	case stage == classic.Comparing:
		return "Comparing the backup with the remote…", amount + "The remote sends its configuration a second time. Nothing is written yet."
	}
	return "Checking the remote on " + strings.TrimSpace(v.port) + "…", "Keep the cable connected."
}
