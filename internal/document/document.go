// Package document holds the open configuration, the selection and every edit,
// for each kind of configuration file.
package document

import (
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
	draw(p ID, controls []panel.Control, pressed func(i int) bool) *image.RGBA
	outline() *panel.Outline

	// Labels, position and size.
	name(record ID) string
	title(record ID) string // The name with words in place of the symbols of the remote.
	button(control ID) ID   // Zero when the control is not a button.
	bounds(control ID) (at, size image.Point)
	placeOf(button, device ID) (place, bool)
	rename(record ID, name string) (changes, error)
	put(control ID, at, size image.Point) changes // It keeps both values for the undo.
	sizeFixed(control ID) bool
	imageSized(control ID) bool // An image sets the size on the screen.

	// Images. An image is an ID too, and zero means none.
	image(control ID, pressed bool) ID
	imageText(control ID, pressed bool) string
	picture(control ID, pressed bool) (image.Image, error)
	imageReader(control ID, pressed bool) func(path string) (ID, error)
	setImage(control ID, pressed bool, image ID) (changes, error)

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
	renameKey(device ID, list int, name string) (changes, error)
	keyList(device ID, object any) int // The index of the list of a key, or 0.
	// kinds returns what the action at an index can become.
	kinds(list ID, i int) (kinds []Kind, names []string)
	stepNote(list ID) string
	steps(list ID) []Step
	stepTexts(list ID) []StepText
	// These return the index that the action gets, which can differ from the
	// wanted one. An edit that the format does not allow changes nothing.
	insertStep(list ID, i int, s Step) (at int, undo changes)
	moveStep(list ID, from, to int) (at int, undo changes)
	setStep(list ID, i int, s Step) (at int, undo changes)
	removeStep(list ID, i int) changes
	setCommand(list ID, i int, s Step, hex string) (changes, error)

	radioFormat
	timerFormat
	previewFormat
	codeFormat
	scriptFormat

	// Text for the window.
	traits() Traits
	facts(p Part) []Fact // What only this format knows about a part, or about the file for a zero part.
	kindWord(control ID) string
	sizeNote(control ID) string

	// Validation and saving.
	readOnly() string
	validate() []ccf.Diagnostic
	encode() ([]byte, error)

	looks
	galleryFormat
	mergeFormat
}

// Traits holds the fixed facts of a format that the window shows.
type Traits struct {
	PanelWord string // The name of a screen: "panel", "page" or "favourite".
	MaxSize   int    // The largest width or height of a button.
	MaxPlace  int    // The highest position of a control.
	OneLine   bool   // A label has one line.
	// A button cannot have a pressed image without a normal one.
	PressedNeedsNormal bool
	Scripts            bool // The parts can have scripts.
	// OwnerWord and FrameWord name what the window calls a device with panels and a
	// frame, or are empty for these two words.
	OwnerWord, FrameWord string
}

// Row is a heading, a device, a panel or a timer in the tree. A timer is in Device.
// A row without a panel and a device is a
// heading.
type Row struct {
	Kind          NodeKind // NodeHeading, NodeHome, NodeDevice, NodeMacroGroup, NodePanel, NodeTimer or NodeActivity.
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
	Device  ID    // Zero for the panels of the macro editor. It can also be a timer.
	Panel   ID    // A panel or a page. Zero when the selection is the device or one of its hard keys.
	Shown   ID    // The panel on the canvas: Panel, or a panel of Device. Zero when the device has none.
	List    int   // The action list of the device: 0 for its own, or the List of a HardKey. For a timer, 1 is at the end.
	Step    int   // An index in the action list of the selection.
	Control int   // An index in Controls, or -1. It names one placed control.
	Others  []int // More selected controls of Panel, in the order of choice. Nobody changes the content of the slice.
}

