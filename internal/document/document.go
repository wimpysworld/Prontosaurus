// Package document holds the open configuration, the selection and every edit,
// for each kind of configuration file.
package document

import (
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"slices"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
)

const (
	// The largest real file has about 11,000 rows. A hostile one can share a long list
	// of panels between thousands of devices.
	maxRows = 50000
	// A real file nests about five deep. The names of all the parents are in
	// each path that Validate reports.
	maxNesting = 32
)

// ID names a record of the open file. The zero ID names none. IDs of the same
// record are equal.
type ID struct{ record any }

// IsZero reports whether the ID names no record.
func (id ID) IsZero() bool { return id == ID{} }

// idOf keeps a nil pointer from becoming an ID that is not zero.
func idOf[T any](p *T) ID {
	if p == nil {
		return ID{}
	}
	return ID{p}
}

// format is what differs between the kinds of configuration file. The methods
// name, bounds, hardKeys, steps and setStep accept an ID that is zero or from another
// file, because a widget can hold one until its next build. A setter returns what
// undoes it, or nothing when it changed nothing.
type format interface {
	// Navigation and drawing.
	rows() []Row
	place(p ID) []panel.Control
	draw(p ID, controls []panel.Control, pressed bool) *image.RGBA
	outline() *panel.Outline

	// Labels, position and size.
	name(record ID) string
	button(control ID) ID // Zero when the control is not a button.
	bounds(control ID) (at, size image.Point)
	placeOf(button, device ID) (place, bool)
	rename(record ID, name string) (changes, error)
	put(control ID, at, size image.Point) changes // It keeps both values for the undo.
	sizeFixed(control ID) bool
	imageSized(control ID) bool // An image sets the size on the screen.

	// Images. An image is an ID too, and zero means none.
	image(button ID, pressed bool) ID
	imageText(button ID, pressed bool) string
	imageReader(button ID, pressed bool) func(path string) (ID, error)
	setImage(button ID, pressed bool, image ID) changes

	// Parts. On an error, the changes hold what the method did before it failed.
	rights(p Part) Rights
	adds(p Part) (kinds []PartKind, names []string)
	slots(p Part) (slots []Slot, names []string)
	addPart(kind PartKind, in Part) (Part, changes, error)
	copyPart(p Part, to Slot) (Part, changes, error)
	movePart(p Part, to Slot) (Part, changes, error)
	setHidden(p Part, hidden bool) changes

	// Several controls of one panel. The part names only the panel, and no control
	// is inside another one. The new controls have the order of the old ones.
	remove(p Part, controls []ID) (undo changes, uses []string) // As deletePart.
	copyControls(p Part, controls []ID, by image.Point) ([]ID, changes, error)
	order(p Part, controls []ID, o Order) ([]ID, changes, error)
	// clip returns copies that no edit changes. paste puts copies of them in a
	// panel or a frame, and returns how many actions have no target in the file.
	clip(controls []ID) any
	paste(content any, to Part, at []image.Point) (controls []ID, left int, undo changes, err error)

	// deletePart also removes each action that needs the part, and names each one.
	// It does not change what validate and rows keep, because Uses takes it back.
	deletePart(p Part) (undo changes, uses []string)

	// Actions. The owner is a button or a device. The index is 0 for its own
	// list, or a key plus 1.
	list(owner ID, index int) ID
	hasSystemFunction(owner ID, index int) bool
	hardKeys(device ID) []HardKey
	keyList(device ID, object any) int // The index of the list of a key, or 0.
	// kinds returns what the action at an index can become.
	kinds(list ID, i int) (kinds []Kind, names []string)
	stepNote(list ID) string
	steps(list ID) []Step
	stepTexts(list ID) []string
	// These return the index that the action gets, which can differ from the
	// wanted one. An edit that the format does not allow changes nothing.
	insertStep(list ID, i int, s Step) (at int, undo changes)
	moveStep(list ID, from, to int) (at int, undo changes)
	setStep(list ID, i int, s Step) (at int, undo changes)
	removeStep(list ID, i int) changes
	setCommand(list ID, i int, s Step, hex string) (changes, error)

	// Extender and route.
	extender(device ID) uint8
	setExtender(device ID, value uint8) changes
	route(device ID) string // Empty when the form shows none.

	// Text for the window.
	traits() Traits
	describe(c *panel.Control, device ID) string // c is nil for a device.
	sizeNote(control ID) string

	// Validation and saving.
	readOnly() string
	validate() []ccf.Diagnostic
	encode() ([]byte, error)
}

