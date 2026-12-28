package document

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Subject is the selection in words, for the header of the inspector.
type Subject struct {
	Kind  NodeKind // As for the line of the tree. NodeFrame for each control that is not a button.
	Count int      // The number of selected controls, or 0.
	Name  string   // On one line. "3 controls" for several.
	Place string   // For example "Button in TV › Main".
}

// Subject returns what is selected.
func (d *Document) Subject() Subject {
	if d.format == nil {
		return Subject{}
	}
	device := "Macro editor"
	if !d.Device.IsZero() {
		device = label(d.Name(d.Device))
	}
	s := Subject{Count: len(d.SelectedControls())}
	control := d.Selected()
	if s.Count > 0 {
		s.Kind = NodeFrame
		s.Place = "On " + device + " › " + label(d.Name(d.Panel))
	}
	switch {
	case s.Count > 1:
		s.Name = count(s.Count, "control")
	case s.Count == 1:
		if !d.format.button(control).IsZero() {
			s.Kind = NodeButton
		}
		s.Name = label(d.Name(control))
		s.Place = Capital(d.format.kindWord(control)) + " in " + strings.TrimPrefix(s.Place, "On ")
	case !d.Panel.IsZero():
		s.Kind, s.Name = NodePanel, label(d.Name(d.Panel))
		if d.Device.IsZero() {
			device = "the macro editor"
		}
		s.Place = Capital(d.Traits().PanelWord) + " of " + device
	case d.Device.IsZero():
		s.Kind, s.Name, s.Place = NodeFile, d.FileName(), "Configuration"
	default:
		if key, ok := d.Key(); ok {
			s.Kind, s.Name, s.Place = NodeKey, key.Name, "Hard key of "+device
			break
		}
		s.Kind, s.Name = NodeDevice, device
		if i := slices.IndexFunc(d.Rows, func(r Row) bool { return r.Device == d.Device && r.Panel.IsZero() }); i >= 0 {
			s.Kind = d.Rows[i].Kind
		}
		s.Place = map[NodeKind]string{NodeHome: "Home", NodeDevice: "Device", NodeMacroGroup: "Macro group", NodeTimer: "Timer", NodeActivity: "Activity"}[s.Kind]
	}
	return s
}

// Group is where the inspector shows a fact.
type Group int

// The groups with facts.
const (
	InFirst   Group = iota // The first group of the selection.
	InPlace                // Position and size.
	InLook                 // Appearance.
	InSending              // Sending.
)

// Fact is a value that the window shows and cannot change.
type Fact struct {
	In    Group
	Label string // Empty for a note.
	Value string
	Why   string // One sentence. Empty for a note, and in a file that cannot change.
}

const notYet = "Prontosaurus cannot change this yet."

// Facts returns the values of the selection that cannot change here. In a file
// that cannot change, it leaves out the name, the position and the size of a
// control, because all of them are then plain text.
func (d *Document) Facts() []Fact {
	if d.format == nil || len(d.Others) > 0 {
		return nil
	}
	var facts []Fact
	add := func(in Group, name, value, why string) { facts = append(facts, Fact{in, name, value, why}) }
	part, locked := d.Part(), d.ReadOnly() != ""
	screen := func(name string) {
		size := d.Screen.Rect.Size()
		add(InFirst, name, fmt.Sprintf("%d × %d pixels", size.X, size.Y), "The remote model sets the size of every "+d.Traits().PanelWord+".")
	}
	key, isKey := d.Key()
	f, isProfessional := d.format.(*professional)
	switch {
	case part == Part{}:
		why := "Prontosaurus cannot change the model of a file yet."
		if len(d.possible()) > 1 {
			why = "Choose the remote with File › Remote Model…"
		}
		add(InFirst, "Remote", cmp.Or(d.Remote(), d.remotes(), "Unknown"), why)
		screen("Screen")
		facts = append(facts, d.format.facts(part)...)
	case isKey:
		add(InFirst, "Key", key.Name, "The remote fixes this key.")
		if d.showsProject() { // The project names some of these keys.
			add(InFirst, "Number", strconv.Itoa(key.ID), "")
		} else if !key.Nameable {
			add(InFirst, "Name", "None", "This model shows no name for this key.")
		}
		if isProfessional {
			facts = append(facts, f.keyFacts(d.Device, d.List)...)
		}
	default:
		// A Classic timer has no name, and a Professional file has none that is fixed.
		if !locked && !d.CanRename() && !isTimer(part.Device) && !isProfessional {
			name := "Name"
			if !part.Control.IsZero() {
				name = "Label"
			}
			add(InFirst, name, cmp.Or(strings.ReplaceAll(d.SelectionName(), "\n", " "), "None"), notYet)
		}
		if !part.Control.IsZero() && !locked && !d.Rights().Place {
			at, size := d.Bounds(part.Control)
			add(InPlace, "Position", fmt.Sprintf("%d, %d", at.X, at.Y), notYet)
			add(InPlace, "Size", fmt.Sprintf("%d × %d", size.X, size.Y), notYet)
		}
		if !part.Panel.IsZero() && part.Control.IsZero() && !d.showsProject() { // A favourite is no screen.
			screen("Size")
		}
		facts = append(facts, d.format.facts(part)...)
	}
	if locked {
		for i := range facts {
			facts[i].Why = ""
		}
	}
	return facts
}

