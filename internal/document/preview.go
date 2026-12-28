package document

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/mcf"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
	"github.com/wimpysworld/Prontosaurus/internal/xcf"
)

// PressStep is one line of the preview.
type PressStep struct {
	Text   StepText // Verb starts with "Would", unless Mark is set.
	Number int      // From 1, as in the inspector, or 0 for a line that is not in the pressed list.
	Depth  int      // 0 for the pressed list, 1 for the list of a link.
	Mark   Mark
}

// Mark tells a line that is not a plain step.
type Mark int

// The marks of a line.
const (
	MarkNone Mark = iota
	MarkNote      // For example a jump that the remote ignores.
	MarkLost      // The preview cannot follow the step.
	MarkStop      // The macro calls itself, or the list is too long.
)

// Press is what one press would do.
type Press struct {
	Icon, Name, Place string // "Pressed Power", "TV › Main".
	Steps             []PressStep
}

// previewFormat is the part of format for the preview.
type previewFormat interface {
	linkedJump() (text string, mark Mark) // What a jump in a linked list does.
	sharedKey(owner ID, list int) ID      // The list that a key without actions uses, or zero.
}

// The ProntoEdit 4.0 manual says that a remote ignores the jump of an alias.
func (f *classic) linkedJump() (string, Mark) { return "The remote ignores this jump", MarkNote }

// The manual also says that the global keys then apply. The home device has them.
func (f *classic) sharedKey(_ ID, list int) ID {
	if home := f.file.Header.FirstHome; home != nil {
		return f.list(idOf(home), list)
	}
	return ID{}
}

// No source says what an NG remote does with a jump in a linked list.
func (f *ng) linkedJump() (string, Mark) { return cannotFollow, MarkLost }

// sharedKey returns the key of the system device for a key of version 4.1 that
// passes a press on to it.
func (f *ng) sharedKey(owner ID, list int) ID {
	d, ok := owner.record.(*pcf.Device)
	system := f.file.SystemDevice.Target
	if !ok || !f.pro41() || list < 1 || system == nil || d == system {
		return ID{}
	}
	k := keysIn(d)[list-1]
	if k.NoPunchThrough {
		return ID{}
	}
	for i, other := range keysIn(system) {
		if other.KeyID.Value == k.KeyID.Value {
			return f.list(idOf(system), i+1)
		}
	}
	return ID{}
}

const (
	cannotFollow = "Cannot follow"
	// Links can multiply without a loop, so a small file can make a huge list.
	maxPress = 1000
)

// ButtonAt returns the button of a control by its index in Controls, or zero.
func (d *Document) ButtonAt(i int) ID {
	if i < 0 || i >= len(d.Controls) {
		return ID{}
	}
	return d.format.button(recordOf(d.Controls[i]))
}

// Hold draws one control in its pressed state, or none with -1.
func (d *Document) Hold(i int) {
	if d.held != i+1 {
		d.held = i + 1
		d.draw()
	}
}

// Press follows an action list of a button on the shown panel, a device or a
// timer, and shows the page of the last jump. It makes no edit. The index is that
// of Document.List.
func (d *Document) Press(owner ID, list int) Press {
	if d.format == nil || d.format.list(owner, list).IsZero() {
		return Press{}
	}
	shown := Part{Device: d.Device, Panel: d.Shown}
	w := walk{d: d, page: shown}
	if isDevice(owner) && list == 0 {
		if panels, _ := d.Panels(owner); len(panels) > 0 {
			w.page = Part{Device: owner, Panel: panels[0]}
		}
	}
	p := d.pressed(owner, list)
	w.follow(owner, list, 0, true)
	p.Steps = w.steps
	if w.page != shown && d.Settled() {
		d.Show(w.page.Device, w.page.Panel)
	}
	return p
}

// pressed returns the heading of a press.
func (d *Document) pressed(owner ID, list int) Press {
	name := label(d.Name(owner))
	switch {
	case isTimer(owner):
		return Press{Icon: "wait", Name: []string{"At the start", "At the end"}[list], Place: name}
	case isDevice(owner) && list == 0:
		return Press{Icon: "device", Name: "Chose " + name}
	case isDevice(owner):
		return Press{Icon: "key", Name: "Pressed the key " + d.format.hardKeys(owner)[list-1].Name, Place: name}
	}
	device := "Macro editor"
	if !d.Device.IsZero() {
		device = label(d.Name(d.Device))
	}
	return Press{Icon: "button", Name: "Pressed " + name, Place: device + " › " + label(d.Name(d.Shown))}
}

func isDevice(id ID) bool {
	switch id.record.(type) {
	case *ccf.Device, *pcf.Device, *mcf.Activity, *mcf.Device, *xcf.Activity:
		return true
	}
	return false
}

// walk follows the lists of one press.
type walk struct {
	d       *Document
	steps   []PressStep
	running []ID // The lists from the pressed one to the present one.
	page    Part // What the remote shows after the steps so far.
	stopped bool
}

func (w *walk) add(s PressStep) {
	switch {
	case w.stopped:
	case len(w.steps) == maxPress:
		w.stop(s.Depth, fmt.Sprintf("Stopped: this list has more than %d steps.", maxPress))
	default:
		w.steps = append(w.steps, s)
	}
}

func (w *walk) note(depth int, mark Mark, text string) {
	w.add(PressStep{Text: StepText{Icon: "info", Verb: text}, Depth: depth, Mark: mark})
}

func (w *walk) stop(depth int, text string) {
	w.steps = append(w.steps, PressStep{Text: StepText{Icon: "error", Verb: text}, Depth: depth, Mark: MarkStop})
	w.stopped = true
}