// Traits holds the fixed facts of a format that the window shows.
type Traits struct {
	PanelWord   string // The name of a screen: "panel" or "page".
	SelectHint  string // The note when nothing is selected.
	MaxSize     int    // The largest width or height of a button.
	HasImages   bool   // The images of a button can change.
	HasExtender bool   // Each device has a radio setting.
}

// Row is a heading, a device or a panel in the tree. A row without a panel and a device is a
// heading.
type Row struct {
	Kind          NodeKind // NodeHeading, NodeHome, NodeDevice, NodeMacroGroup or NodePanel.
	Text          string
	Device, Panel ID
	Hidden        bool
}

// Selectable reports whether the row is not a heading.
func (r Row) Selectable() bool { return !r.Panel.IsZero() || !r.Device.IsZero() }

// place is the first place of a button.
type place struct {
	device, panel ID
	at            image.Point
}

// Selection is what the window shows and edits.
type Selection struct {
	Device  ID    // Zero for the panels of the macro editor.
	Panel   ID    // A panel or a page. Zero when the selection is the device or one of its hard keys.
	Shown   ID    // The panel on the canvas: Panel, or a panel of Device. Zero when the device has none.
	List    int   // The action list of the device: 0 for its own, or the List of a HardKey.
	Step    int   // An index in the action list of the selection.
	Control int   // An index in Controls, or -1. It names one placed control.
	Others  []int // More selected controls of Panel, in the order of choice. Nobody changes the content of the slice.
}

// HardKey is a physical key of a device.
type HardKey struct {
	ID      int    // The number that an action uses. It also finds the key in Outline.
	List    int    // Its value for Selection.List. Always more than 0.
	Name    string // For example "Volume up" or "Firm key 1".
	Label   string // The name that the person gave it, or empty.
	Actions int
}

// Text returns the name for a sentence, for example `Left key "Guide"`.
func (k HardKey) Text() string {
	text := k.Name
	if !strings.Contains(text, "key") {
		text += " key"
	}
	if k.Label != "" {
		text += fmt.Sprintf(" %q", k.Label)
	}
	return text
}

// Document is the open configuration and the selection. The widgets hold no
// configuration data. They read the exported fields, and change them only
// through the methods. Only the goroutine of the window uses it.
type Document struct {
	Path     string // Empty until the first save of a new file.
	Changed  bool
	Edits    uint64 // The number of the present state. Undo and redo bring an old one back.
	Revision uint64 // Grows with each change that a widget can show.

	Selection
	Pressed bool

	// Settle puts the open entries of the window in the document. It returns
	// false when one is not valid, and the selection then stays. It can be nil.
	Settle func() bool

	// The rest follows from the fields above.
	Rows     []Row
	Controls []panel.Control
	Screen   *image.RGBA

	format      format // Nil before the first open.
	diagnostics []ccf.Diagnostic

	history []edit
	done    int        // How many steps of the history are not undone.
	last    uint64     // The highest number that a state got.
	saved   uint64     // The number of the state on the disk.
	moving  drag       // What the last step moves, while the gesture lasts.
	chosen  ID         // The part of the last choice in the tree, until another choice.
	clip    *clipboard // Nil before the first copy.
}

// Open replaces the document and shows its first panel.
func (d *Document) Open(c Configuration) {
	*d = Document{format: c.format, Path: c.path, diagnostics: c.diagnostics, Rows: c.format.rows(), Revision: d.Revision}
	first := firstPanel(d.Rows)
	d.Show(first.Device, first.Panel)
}

// File returns the open file, or zero. Each load makes another one.
func (d *Document) File() ID { return ID{d.format} }