// SelectFile selects the file itself. The canvas then shows no panel. It reports
// whether the selection could change.
func (d *Document) SelectFile() bool {
	if d.format == nil || !d.Settled() {
		return false
	}
	d.EndDrag()
	d.chosen = ID{}
	d.Show(ID{}, ID{})
	return true
}

// CanRename reports whether the selection has a name that can change.
func (d *Document) CanRename() bool {
	if key, ok := d.Key(); ok {
		return key.Nameable && d.ReadOnly() == ""
	}
	return d.Rights().Rename
}

// SelectionName returns the name of the selection with its line ends. It is the
// label of a hard key, and empty for the file and for several controls.
func (d *Document) SelectionName() string {
	if key, ok := d.Key(); ok {
		return key.Label
	}
	if d.format == nil || len(d.Others) > 0 {
		return ""
	}
	return d.Name(d.Part().Record())
}

// RenameSelection changes the name of the selection. For a hard key, Part names
// the device, so only this method can change the label of the key.
func (d *Document) RenameSelection(name string) error {
	if !d.CanRename() {
		return errors.New("the name of the selection cannot change")
	}
	key, ok := d.Key()
	if !ok {
		return d.Rename(d.Part().Record(), name)
	}
	if name == key.Label {
		return nil
	}
	undo, err := d.format.renameKey(d.Device, key.List, name)
	if err != nil {
		return err
	}
	d.edited(d.Selection, d.Selection, undo)
	key.Label = label(name)
	if name == "" {
		key.Label = ""
	}
	d.Message = "Renamed " + key.Text()
	return nil
}

// Axis is one number of the place of a control.
type Axis int

// The numbers of the place of a control.
const (
	AxisX Axis = iota
	AxisY
	AxisWidth
	AxisHeight
)

func (a Axis) isSize() bool { return a >= AxisWidth }

// of returns the number in a place.
func (a Axis) of(p *placing) *int { return [...]*int{&p.at.X, &p.at.Y, &p.size.X, &p.size.Y}[a] }

// Shared returns one stored number of the selected controls, and whether all of
// them have it. As for each command, a control in a selected frame does not count.
func (d *Document) Shared(a Axis) (n int, same bool) {
	for i, control := range d.records(d.Roots()) {
		at, size := d.Bounds(control)
		own := *a.of(&placing{control, at, size})
		if i > 0 && own != n {
			return n, false
		}
		n, same = own, true
	}
	return n, same
}

// SetShared gives one number to each selected control, as one step of the
// history.
func (d *Document) SetShared(a Axis, n int) error {
	d.EndDrag()
	defer d.EndDrag()
	return d.StepShared(a, n)
}

// StepShared does the same, but the calls until EndDrag are one step of the
// history. It is for a key that counts up or down.
func (d *Document) StepShared(a Axis, n int) error {
	roots, err := d.rootsFor(1, mayPlace)
	if err != nil {
		return err
	}
	verb, least, most := "Moved", math.MinInt16, d.Traits().MaxPlace
	if a.isSize() {
		if locked := d.SizeLocked(); locked != "" {
			return errors.New(strings.TrimSuffix(locked, "."))
		}
		verb, least, most = "Resized", 1, d.Traits().MaxSize
	}
	if n < least || n > most {
		return fmt.Errorf("%s must be from %d to %d", [...]string{"X", "Y", "the width", "the height"}[a], least, most)
	}
	var places []placing
	for _, control := range d.records(roots) {
		at, size := d.Bounds(control)
		p := placing{control, at, size}
		*a.of(&p) = n
		places = append(places, p)
	}
	return d.placeAll(verb, places)
}