// HardKey is a physical key of a device.
type HardKey struct {
	ID      int    // The number that an action uses. It also finds the key in Outline.
	List    int    // Its value for Selection.List. Always more than 0.
	Name    string // For example "Volume up" or "Firm key 1".
	Label   string // The name that the person gave it, with words for symbols, or empty.
	stored  string // The same name as the file has it.
	Actions int
	// Nameable tells that the remote shows a name for this key.
	Nameable bool
}

// Text returns the name for a sentence, for example "Left key “Guide”".
func (k HardKey) Text() string {
	text := k.Name
	if !strings.Contains(text, "key") {
		text += " key"
	}
	if k.Label != "" {
		text += " “" + label(k.Label) + "”"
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
	Message  string // What the last edit did, for example "Moved Play".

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
	remote      string // The model that the person chose, or empty.
	name        string // The proposed name of a converted backup, or empty.

	history []edit
	done    int        // How many steps of the history are not undone.
	last    uint64     // The highest number that a state got.
	saved   uint64     // The number of the state on the disk.
	disk    []byte     // The content of the file at Path, when Prontosaurus last read or wrote it.
	held    int        // The index of the control that Hold draws as pressed, plus 1.
	moving  drag       // What the last step moves, while the gesture lasts.
	chosen  ID         // The part of the last choice in the tree, until another choice.
	clip    *clipboard // Nil before the first copy.
	step    *Step      // The copied action, or nil.

	shownScript    kept[Script]
	noCodes        kept[string]
	shownLibraries kept[[]Library]
	shownJumps     kept[[]ActionPlace]
	shownCodes     kept[codeChoices]
}

// Open replaces the document and shows its first panel.
func (d *Document) Open(c Configuration) {
	*d = Document{format: c.format, Path: c.path, name: c.name, disk: c.disk, remote: c.remote, Rows: c.format.rows(), Revision: d.Revision}
	d.diagnostics = d.withSize(c.diagnostics)
	first := firstPanel(d.Rows)
	d.Show(first.Device, first.Panel)
}

// Close goes back to the state without a file.
func (d *Document) Close() { *d = Document{Revision: d.Revision} }

// File returns the open file, or zero. Each load makes another one.
func (d *Document) File() ID { return ID{d.format} }

// FileName returns the name of the file, or a name to start from when it has no
// path.
func (d *Document) FileName() string {
	if d.Path != "" {
		return filepath.Base(d.Path)
	}
	if d.name != "" {
		return d.name
	}
	switch f := d.format.(type) {
	case *professional:
		return "untitled.xcf"
	case *ng:
		switch {
		case f.ipronto():
			return "untitled.icf"
		case f.neo():
			return "untitled.ncf"
		case f.pro41():
			return "untitled.xcf"
		}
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

// Disk returns the content of the file at Path, when Prontosaurus last read or
// wrote it. It is nil for a new file.
func (d *Document) Disk() []byte { return d.disk }

// Saved takes the path and the content of the file on the disk, and the value
// of Edits that it holds. The document stays changed when its state is another
// one.
func (d *Document) Saved(path string, edits uint64, data []byte) {
	d.Path, d.disk = path, data
	d.saved, d.Changed = edits, d.Edits != edits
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
	d.held = 0
	if !d.Panel.IsZero() {
		d.Shown = d.Panel
	} else if panels, _ := d.Panels(d.Device); len(panels) == 0 || d.Device.IsZero() { // Without a device, they are of the macro editor.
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
	d.Screen = d.format.draw(d.Shown, d.Controls, d.shownPressed)
	d.Revision++
}

// shownPressed reports whether the control with an index shows as pressed.
func (d *Document) shownPressed(i int) bool { return d.Pressed || i == d.held-1 }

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
	if !isTimer(d.Device) { // Each list of a timer stands for the same line of the tree.
		d.chosen = ID{}
	}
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
	switch {
	case c.Item != nil:
		return idOf(c.Item)
	case c.Part != nil:
		return idOf(c.Part)
	case c.Firm != nil:
		return idOf(c.Firm)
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

// Name returns the name of a control, a device or a panel, with words in place of
// the symbols of the remote.
func (d *Document) Name(record ID) string { return d.format.title(record) }

// Bounds returns the stored position and size of a control.
func (d *Document) Bounds(control ID) (at, size image.Point) { return d.format.bounds(control) }

// SizeNote returns what else the size of a control depends on or changes, or an
// empty string.
func (d *Document) SizeNote(control ID) string {
	note := d.format.sizeNote(control)
	if c := d.placed(); c != nil && recordOf(*c) == control {
		if at, _ := d.Bounds(control); at != c.Bounds.Min {
			note += fmt.Sprintf("\nOn the screen it is at %d, %d.", c.Bounds.Min.X, c.Bounds.Min.Y)
		}
	}
	return strings.TrimPrefix(note, "\n")
}

// Rename changes the name of a control, a device or a panel.
func (d *Document) Rename(record ID, name string) error {
	if name == d.format.name(record) {
		return nil
	}
	undo, err := d.format.rename(record, name)
	if err != nil {
		return err
	}
	d.edited(d.Selection, d.Selection, undo)
	d.Message = d.saidSelected("Renamed")
	return nil
}

// SizeFixed reports whether the image of a control sets its stored size.
func (d *Document) SizeFixed(control ID) bool { return d.format.sizeFixed(control) }

// The methods for images take a button, or a frame or a panel with an image. The
// image of a frame or a panel is the same for both values of pressed.

// HasImage reports whether a control shows an image now.
func (d *Document) HasImage(control ID, pressed bool) bool {
	return !d.format.image(control, pressed).IsZero()
}

// ImageText describes the image that a control shows now. It is empty for a
// control whose image cannot change.
func (d *Document) ImageText(control ID, pressed bool) string {
	return d.format.imageText(control, pressed)
}

// ImportImage returns a function that reads a PNG or BMP image for a control.
// That function can run on another goroutine, so it does not use the document.
// The function that it returns puts the image in the document. When the file has
// no place for the image, that one changes nothing and says why in Message.
func (d *Document) ImportImage(control ID, pressed bool) func(path string) (func(), error) {
	file, was, read := d.format, Part{d.Device, d.Shown, lasting(control)}, d.format.imageReader(control, pressed)
	return func(path string) (func(), error) {
		image, err := read(path)
		return func() {
			if d.format != file || err != nil { // Another file can open first.
				return
			}
			// The person can move or delete the control before the image arrives.
			if at, ok := d.whereIs(was); ok {
				d.setImage(d.find(at), was.Control, pressed, image)
			}
		}, err
	}
}

// whereIs returns the first place of a control. It looks first in the panel that
// had the control.
func (d *Document) whereIs(p Part) (Part, bool) {
	for _, same := range []bool{true, false} {
		for _, r := range d.Rows {
			if r.Panel.IsZero() || same && (r.Device != p.Device || r.Panel != p.Panel) {
				continue
			}
			for _, c := range d.format.place(r.Panel) {
				if control := recordOf(c); lasting(control) == p.Control {
					return Part{r.Device, r.Panel, control}, true
				}
			}
		}
	}
	return Part{}, false
}

// ExportImage returns a function that writes the image that a control shows now
// to a PNG file. That function can run on another goroutine.
func (d *Document) ExportImage(control ID, pressed bool) (func(path string) error, error) {
	img, err := d.format.picture(control, pressed)
	if err != nil {
		return nil, err
	}
	return func(path string) error { return writeImage(path, img) }, nil
}

// RemoveImage removes the image that a control shows now. In a Pronto NG file,
// the pressed image of a button goes with the normal one.
func (d *Document) RemoveImage(control ID, pressed bool) {
	d.setImage(d.Selection, control, pressed, ID{})
	d.Message = d.said("Removed the image of", Part{Control: control})
}

func (d *Document) setImage(at Selection, control ID, pressed bool, image ID) {
	if d.format.image(control, pressed) == image {
		return
	}
	undo, err := d.format.setImage(control, pressed, image)
	if err != nil {
		d.Message = Explain(err, false).Text
		d.Revision++
		return
	}
	d.edited(at, at, undo)
	d.Message = d.said("Changed the image of", Part{Control: control})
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
	if d.ReadOnly() != "" {
		return ID{}
	}
	return d.ShownActions()
}

// ShownActions returns the action list of the selection, also in a file that
// cannot change.
func (d *Document) ShownActions() ID {
	owner, index := d.owner()
	if owner.IsZero() {
		return ID{}
	}
	return d.format.list(owner, index)
}

// HasSystemFunction reports whether the selection cannot have actions.
func (d *Document) HasSystemFunction() bool { return d.format.hasSystemFunction(d.owner()) }

// Steps returns the actions of a list.
func (d *Document) Steps(list ID) []Step { return d.format.steps(list) }

// StepTexts returns the actions of a list in words.
func (d *Document) StepTexts(list ID) []StepText { return d.format.stepTexts(list) }

// StepNote returns a limit that the format sets on the present actions of a
// list, or an empty string.
func (d *Document) StepNote(list ID) string { return d.format.stepNote(list) }

// InsertStep puts an action before the one at an index, and selects it. In a
// Classic file, the action goes before a jump.
func (d *Document) InsertStep(list ID, i int, s Step) {
	at, undo := d.format.insertStep(list, i, s)
	d.stepped(at, undo, "Added an action")
}

// InsertCommand is InsertStep for an IR code with a command in Pronto Hex. A
// command that is wrong changes nothing.
func (d *Document) InsertCommand(list ID, i int, s Step, hex string) error {
	at, undo := d.format.insertStep(list, i, NewStep(KindWait))
	if len(undo) == 0 {
		return nil
	}
	command, err := d.format.setCommand(list, at, s, hex)
	undo = append(undo, command...)
	if err != nil {
		undo.back()
		return err
	}
	d.stepped(at, undo, "Added an action")
	return nil
}

// stepped selects the action that an edit changed, and says what it did.
func (d *Document) stepped(at int, undo changes, message string) {
	if len(undo) > 0 {
		from := d.Selection
		d.Step = at
		d.edited(from, d.Selection, undo)
		d.Message = message
	}
}

// RemoveStep removes an action, and selects the one that takes its place.
func (d *Document) RemoveStep(list ID, i int) {
	from, undo := d.Selection, d.format.removeStep(list, i)
	if len(undo) == 0 {
		return
	}
	d.Step = max(0, min(i, len(d.Steps(list))-1))
	d.edited(from, d.Selection, undo)
	d.Message = "Removed an action"
}

// MoveStep gives an action another index, and selects it. In a Classic file, it
// stops at a jump.
func (d *Document) MoveStep(list ID, from, to int) {
	at, undo := d.format.moveStep(list, from, to)
	d.stepped(at, undo, "Moved an action")
}

// SetStep replaces an action, and selects it. In a Classic file, an action that
// becomes a jump goes to the end.
func (d *Document) SetStep(list ID, i int, s Step) {
	if s != d.Steps(list)[i] { // The same action again could drop data that Step does not have.
		at, undo := d.format.setStep(list, i, s)
		d.stepped(at, undo, "Changed an action")
	}
}

// SetCommand makes an action send a command in Pronto Hex, with the name of the
// IR code in s.
func (d *Document) SetCommand(list ID, i int, s Step, hex string) error {
	undo, err := d.format.setCommand(list, i, s, hex)
	if len(undo) > 0 {
		d.edited(d.Selection, d.Selection, undo)
		d.Message = "Changed an action"
	}
	return err
}

// Kinds returns what the action at an index can become.
func (d *Document) Kinds(list ID, i int) (kinds []Kind, names []string) {
	return d.format.kinds(list, i)
}

// Devices returns every device that an action can name, with a label for each. It
// also returns the activities of a Professional file. See DevicesFor.
func (d *Document) Devices() (devices []ID, names []string) {
	section := ""
	for _, r := range d.Rows {
		switch {
		case !r.Panel.IsZero() || r.Kind == NodeTimer:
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