// FileName returns the name of the file, or a name to start from when it has no
// path.
func (d *Document) FileName() string {
	if d.Path != "" {
		return filepath.Base(d.Path)
	}
	if _, ok := d.format.(*ng); ok {
		return "untitled.pcf"
	}
	return "untitled.ccf"
}

// ReadOnly returns why the file cannot change, or an empty string.
func (d *Document) ReadOnly() string {
	if d.format == nil {
		return ""
	}
	return d.format.readOnly()
}

// Traits returns the facts of the format of the open file.
func (d *Document) Traits() Traits {
	if d.format == nil {
		return Traits{}
	}
	return d.format.traits()
}

// Encode returns the bytes of the file with its edits. It ends a drag, because a
// save must fall between two steps of the history.
func (d *Document) Encode() ([]byte, error) {
	d.EndDrag()
	return d.format.encode()
}

// Saved takes the path of the file on the disk and the value of Edits that it
// holds. The document stays changed when its state is another one.
func (d *Document) Saved(path string, edits uint64) {
	d.Path, d.saved, d.Changed = path, edits, d.Edits != edits
	d.Revision++
}

// Show selects a panel, or the device itself when p is zero. The canvas then
// shows the first panel of the device.
func (d *Document) Show(device, p ID) {
	d.Selection = Selection{Device: device, Panel: p, Control: -1}
	d.placeShown()
	d.draw()
}

// placeShown brings Shown and Controls up to date with the rest of the selection.
func (d *Document) placeShown() {
	if !d.Panel.IsZero() {
		d.Shown = d.Panel
	} else if panels, _ := d.Panels(d.Device); len(panels) == 0 {
		d.Shown = ID{}
	} else if !slices.Contains(panels, d.Shown) {
		d.Shown = panels[0]
	}
	d.Controls = d.format.place(d.Shown)
}

// SetPressed shows the buttons as pressed or not.
func (d *Document) SetPressed(pressed bool) {
	d.Pressed = pressed
	d.draw()
}

func (d *Document) draw() {
	d.Screen = d.format.draw(d.Shown, d.Controls, d.Pressed)
	d.Revision++
}

// Settled reports whether the selection and the document can change now. Each
// method that selects something for the person asks it first.
func (d *Document) Settled() bool { return d.Settle == nil || d.Settle() }

// SelectControl selects a control by its index in Controls, or the shown panel
// with -1. Without a shown panel, it selects the device. It reports whether the
// selection could change.
func (d *Document) SelectControl(i int) bool {
	if !d.Settled() {
		return false
	}
	d.selectControl(i)
	return true
}

func (d *Document) selectControl(i int) {
	d.EndDrag()
	d.chosen = ID{}
	if i != d.Control || len(d.Others) > 0 || d.List != 0 || d.Panel != d.Shown {
		d.Panel, d.List, d.Control, d.Others, d.Step = d.Shown, 0, i, nil, 0
	}
	d.Revision++
}

// SelectList selects a hard key by its List, or the device itself with 0. The
// canvas stays on the same panel.
func (d *Document) SelectList(i int) {
	if !d.Settled() {
		return
	}
	d.selectList(i)
}

func (d *Document) selectList(i int) {
	d.EndDrag()
	d.chosen = ID{}
	d.Panel, d.List, d.Control, d.Others, d.Step = ID{}, i, -1, nil, 0
	d.Revision++
}

// SelectStep selects an action of the list.
func (d *Document) SelectStep(i int) {
	if !d.Settled() {
		return
	}
	d.Step = i
	d.Revision++
}

// placed returns the control that is selected, or nil. With several, there is no
// single one to edit.
func (d *Document) placed() *panel.Control {
	if len(d.Others) > 0 || d.Control < 0 || d.Control >= len(d.Controls) {
		return nil
	}
	return &d.Controls[d.Control]
}

// Selected returns the control that is selected, or zero.
func (d *Document) Selected() ID {
	c := d.placed()
	if c == nil {
		return ID{}
	}
	return recordOf(*c)
}

func recordOf(c panel.Control) ID {
	if c.Item != nil {
		return idOf(c.Item)
	}
	return idOf(c.Child)
}