// follow runs a list of an owner. jumps tells that the remote follows its jumps.
func (w *walk) follow(owner ID, index, depth int, jumps bool) {
	f := w.d.format
	list := f.list(owner, index)
	scripted := depth == 0 && w.scripted(owner, index)
	if len(f.steps(list)) > 0 {
		w.run(list, depth, jumps)
	}
	if scripted {
		w.note(depth, MarkLost, cannotFollow+": the remote also runs a script here. Prontosaurus does not run scripts.")
	}
	if scripted || len(f.steps(list)) > 0 {
		return
	}
	word, lost := "button", f.hasSystemFunction(owner, index)
	_, isFirm := owner.record.(*xcf.Key)
	switch {
	case isTimer(owner):
		word = "part of the timer"
	case isDevice(owner) && index == 0:
		word = deviceWord(owner)
	case isDevice(owner), isFirm:
		word = "key"
		if shared := f.sharedKey(owner, index); len(f.steps(shared)) > 0 {
			home := "home device"
			switch f.(type) {
			case *professional:
				home = "system activity"
			case *ng:
				home = "system device"
			}
			w.note(depth, MarkNote, "This key has no actions, so the remote uses the same key of the "+home+".")
			w.run(shared, depth+1, jumps)
			return
		}
		if _, isNG := f.(*ng); isNG {
			lost = true
		}
	}
	if lost {
		w.note(depth, MarkLost, cannotFollow+": the remote can have its own function for this "+word+".")
		return
	}
	w.note(depth, MarkNote, "This "+word+" has no actions.")
}

// scripted reports whether the owner of a list also has a script.
func (w *walk) scripted(owner ID, index int) bool {
	p := Part{Device: owner}
	if isTimer(owner) {
		return false
	}
	if !isDevice(owner) {
		p = Part{Device: w.d.Device, Panel: w.d.Shown, Control: owner}
	}
	s, ok := w.d.format.script(p, index)
	return ok && strings.TrimSpace(s.text) != ""
}

func (w *walk) run(list ID, depth int, jumps bool) {
	if w.stopped {
		return
	}
	if slices.Contains(w.running, list) {
		w.stop(depth, "Stopped: the macro calls itself.")
		return
	}
	w.running = append(w.running, list)
	texts := w.d.format.stepTexts(list)
	for i, s := range w.d.format.steps(list) {
		line := PressStep{Text: texts[i], Depth: depth}
		if depth == 0 {
			line.Number = i + 1
		}
		if w.step(s, line, jumps); w.stopped {
			return
		}
	}
	w.running = w.running[:len(w.running)-1]
}

// step adds the line of one action and does what it says.
func (w *walk) step(s Step, line PressStep, jumps bool) {
	add := func(start string, mark Mark) {
		line.Mark, line.Text.Verb = mark, start+small(line.Text.Verb)
		w.add(line)
	}
	isJump := line.Text.Icon == "jump" // Also a jump that has no Kind.
	if isJump && !jumps {
		text, mark := w.d.format.linkedJump()
		add(text+": ", mark)
		return
	}

	var owner ID // Of the list that the action runs.
	index, page := 0, w.page
	ok := !line.Text.Broken && (!isJump || s.Kind >= 0)
	switch s.Kind {
	case KindIRCode:
		ok = s.HasCode()
	case KindButton:
		owner, ok = s.Button, !s.Button.IsZero()
	case KindDevice, KindHome:
		owner, ok = s.Device, !s.Device.IsZero()
		if ok && isJump { // To an activity, which runs its actions at the start.
			if panels, _ := w.d.Panels(owner); len(panels) > 0 {
				page = Part{Device: owner, Panel: panels[0]}
			}
			if len(w.d.format.steps(owner)) == 0 {
				owner = ID{}
			}
		}
	case KindKey:
		keys := w.d.format.hardKeys(s.Device)
		i := slices.IndexFunc(keys, func(k HardKey) bool { return k.ID == s.Key })
		if ok = i >= 0; ok {
			owner, index = s.Device, keys[i].List
		}
	case KindPanel:
		page = Part{Device: s.Device, Panel: s.Panel}
		ok = !s.Device.IsZero() && w.d.rowOf(page) >= 0
	case KindForward, KindBack: // No source gives their meaning.
		ok = false
	case KindDown:
		page = w.d.scrolled(page, 1)
	case KindUp:
		page = w.d.scrolled(page, -1)
	}
	if !ok {
		add(cannotFollow+": ", MarkLost)
		return
	}
	add("Would ", MarkNone)
	if w.stopped {
		return
	}
	if !owner.IsZero() {
		w.follow(owner, index, line.Depth+1, false)
	}
	if (s.Kind == KindDown || s.Kind == KindUp) && page == w.page {
		w.note(line.Depth, MarkNote, "There is no other "+w.d.Traits().PanelWord+" in this direction.")
	}
	w.page = page
}

// rowOf returns the index in Rows of a panel on its device, or -1.
func (d *Document) rowOf(p Part) int {
	return slices.IndexFunc(d.Rows, func(r Row) bool {
		return !r.Panel.IsZero() && r.Panel == p.Panel && r.Device == p.Device
	})
}

// scrolled returns the next panel of the device that is not hidden, or the same
// one at the end. The direction is 1 or -1.
func (d *Document) scrolled(p Part, by int) Part {
	at := d.rowOf(p)
	if at < 0 {
		return p
	}
	for i := at + by; i >= 0 && i < len(d.Rows); i += by {
		r := d.Rows[i]
		if r.Panel.IsZero() || r.Device != p.Device {
			break
		}
		if !r.Hidden {
			return Part{Device: r.Device, Panel: r.Panel}
		}
	}
	return p
}

// small returns a text that starts with a small letter.
func small(s string) string {
	_, n := utf8.DecodeRuneInString(s)
	return strings.ToLower(s[:n]) + s[n:]
}
