package document

import (
	"cmp"
	"slices"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
	"github.com/wimpysworld/Prontosaurus/internal/xcf"
)

// PartKind is a kind of thing that a person can add.
type PartKind int

// The parts of a configuration.
const (
	PartDevice     PartKind = iota // An activity in a Professional file.
	PartMacroGroup                 // Classic only.
	PartPanel                      // A page in any other file.
	PartFrame                      // A panel item in any other file.
	PartButton
)

// Part names a device, a panel, a control or a timer. Without a Control it is the
// panel, and without a Panel it is the device. A timer is in Device. A control needs its panel, because one
// record can be on several.
type Part struct{ Device, Panel, Control ID }

// Record returns the ID of the part itself.
func (p Part) Record() ID {
	switch {
	case !p.Control.IsZero():
		return p.Control
	case !p.Panel.IsZero():
		return p.Panel
	}
	return p.Device
}

// Slot is a place for a part: before the part At, or the last one inside it.
type Slot struct {
	At     Part // For a slot inside a list of devices, Device names that list.
	Inside bool
}

// Rights tells what a person can do with a part. Place means that its position
// can change, and its size too unless Document.SizeFixed. Order means that it can
// go in front of the controls beside it, or behind them.
type Rights struct{ Rename, Place, Copy, Move, Hide, Delete, Order bool }

// Part returns what is selected. For a hard key, it is the device. For several
// controls, it is their panel, so DeleteControls deletes them and not DeletePart.
func (d *Document) Part() Part { return Part{d.Device, d.Panel, d.Selected()} }

// Rights returns what a person can do with the selection. A hard key has none,
// because Part names its device. For several controls, it is what all of them
// allow, without what works on one only.
func (d *Document) Rights() Rights {
	if d.format == nil || d.ReadOnly() != "" || d.List > 0 && !isTimer(d.Device) {
		return Rights{}
	}
	if len(d.Others) == 0 {
		return d.format.rights(d.Part())
	}
	all := Rights{Place: true, Copy: true, Delete: true, Order: true}
	for _, control := range d.records(d.SelectedControls()) {
		one := d.format.rights(Part{d.Device, d.Panel, control})
		all.Place, all.Copy = all.Place && one.Place, all.Copy && one.Copy
		all.Delete, all.Order = all.Delete && one.Delete, all.Order && one.Order
	}
	return all
}

// Hidden reports whether the remote does not list the selected panel or device.
func (d *Document) Hidden() bool {
	return slices.ContainsFunc(d.Rows, func(r Row) bool {
		return r.Hidden && r.Device == d.Device && r.Panel == d.Panel
	})
}

// Adds returns what AddPart can put in the selection.
func (d *Document) Adds() (kinds []PartKind, names []string) {
	if d.format == nil || d.ReadOnly() != "" {
		return nil, nil
	}
	part := d.Part()
	if isTimer(part.Device) {
		part = Part{}
	}
	return d.format.adds(part)
}

// CannotAdd says why AddPart cannot put a kind of part in the selection.
func (d *Document) CannotAdd(kind PartKind) string {
	t, part := d.Traits(), d.Part()
	word := map[PartKind]string{PartPanel: t.PanelWord, PartFrame: cmp.Or(t.FrameWord, "frame"), PartButton: "button"}[kind]
	switch f := d.format.(type) {
	case *professional:
		a, ok := part.Device.record.(*xcf.Activity)
		if !ok || kind == PartMacroGroup {
			break
		}
		why := f.file.CannotArrange(a)
		if kind == PartPanel {
			why = f.file.CannotAddPage(a)
		}
		if why != "" {
			return "You cannot add a " + word + " here, because " + why + "."
		}
	case *ng:
		if kind == PartFrame && t.FrameWord == "" {
			return "This kind of file has no frames."
		}
	}
	_, ofClassic := d.format.(*classic)
	switch {
	case kind == PartMacroGroup && !ofClassic:
		return "This kind of file has no macro groups."
	case kind == PartPanel && t.OwnerWord != "":
		return "Select an " + t.OwnerWord + " first."
	case kind == PartPanel:
		return "Select a device first."
	case (kind == PartFrame || kind == PartButton) && part.Panel.IsZero():
		return "Select a " + t.PanelWord + " first."
	}
	return "Nothing can go in the selected item."
}

// Slots returns where the selection can move, with a name for each place.
func (d *Document) Slots() (slots []Slot, names []string) {
	part := d.Part()
	all, texts := d.format.slots(part)
	if _, ok := d.format.(*classic); ok { // A try there reads all of the file again.
		return all, texts
	}
	for i, to := range all {
		_, undo, err := d.format.movePart(part, to)
		undo.back()
		if err != nil || len(undo) > 0 { // The present place is not a choice.
			slots, names = append(slots, to), append(names, texts[i])
		}
	}
	return slots, names
}

// Neighbour returns the slot that moves the selection one place up or down in
// its list. There is none for a control of a Classic file, or when the move
// changes nothing.
func (d *Document) Neighbour(down bool) (Slot, bool) {
	if !d.Rights().Move {
		return Slot{}, false
	}
	part := d.Part()
	list := d.siblings(part)
	to := slices.Index(list, part) - 1
	if down {
		to += 2
	}
	if to < 0 || to >= len(list) {
		return Slot{}, false
	}
	slots, _ := d.format.slots(part)
	i := slices.IndexFunc(slots, func(s Slot) bool { return !s.Inside && s.At == list[to] })
	if i < 0 {
		return Slot{}, false
	}
	if down { // The slots are in order, and the end of the list is one too.
		i++
	}
	// An item of a Pronto NG page cannot pass a frame that holds it, so try.
	_, undo, err := d.format.movePart(part, slots[i])
	undo.back()
	return slots[i], err != nil || len(undo) > 0
}