// Button returns the button of the selected control, or zero.
func (d *Document) Button() ID {
	control := d.Selected()
	if control.IsZero() {
		return ID{}
	}
	return d.format.button(control)
}

// ShownDevice returns the device when the selection is the device or one of its
// hard keys, or zero.
func (d *Document) ShownDevice() ID {
	if !d.Panel.IsZero() {
		return ID{}
	}
	return d.Device
}

// Movable reports whether the selected control can move.
func (d *Document) Movable() bool { return d.Rights().Place }

// Every edit replaces records and never changes their bytes, because other
// controls can use the same record. An edit that changes nothing leaves the
// document unmarked.

// Name returns the name of a control, a device or a panel.
func (d *Document) Name(record ID) string { return d.format.name(record) }

// Bounds returns the stored position and size of a control.
func (d *Document) Bounds(control ID) (at, size image.Point) { return d.format.bounds(control) }

// SizeNote returns what else the size of a control depends on or changes, or an
// empty string.
func (d *Document) SizeNote(control ID) string { return d.format.sizeNote(control) }

// Rename changes the name of a control, a device or a panel.
func (d *Document) Rename(record ID, name string) error {
	if name == d.Name(record) {
		return nil
	}
	undo, err := d.format.rename(record, name)
	if err != nil {
		return err
	}
	d.edited(d.Selection, d.Selection, undo)
	return nil
}

// SizeFixed reports whether the image of a control sets its stored size.
func (d *Document) SizeFixed(control ID) bool { return d.format.sizeFixed(control) }

// HasImage reports whether a button shows an image now.
func (d *Document) HasImage(button ID, pressed bool) bool {
	return !d.format.image(button, pressed).IsZero()
}

// ImageText describes the image that a button shows now.
func (d *Document) ImageText(button ID, pressed bool) string {
	return d.format.imageText(button, pressed)
}

// ImportImage returns a function that reads an image for a button. That
// function can run on another goroutine, so it does not use the document. The
// function that it returns puts the image in the document.
func (d *Document) ImportImage(button ID, pressed bool) func(path string) (func(), error) {
	file, device, read := d.format, d.Device, d.format.imageReader(button, pressed)
	return func(path string) (func(), error) {
		image, err := read(path)
		return func() {
			if d.format != file { // Another file can open first.
				return
			}
			// The person can move or delete the button before the image arrives.
			if at, ok := file.placeOf(button, device); ok {
				d.setImage(d.find(Part{at.device, at.panel, button}), button, pressed, image)
			}
		}, err
	}
}

// RemoveImage removes the image that a button shows now.
func (d *Document) RemoveImage(button ID, pressed bool) {
	d.setImage(d.Selection, button, pressed, ID{})
}

func (d *Document) setImage(at Selection, button ID, pressed bool, image ID) {
	if d.format.image(button, pressed) != image {
		d.edited(at, at, d.format.setImage(button, pressed, image))
	}
}

// owner returns what the action list of the selection belongs to, and the index
// of the list there.
func (d *Document) owner() (owner ID, index int) {
	if button := d.Button(); !button.IsZero() {
		return button, 0
	}
	return d.ShownDevice(), d.List
}

// Actions returns the action list of the selection, or zero when the selection
// cannot have one that changes.
func (d *Document) Actions() ID {
	owner, index := d.owner()
	if owner.IsZero() || d.ReadOnly() != "" {
		return ID{}
	}
	return d.format.list(owner, index)
}

// HasSystemFunction reports whether the selection cannot have actions.
func (d *Document) HasSystemFunction() bool { return d.format.hasSystemFunction(d.owner()) }

// Steps returns the actions of a list.
func (d *Document) Steps(list ID) []Step { return d.format.steps(list) }

// StepTexts returns the actions of a list in words.
func (d *Document) StepTexts(list ID) []string { return d.format.stepTexts(list) }

// StepNote returns a limit that the format sets on the present actions of a
// list, or an empty string.
func (d *Document) StepNote(list ID) string { return d.format.stepNote(list) }

// InsertStep puts an action before the one at an index, and selects it. In a
// Classic file, the action goes before a jump.
func (d *Document) InsertStep(list ID, i int, s Step) {
	d.stepped(d.format.insertStep(list, i, s))
}