// SizeLocked says in one sentence why the size of the selected controls cannot
// change, or returns an empty string.
func (d *Document) SizeLocked() string {
	roots := d.records(d.Roots())
	switch {
	case !slices.ContainsFunc(roots, d.SizeFixed):
		return ""
	case slices.ContainsFunc(roots, isGroup):
		return "The items of a group set its size."
	case len(roots) == 1:
		return "The image sets the size of this " + d.format.kindWord(roots[0]) + "."
	}
	return "An image sets the size of at least one of these controls."
}

// StepText is one action in words. The window shows Name in bold after Verb.
type StepText struct {
	Icon, Verb, Name string
	Broken           bool // The preview cannot follow it. Step tells a missing target.
}

func (t StepText) String() string { return strings.TrimSpace(t.Verb + " " + t.Name) }

// textOn is an action with a target on a device, and textFor one with the device
// itself. The name of a missing device is empty.
func textOn(icon, verb, device, name string) StepText {
	return StepText{Icon: icon, Verb: verb, Name: cmp.Or(device, "Missing device") + " › " + name}
}

func textFor(icon, verb, device string) StepText {
	if device == "" {
		return StepText{Icon: icon, Verb: verb + " a missing device"}
	}
	return StepText{Icon: icon, Verb: verb, Name: device}
}

func waitText(ms int64) StepText {
	text := strconv.FormatFloat(float64(ms)/1000, 'f', -1, 64) + " seconds"
	if ms == 1000 {
		text = "1 second"
	}
	return StepText{Icon: "wait", Verb: "Wait " + text}
}

func unknownText() StepText {
	return StepText{Icon: "more", Verb: "An action that Prontosaurus does not know", Broken: true}
}

// CopyStep keeps the selected action for PasteStep.
func (d *Document) CopyStep() error {
	s, err := d.selectedStep()
	if err != nil {
		return err
	}
	d.step = &s
	d.Revision++
	return nil
}

func (d *Document) selectedStep() (Step, error) {
	list := d.Actions()
	if list.IsZero() {
		return Step{}, errors.New("select an action first")
	}
	all := d.Steps(list)
	if d.Step < 0 || d.Step >= len(all) {
		return Step{}, errors.New("select an action first")
	}
	return all[d.Step], all[d.Step].cannotCopy()
}

// CanCopyStep returns why CopyStep and DuplicateStep would refuse the selected
// action, or nil.
func (d *Document) CanCopyStep() error {
	_, err := d.selectedStep()
	return err
}

// CanPasteStep reports whether PasteStep has an action, and a list for it.
func (d *Document) CanPasteStep() bool {
	list := d.Actions()
	return d.step != nil && !list.IsZero() && (len(d.Steps(list)) > 0 || !d.HasSystemFunction())
}

// PasteStep puts the copied action after the selected one, and selects it.
func (d *Document) PasteStep() error {
	if !d.CanPasteStep() {
		return errors.New("copy an action first, and select a list for it")
	}
	return d.putStep("Pasted an action", *d.step)
}

// DuplicateStep puts a copy after the selected action, and selects it. What
// CopyStep kept stays.
func (d *Document) DuplicateStep() error {
	s, err := d.selectedStep()
	if err != nil {
		return err
	}
	return d.putStep("Duplicated an action", s)
}

func (d *Document) putStep(message string, s Step) error {
	if !d.hasTarget(s) {
		return errors.New("the target of this action is no longer in the file")
	}
	if devices, _ := d.Devices(); !slices.Contains(devices, s.Device) {
		s.Device = ID{} // Going back can name a device that it does not need. The encoder would write it again.
	}
	list := d.Actions()
	at, undo := d.format.insertStep(list, min(d.Step+1, len(d.Steps(list))), s)
	if len(undo) == 0 {
		return errors.New(strings.TrimSuffix(d.StepNote(list), "."))
	}
	d.stepped(at, undo, message)
	return nil
}

// hasTarget reports whether the file still has everything that an action names.
func (d *Document) hasTarget(s Step) bool {
	needed := s.Panel
	switch s.Kind {
	case KindIRCode:
		return s.HasCode()
	case KindButton:
		needed = d.PanelOf(s.Button, s.Device)
	case KindFunction:
		functions, _ := d.Functions(s.Device)
		if !slices.Contains(functions, s.Function) {
			return false
		}
	case KindPanel, KindKey, KindDevice:
	default:
		return true
	}
	if devices, _ := d.Devices(); !slices.Contains(devices, s.Device) {
		return false
	}
	switch s.Kind {
	case KindKey:
		keys, _ := d.Keys(s.Device)
		return slices.Contains(keys, s.Key)
	case KindDevice, KindFunction:
		return true
	}
	panels, _ := d.Panels(s.Device)
	return slices.Contains(panels, needed)
}