// siblings returns the list with a part, in the order of the tree.
func (d *Document) siblings(part Part) []Part {
	var list []Part
	switch {
	case !part.Control.IsZero():
		at := slices.IndexFunc(d.Controls, func(c panel.Control) bool { return recordOf(c) == part.Control })
		for _, c := range d.Controls {
			if c.Depth == d.Controls[max(at, 0)].Depth { // An item cannot leave its group.
				list = append(list, Part{part.Device, part.Panel, recordOf(c)})
			}
		}
	case !part.Panel.IsZero():
		for _, r := range d.Rows {
			if r.Kind == NodePanel && r.Device == part.Device {
				list = append(list, Part{Device: r.Device, Panel: r.Panel})
			}
		}
	default:
		for _, r := range d.Rows {
			if r.Kind == NodeHeading {
				if slices.Contains(list, part) {
					break
				}
				list = nil
			} else if r.Kind != NodePanel {
				list = append(list, Part{Device: r.Device})
			}
		}
	}
	return list
}

// AddPart puts a new part in the selection, and selects it.
func (d *Document) AddPart(kind PartKind) error {
	return d.sayDone("Added", d.alter(func() (Part, changes, error) { return d.format.addPart(kind, d.Part()) }))
}

// CopyPart copies a part inside the file, and selects the copy. A zero slot is
// directly after the original.
func (d *Document) CopyPart(p Part, to Slot) error {
	return d.sayDone("Duplicated", d.alter(func() (Part, changes, error) { return d.format.copyPart(p, to) }))
}

// MovePart gives a part another place, and keeps it selected.
func (d *Document) MovePart(p Part, to Slot) error {
	return d.sayDone("Moved", d.alter(func() (Part, changes, error) { return d.format.movePart(p, to) }))
}

// DeletePart deletes a part and each action in Uses, and selects what contained
// the part.
func (d *Document) DeletePart(p Part) error {
	text := d.said("Deleted", p)
	err := d.alter(func() (Part, changes, error) {
		undo, _ := d.format.deletePart(p)
		switch {
		case !p.Control.IsZero():
			return Part{Device: p.Device, Panel: p.Panel}, undo, nil
		case !p.Panel.IsZero():
			return Part{Device: p.Device}, undo, nil
		}
		return firstPanel(d.format.rows()), undo, nil
	})
	d.Message = text
	return err
}

// Uses names each action outside a part that DeletePart removes with it.
func (d *Document) Uses(p Part) []string {
	undo, uses := d.format.deletePart(p)
	undo.back()
	return uses
}

// SetHidden hides a part on the remote, or shows it again.
func (d *Document) SetHidden(p Part, hidden bool) {
	if undo := d.format.setHidden(p, hidden); len(undo) > 0 {
		d.edited(d.Selection, d.Selection, undo)
		d.Message = d.said("Hid", p)
		if !hidden {
			d.Message = d.said("Showed", p)
		}
	}
}

// alter runs an edit of the structure, and selects the part that it returns. It
// takes back an edit that adds a fault, because the person could then not save.
func (d *Document) alter(change func() (Part, changes, error)) error {
	return d.alterControls(func() (Part, []ID, changes, error) {
		to, undo, err := change()
		return to, nil, undo, err
	})
}

// alterControls does the same, and selects controls of the part that change
// returns.
func (d *Document) alterControls(change func() (Part, []ID, changes, error)) error {
	d.EndDrag()
	from, before := d.Selection, faultsIn(d.diagnostics)
	to, controls, undo, err := change()
	if err != nil {
		undo.back()
		return err
	}
	if len(undo) == 0 {
		return nil
	}
	if f, ok := d.format.(interface{ full() error }); ok {
		if err := f.full(); err != nil {
			undo.back()
			return err
		}
	}
	if after := faultsIn(d.format.validate()); len(after) > len(before) {
		undo.back()
		d.format.validate() // The format reads its old state again.
		d.format.rows()
		added := slices.IndexFunc(after, func(f ccf.Diagnostic) bool { return !slices.Contains(before, f) })
		return &ccf.ValidationError{Faults: after[max(added, 0):][:1]}
	}
	d.Selection = d.find(to)
	d.choose(d.format.place(to.Panel), controls)
	if from.Control >= 0 && d.Control < 0 {
		d.chosen = ID{} // The controls are gone, and nobody chose their panel.
	}
	d.edited(from, d.Selection, undo)
	return nil
}

func faultsIn(diagnostics []ccf.Diagnostic) []ccf.Diagnostic {
	var faults []ccf.Diagnostic
	for _, f := range diagnostics {
		if f.Severity == ccf.Fault {
			faults = append(faults, f)
		}
	}
	return faults
}

// find returns the selection of a part. Its Control can also be a button.
func (d *Document) find(p Part) Selection {
	s := Selection{Device: p.Device, Panel: p.Panel, Shown: p.Panel, Control: -1}
	if !p.Control.IsZero() {
		s.Control = slices.IndexFunc(d.format.place(p.Panel), func(c panel.Control) bool {
			control := recordOf(c)
			return control == p.Control || d.format.button(control) == p.Control
		})
	}
	return s
}

// firstPanel returns the panel that a file shows first, or zero. The first page of
// a Professional file is that of the system activity, so it shows the home one.
func firstPanel(rows []Row) (first Part) {
	var home ID
	for _, r := range rows {
		if a, ok := r.Device.record.(*xcf.Activity); r.Kind == NodeHome || ok && a.Kind == "Home" {
			home = r.Device
		}
		if r.Panel.IsZero() {
			continue
		}
		part := Part{Device: r.Device, Panel: r.Panel}
		if r.Device == home {
			return part
		}
		if first == (Part{}) {
			first = part
		}
	}
	return first
}