// stepped selects the action that an edit changed.
func (d *Document) stepped(at int, undo changes) {
	if len(undo) > 0 {
		from := d.Selection
		d.Step = at
		d.edited(from, d.Selection, undo)
	}
}

// RemoveStep removes an action, and selects the one that takes its place.
func (d *Document) RemoveStep(list ID, i int) {
	from, undo := d.Selection, d.format.removeStep(list, i)
	d.Step = max(0, min(i, len(d.Steps(list))-1))
	d.edited(from, d.Selection, undo)
}

// MoveStep gives an action another index, and selects it. In a Classic file, it
// stops at a jump.
func (d *Document) MoveStep(list ID, from, to int) { d.stepped(d.format.moveStep(list, from, to)) }

// SetStep replaces an action, and selects it. In a Classic file, an action that
// becomes a jump goes to the end.
func (d *Document) SetStep(list ID, i int, s Step) { d.stepped(d.format.setStep(list, i, s)) }

// SetCommand makes an action send a command in Pronto Hex, with the name of the
// IR code in s.
func (d *Document) SetCommand(list ID, i int, s Step, hex string) error {
	undo, err := d.format.setCommand(list, i, s, hex)
	if len(undo) > 0 {
		d.edited(d.Selection, d.Selection, undo)
	}
	return err
}

// Kinds returns what the action at an index can become.
func (d *Document) Kinds(list ID, i int) (kinds []Kind, names []string) {
	return d.format.kinds(list, i)
}

// Devices returns every device that an action can name, with a label for each.
func (d *Document) Devices() (devices []ID, names []string) {
	section := ""
	for _, r := range d.Rows {
		switch {
		case !r.Panel.IsZero():
		case r.Device.IsZero():
			section = r.Text
		default:
			name := r.Text
			if section != "Devices" {
				name += " (" + section + ")"
			}
			devices, names = append(devices, r.Device), append(names, name)
		}
	}
	return devices, names
}

// Panels returns the panels of a device. The number tells panels with the same
// name apart.
func (d *Document) Panels(device ID) (panels []ID, names []string) {
	for _, r := range d.Rows {
		if !r.Panel.IsZero() && r.Device == device {
			panels = append(panels, r.Panel)
			names = append(names, fmt.Sprintf("%d. %s", len(panels), r.Text))
		}
	}
	return panels, names
}

// Buttons returns the buttons of a panel. The position tells buttons with the
// same name apart, and many have only an image.
func (d *Document) Buttons(p ID) (buttons []ID, names []string) {
	for _, c := range d.format.place(p) {
		if b := d.format.button(recordOf(c)); !b.IsZero() && !slices.Contains(buttons, b) {
			buttons = append(buttons, b)
			names = append(names, fmt.Sprintf("%s at %d, %d", label(d.Name(b)), c.Bounds.Min.X, c.Bounds.Min.Y))
		}
	}
	return buttons, names
}

// PanelOf returns the first panel with a button, or zero. A button of a Pronto
// NG file can be on several devices, so this looks at the one that an action
// names.
func (d *Document) PanelOf(button, device ID) ID {
	p, _ := d.format.placeOf(button, device)
	return p.panel
}

// Keys returns the numbers that an action uses for the keys of a device, and
// their names.
func (d *Document) Keys(device ID) (ids []int, names []string) {
	for _, k := range d.format.hardKeys(device) {
		ids, names = append(ids, k.ID), append(names, k.Text())
	}
	return ids, names
}

// HardKeys returns the keys of the device of the selection. The macro editor has
// none.
func (d *Document) HardKeys() []HardKey {
	if d.format == nil {
		return nil
	}
	return d.format.hardKeys(d.Device)
}

// Key returns the selected hard key.
func (d *Document) Key() (HardKey, bool) {
	if d.List > 0 {
		for _, k := range d.HardKeys() {
			if k.List == d.List {
				return k, true
			}
		}
	}
	return HardKey{}, false
}

// Outline returns the drawing of the remote, or nil when no file is open.
func (d *Document) Outline() *panel.Outline {
	if d.format == nil {
		return nil
	}
	return d.format.outline()
}

// Lists returns the names of the action lists of a device, in the order of
// Document.List.
func (d *Document) Lists(device ID) []string {
	_, keys := d.Keys(device)
	names := append([]string{"The device itself"}, keys...)
	for i := range names {
		if n := len(d.Steps(d.format.list(device, i))); n > 0 {
			names[i] += ", " + count(n, "action")
		}
	}
	return names
}

// Extender returns the stored radio setting of a device.
func (d *Document) Extender(device ID) uint8 { return d.format.extender(device) }

// SetExtender changes the radio setting of one device.
func (d *Document) SetExtender(device ID, value uint8) {
	if d.Extender(device) != value {
		d.edited(d.Selection, d.Selection, d.format.setExtender(device, value))
	}
}

// Route describes the stored radio settings of a device. It is empty when there
// is nothing to show.
func (d *Document) Route(device ID) string { return d.format.route(device) }

// Describe returns the properties of the selected control, or of the selected
// device in a Pronto NG file. The form shows the name, the position, the stored
// size and the actions of a control that can change.
func (d *Document) Describe() string {
	if n := len(d.SelectedControls()); n > 1 {
		return count(n, "control") + " are selected."
	}
	return d.format.describe(d.placed(), d.Device)
}

// HasProblems reports whether Validate found something.
func (d *Document) HasProblems() bool { return len(d.diagnostics) > 0 }

// CountProblems returns how much Validate found.
func (d *Document) CountProblems() (faults, warnings int) {
	faults = len(faultsIn(d.diagnostics))
	return faults, len(d.diagnostics) - faults
}

// Problems returns a heading and a list of what Validate found.
func (d *Document) Problems() (heading, list string) {
	if len(d.diagnostics) == 0 {
		return "No problems found", ""
	}
	const shown = 100
	var b strings.Builder
	for i, p := range d.diagnostics {
		kind := "Warning"
		if p.Severity == ccf.Fault {
			kind = "Fault"
		}
		if i < shown {
			fmt.Fprintf(&b, "%s: %s\n\n", kind, p)
		}
	}
	if more := len(d.diagnostics) - shown; more > 0 {
		fmt.Fprintf(&b, "And %d more.", more)
	}
	faults, warnings := d.CountProblems()
	return count(faults, "fault") + ", " + count(warnings, "warning"), b.String()
}

// ProblemsOf returns what Validate found in one control, panel or device, and
// whether a fault is there.
func (d *Document) ProblemsOf(object ID) (list string, fault bool) {
	if c, ok := object.record.(*ccf.Child); ok {
		if object = idOf(c.Button); c.Frame != nil {
			object = idOf(c.Frame)
		}
	}
	var lines []string
	for _, p := range d.diagnostics {
		if p.Object == object.record {
			lines = append(lines, p.Message)
			fault = fault || p.Severity == ccf.Fault
		}
	}
	return strings.Join(lines, "\n"), fault
}

// ShowFault selects the control with the first fault that Encode found, and
// returns the message.
func (d *Document) ShowFault(err error) string {
	var invalid *ccf.ValidationError
	if !errors.As(err, &invalid) {
		return Capital(err.Error())
	}
	fault := invalid.Faults[0]
	if fault.Object == nil {
		return Capital(fault.Message)
	}
	d.reveal(fault.Object)
	return "Correct this first: " + fault.String()
}

// reveal selects the device, key, panel or control that a diagnostic names.
func (d *Document) reveal(object any) {
	for _, r := range d.Rows {
		if r.Panel.IsZero() {
			if object == r.Device.record {
				d.Show(r.Device, ID{})
				return
			}
			if list := d.format.keyList(r.Device, object); list > 0 {
				d.Show(r.Device, ID{})
				d.List = list
				return
			}
			continue
		}
		if object == r.Panel.record {
			d.Show(r.Device, r.Panel)
			return
		}
		for j, c := range d.format.place(r.Panel) {
			if c.Child != nil && object == c.Child.Frame || object == d.format.button(recordOf(c)).record || object == c.Item {
				d.Show(r.Device, r.Panel)
				d.selectControl(j)
				return
			}
		}
	}
}
