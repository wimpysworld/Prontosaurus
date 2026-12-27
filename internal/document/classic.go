package document

import (
	"fmt"
	"image"
	"image/draw"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
)

// classic is a CCF file, for a remote with or without colour.
type classic struct {
	file *ccf.File
	uses uses
}

func (f *classic) traits() Traits {
	return Traits{
		PanelWord:   "panel",
		MaxSize:     math.MaxUint16,
		HasImages:   true,
		HasExtender: f.file.HasColor(),
	}
}

func (f *classic) readOnly() string { return "" }

func (f *classic) validate() []ccf.Diagnostic {
	f.uses, _ = survey(f.file) // It fails only for a file that Load refuses.
	return f.file.Validate()
}

func (f *classic) encode() ([]byte, error) { return f.file.Encode() }

func (f *classic) rows() []Row {
	var out []Row
	panels := func(device ID, p *ccf.Panel) {
		for ; p != nil && len(out) < maxRows; p = p.Next {
			out = append(out, Row{Kind: NodePanel, Text: label(textOf(p.Name)), Device: device, Panel: idOf(p), Hidden: p.Hidden})
		}
	}
	section := func(title string, kind NodeKind, d *ccf.Device) {
		if d != nil {
			out = append(out, Row{Kind: NodeHeading, Text: title})
		}
		for ; d != nil && len(out) < maxRows; d = d.Next {
			out = append(out, Row{Kind: kind, Text: label(textOf(d.Name)), Device: idOf(d)})
			panels(idOf(d), d.FirstPanel)
		}
	}
	section("Homes", NodeHome, f.file.Header.FirstHome)
	section("Devices", NodeDevice, f.file.Header.FirstDevice)
	section("Macro groups", NodeMacroGroup, f.file.Header.FirstMacro)
	if f.file.Header.MacroPanel != nil {
		out = append(out, Row{Kind: NodeHeading, Text: "Macro editor"})
		panels(ID{}, f.file.Header.MacroPanel)
	}
	out = timerRows(out, f.timers(), f.name)
	if len(out) >= maxRows {
		out = append(out, Row{Kind: NodeHeading, Text: tooLong})
	}
	return out
}

// uses holds what the records do not tell about their place in the file.
type uses struct {
	icons   map[*ccf.Icon]int // The number of frames and buttons with the icon.
	buttons map[ID]place
	// home holds the device of each device, panel, frame, button and timer in the
	// file. It is nil in the macro editor and for a timer.
	home  map[any]*ccf.Device
	lists []ownedList
	// shared tells that two lists end in the same devices or panels. An edit of
	// one list would then change the other.
	shared bool
}

// ownedList is an action list with its first owner, or a timer.
type ownedList struct {
	list   *ccf.ActionList  // Nil for a timer.
	field  **ccf.ActionList // Where the owner has the list.
	timer  *ccf.Timer
	device *ccf.Device // Nil in the macro editor.
	key    string      // Empty when the list is not of a key.
	panel  *ccf.Panel  // Only for the list of a button.
	button *ccf.Button
}

// survey visits each record once.
func survey(f *ccf.File) (uses, error) {
	found := uses{icons: map[*ccf.Icon]int{}, buttons: map[ID]place{}, home: map[any]*ccf.Device{}}
	seen := map[any]bool{}
	list := func(field **ccf.ActionList, owner ownedList) {
		if l := *field; l != nil && !seen[l] {
			seen[l] = true
			owner.list, owner.field = l, field
			found.lists = append(found.lists, owner)
		}
	}
	var device *ccf.Device
	var shown *ccf.Panel
	var walk func(children []ccf.Child, in place, depth int) error
	walk = func(children []ccf.Child, in place, depth int) error {
		if depth > maxNesting {
			return fmt.Errorf("its frames nest more than %d deep", maxNesting)
		}
		for i := range children {
			at := in
			at.at = in.at.Add(image.Pt(int(children[i].X), int(children[i].Y)))
			switch frame, button := children[i].Frame, children[i].Button; {
			case frame != nil && !seen[frame]:
				seen[frame], found.home[frame] = true, device
				if frame.Icon != nil {
					found.icons[frame.Icon]++
				}
				if err := walk(frame.Children, at, depth+1); err != nil {
					return err
				}
			case button != nil && !seen[button]:
				seen[button], found.home[button] = true, device
				found.buttons[idOf(button)] = at
				list(&button.Actions, ownedList{device: device, panel: shown, button: button})
				for icon := range iconsOf(button) {
					found.icons[icon]++
				}
			}
		}
		return nil
	}
	panels := func(p *ccf.Panel) error {
		for ; p != nil; p = p.Next {
			if seen[p] {
				found.shared = true
				break
			}
			seen[p], found.home[p], shown = true, device, p
			if err := walk(p.Children, place{device: idOf(device), panel: idOf(p)}, 0); err != nil {
				return err
			}
		}
		return nil
	}
	for _, first := range []*ccf.Device{f.Header.FirstHome, f.Header.FirstDevice, f.Header.FirstMacro} {
		for d := first; d != nil; d = d.Next {
			if seen[d] {
				found.shared = true
				break
			}
			seen[d], found.home[d], device = true, d, d
			list(&d.Actions, ownedList{device: d})
			for i, key := range f.KeyNames() {
				list(&d.Keys[i], ownedList{device: d, key: key})
			}
			if err := panels(d.FirstPanel); err != nil {
				return uses{}, err
			}
		}
	}
	device = nil
	err := panels(f.Header.MacroPanel)
	for t := f.Header.FirstTimer; t != nil; t = t.Next {
		found.home[t] = nil
		found.lists = append(found.lists, ownedList{timer: t})
	}
	return found, err
}

func iconsOf(b *ccf.Button) map[*ccf.Icon]bool {
	icons := map[*ccf.Icon]bool{}
	for _, s := range b.States {
		if s.Icon != nil {
			icons[s.Icon] = true
		}
	}
	return icons
}

func (f *classic) place(p ID) []panel.Control {
	if p, ok := p.record.(*ccf.Panel); ok {
		return panel.Place(p)
	}
	return nil
}

func (f *classic) draw(_ ID, controls []panel.Control, pressed bool) *image.RGBA {
	screen := panel.Draw(controls, pressed, f.file.HasColor())
	out := image.NewRGBA(screen.Rect)
	draw.Draw(out, screen.Rect, screen, screen.Rect.Min, draw.Src)
	return out
}

func (f *classic) outline() *panel.Outline {
	if f.file.HasColor() {
		return panel.ColorRemote
	}
	return panel.GreyRemote
}

// nameOf returns the field with the name of a record, or nil.
func nameOf(record ID) **ccf.String {
	switch r := record.record.(type) {
	case *ccf.Child:
		if r.Frame != nil {
			return &r.Frame.Name
		}
		return &r.Button.Name
	case *ccf.Frame:
		return &r.Name
	case *ccf.Button:
		return &r.Name
	case *ccf.Device:
		return &r.Name
	case *ccf.Panel:
		return &r.Name
	}
	return nil
}

func (f *classic) name(record ID) string {
	if name := nameOf(record); name != nil {
		return textOf(*name)
	}
	if t, ok := record.record.(*ccf.Timer); ok { // It has no name, so its times tell it apart.
		return Capital(hours(t))
	}
	return ""
}

func (f *classic) button(control ID) ID {
	if c, ok := control.record.(*ccf.Child); ok {
		return idOf(c.Button)
	}
	return ID{}
}

func (f *classic) bounds(control ID) (at, size image.Point) {
	if c, ok := control.record.(*ccf.Child); ok {
		width, height := sizeOf(c)
		return image.Pt(int(c.X), int(c.Y)), image.Pt(int(*width), int(*height))
	}
	return at, size
}

// sizeOf returns the fields with the stored size of a control.
func sizeOf(c *ccf.Child) (width, height *uint16) {
	if c.Frame != nil {
		return &c.Frame.Width, &c.Frame.Height
	}
	return &c.Button.Width, &c.Button.Height
}

func (f *classic) placeOf(button, _ ID) (place, bool) {
	p, ok := f.uses.buttons[button]
	return p, ok
}

func (f *classic) rename(record ID, name string) (changes, error) {
	return setName(nameOf(record), name)
}

func setName(old **ccf.String, name string) (changes, error) {
	s, err := newString(name)
	if err != nil {
		return nil, err
	}
	undo := changes{keep(old)}
	*old = s
	return undo, nil
}

func (f *classic) put(control ID, at, size image.Point) changes {
	c := control.record.(*ccf.Child)
	width, height := sizeOf(c)
	undo := changes{keep(c), keep(width), keep(height)}
	c.X, c.Y = int16(at.X), int16(at.Y)              //nolint:gosec // placeAll limits it.
	*width, *height = uint16(size.X), uint16(size.Y) //nolint:gosec // placeAll limits it.
	return undo
}

func (f *classic) sizeFixed(ID) bool { return false }

func (f *classic) imageSized(control ID) bool { return sizingIcon(control.record.(*ccf.Child)) != nil }

// sizingIcon returns the image that sets the size on the screen, or nil.
func sizingIcon(c *ccf.Child) *ccf.Icon {
	if c.Frame != nil {
		return c.Frame.Icon
	}
	return shownState(idOf(c.Button), false).Icon
}

func (f *classic) sizeNote(control ID) string {
	c := control.record.(*ccf.Child)
	icon := sizingIcon(c)
	if c.Frame != nil {
		var notes []string
		if icon != nil {
			notes = append(notes, fmt.Sprintf("The image sets the size on the screen, %d × %d. The width and height above have no visible effect.", icon.Width, icon.Height))
		}
		switch n := len(c.Frame.Children); {
		case n == 1:
			notes = append(notes, "Its 1 control moves with the frame.")
		case n > 1:
			notes = append(notes, fmt.Sprintf("Its %d controls move with the frame.", n))
		}
		return strings.Join(notes, "\n")
	}
	if icon == nil {
		return ""
	}
	return fmt.Sprintf("The normal image sets the size on the screen, %d × %d. The width and height above have no visible effect until you remove it.", icon.Width, icon.Height)
}

// shownState returns the state that a button shows now.
func shownState(button ID, pressed bool) *ccf.ButtonState {
	b := button.record.(*ccf.Button)
	return &b.States[panel.State(b, pressed)]
}

// lasting returns the ID of the frame or the button itself. A Child is only a
// place in a list, and an edit can put another control there.
func lasting(control ID) ID {
	if c, ok := control.record.(*ccf.Child); ok {
		if c.Frame != nil {
			return idOf(c.Frame)
		}
		return idOf(c.Button)
	}
	return control
}

// iconOf returns the field with the image that a button shows now, or with that
// of a frame, and the background behind it.
func iconOf(control ID, pressed bool) (icon **ccf.Icon, background uint8) {
	control = lasting(control)
	if frame, ok := control.record.(*ccf.Frame); ok {
		return &frame.Icon, frame.Colors.Background()
	}
	state := shownState(control, pressed)
	return &state.Icon, state.Colors.Background()
}

func (f *classic) image(control ID, pressed bool) ID {
	icon, _ := iconOf(control, pressed)
	return idOf(*icon)
}

func (f *classic) imageText(control ID, pressed bool) string {
	icon, _ := iconOf(control, pressed)
	return f.icon(*icon)
}

func (f *classic) picture(control ID, pressed bool) (image.Image, error) {
	field, _ := iconOf(control, pressed)
	icon, inColor := *field, f.file.HasColor()
	if icon == nil {
		return nil, errNoImage
	}
	pixels, err := panel.Pixels(icon, inColor)
	if err != nil {
		return nil, err
	}
	width := int(icon.Width)
	return &image.Paletted{Pix: pixels, Stride: width, Rect: image.Rect(0, 0, width, int(icon.Height)), Palette: panel.Palette(inColor)}, nil
}

func (f *classic) imageReader(control ID, pressed bool) func(path string) (ID, error) {
	_, background := iconOf(control, pressed)
	inColor := f.file.HasColor()
	return func(path string) (ID, error) {
		img, err := openImage(path, image.Pt(ccf.PanelWidth, ccf.PanelHeight))
		if err != nil {
			return ID{}, err
		}
		return idOf(newIcon(img, background, inColor)), nil
	}
}

func (f *classic) setImage(control ID, pressed bool, img ID) (changes, error) {
	icon, _ := iconOf(control, pressed)
	undo := changes{keep(icon)}
	*icon, _ = img.record.(*ccf.Icon)
	return undo, nil
}

func (f *classic) extender(device ID) uint8 {
	if d, ok := device.record.(*ccf.Device); ok {
		return d.RFExtender
	}
	return 0
}

func (f *classic) setExtender(device ID, value uint8) changes {
	d, ok := device.record.(*ccf.Device)
	if !ok {
		return nil
	}
	undo := changes{keep(&d.RFExtender)}
	d.RFExtender = value
	return undo
}

func (f *classic) list(owner ID, index int) ID {
	switch o := owner.record.(type) {
	case *ccf.Button:
		return idOf(&o.Actions)
	case *ccf.Device:
		if index == 0 {
			return idOf(&o.Actions)
		}
		return idOf(&o.Keys[index-1])
	case *ccf.Timer:
		return idOf([]*ccf.Action{&o.StartAction, &o.EndAction}[index])
	}
	return ID{}
}

func (f *classic) hasSystemFunction(ID, int) bool { return false }

func (f *classic) hardKeys(device ID) []HardKey {
	d, ok := device.record.(*ccf.Device)
	if !ok {
		return nil
	}
	var keys []HardKey
	for i, name := range f.file.KeyNames() {
		k := HardKey{ID: i, List: i + 1, Name: Capital(name), Actions: len(actionsIn(f.list(device, i+1)))}
		if own := keyName(d, i); own != nil {
			k.Label, k.Nameable = textOf(*own), true
		}
		keys = append(keys, k)
	}
	return keys
}

// keyName returns the field with the name of a hard key, or nil when the remote
// shows none.
func keyName(d *ccf.Device, key int) **ccf.String {
	switch key {
	case ccf.KeyLeft:
		return &d.LeftKeyName
	case ccf.KeyRight:
		return &d.RightKeyName
	case ccf.KeyFarLeft:
		return &d.FarLeftKeyName
	case ccf.KeyFarRight:
		return &d.FarRightKeyName
	}
	return nil
}

func (f *classic) renameKey(device ID, list int, name string) (changes, error) {
	return setName(keyName(device.record.(*ccf.Device), list-1), name)
}

// keyList returns 0, because a key of a CCF file is not a record.
func (f *classic) keyList(ID, any) int { return 0 }

// stepKinds holds the actions that the editor can make, by their Kind.
var stepKinds = []struct {
	name   string
	action ccf.Action // Without its target.
}{
	KindIRCode:  {"Send an IR code", ccf.Action{Type: ccf.ActionIRCode}},
	KindWait:    {"Wait", ccf.Action{Type: ccf.ActionDelay}},
	KindButton:  {"Press a button", ccf.Action{Type: ccf.ActionButtonAlias}},
	KindKey:     {"Press a hard key", ccf.Action{Type: ccf.ActionKeyAlias}},
	KindDevice:  {"Run the actions of a device", ccf.Action{Type: ccf.ActionDeviceAlias}},
	KindPanel:   {"Go to a panel", ccf.Action{Type: ccf.ActionJump}},
	KindForward: {"Go forward", ccf.Action{Type: ccf.ActionJump, P2: ccf.JumpForward}},
	KindBack:    {"Go back", ccf.Action{Type: ccf.ActionJump, P2: ccf.JumpBack}},
	KindDown:    {"Scroll down", ccf.Action{Type: ccf.ActionJump, P2: ccf.JumpScrollDown}},
	KindUp:      {"Scroll up", ccf.Action{Type: ccf.ActionJump, P2: ccf.JumpScrollUp}},
}

// kindOf returns the index of an action in stepKinds, or -1.
func kindOf(a *ccf.Action) Kind {
	for i := range stepKinds {
		k := &stepKinds[i].action
		if k.Type == a.Type && k.IsSpecialJump() == a.IsSpecialJump() && (!a.IsSpecialJump() || k.P2 == a.P2) {
			return Kind(i)
		}
	}
	return -1
}

// ProntoEdit keeps the jump of a control in a field of its own and saves it as
// the last action, and real files agree. So no edit puts an action after a jump,
// and no list gets a second one. A file can break the rule. Then its other
// actions keep their order.

func isJump(a ccf.Action) bool {
	return a.Type == ccf.ActionJump || a.Type == ccf.ActionMarantzJump
}

// stepPlace returns where an action goes among the others when it is wanted at
// an index, or -1 when it is a second jump.
func stepPlace(others []ccf.Action, a ccf.Action, i int) int {
	first := slices.IndexFunc(others, isJump)
	switch {
	case first < 0 && isJump(a):
		return len(others)
	case first < 0:
		return i
	case isJump(a):
		return -1
	}
	return min(i, first)
}

func (f *classic) stepNote(list ID) string {
	if ofTimer(list) {
		return timerNote
	}
	if !slices.ContainsFunc(actionsIn(list), isJump) {
		return ""
	}
	return "An action that goes to a panel or scrolls must be the last one, and a list can have only one."
}

// kinds leaves out the jumps when another action is a jump.
func (f *classic) kinds(list ID, at int) (kinds []Kind, names []string) {
	actions := actionsIn(list)
	jumps := at < len(actions) && isJump(actions[at]) || !slices.ContainsFunc(actions, isJump)
	for i, k := range stepKinds {
		if isJump(k.action) && !jumps || ofTimer(list) && !timerCanRun(Kind(i)) {
			continue
		}
		kinds, names = append(kinds, Kind(i)), append(names, k.name)
	}
	return kinds, names
}

// actionsIn returns the actions of a list, which can be empty.
func actionsIn(list ID) []ccf.Action {
	if l, ok := list.record.(**ccf.ActionList); ok && *l != nil {
		return (*l).Actions
	}
	if a, ok := list.record.(*ccf.Action); ok && *a != (ccf.Action{Span: a.Span}) {
		return []ccf.Action{*a}
	}
	return nil
}

func (f *classic) steps(list ID) []Step {
	var all []Step
	for _, a := range actionsIn(list) {
		s := NewStep(kindOf(&a))
		s.Device, s.Panel, s.Button = idOf(a.Device), idOf(a.Panel), idOf(a.Button)
		if a.IRCode != nil {
			s.code = a.IRCode
		}
		switch {
		case a.Type == ccf.ActionDelay:
			s.Delay = int(a.P2)
		case a.Type == ccf.ActionKeyAlias && int64(a.P2) < int64(len(f.file.KeyNames())):
			s.Key = int(a.P2)
		}
		all = append(all, s)
	}
	return all
}

// action returns the step for a CCF file. It keeps the unknown values of the
// old action when the kind does not change.
func (s Step) action(old ccf.Action) ccf.Action {
	a := stepKinds[s.Kind].action
	if s.Kind == kindOf(&old) && (s.Kind == KindIRCode || s.Kind == KindWait) {
		a = old
	}
	switch s.Kind {
	case KindWait:
		a.P2 = uint32(s.Delay) //nolint:gosec // The form limits it.
	case KindKey:
		a.P2 = uint32(s.Key) //nolint:gosec // The form has a key from the list.
	case KindIRCode:
		a.IRCode = s.code
	}
	a.Device, _ = s.Device.record.(*ccf.Device)
	a.Panel, _ = s.Panel.record.(*ccf.Panel)
	a.Button, _ = s.Button.record.(*ccf.Button)
	return a
}

func (f *classic) stepTexts(list ID) []StepText {
	var texts []StepText
	for _, a := range actionsIn(list) {
		texts = append(texts, f.actionText(&a))
	}
	return texts
}

// setActions gives one control its own list, because another control can use the
// old one.
func setActions(list ID, actions []ccf.Action) changes {
	if a, ok := list.record.(*ccf.Action); ok { // Of a timer.
		undo := changes{keep(a)}
		*a = ccf.Action{}
		if len(actions) > 0 {
			*a = actions[0]
		}
		return undo
	}
	l := list.record.(**ccf.ActionList)
	undo := changes{keep(l)}
	*l = nil
	if len(actions) > 0 {
		*l = &ccf.ActionList{Actions: actions}
	}
	return undo
}

func (f *classic) insertStep(list ID, i int, s Step) (int, changes) {
	actions, a := actionsIn(list), s.action(ccf.Action{})
	if ofTimer(list) && (len(actions) > 0 || !timerCanRun(s.Kind)) {
		return i, nil
	}
	at := stepPlace(actions, a, i)
	if at < 0 {
		return i, nil
	}
	return at, setActions(list, slices.Insert(slices.Clone(actions), at, a))
}

func (f *classic) removeStep(list ID, i int) changes {
	return setActions(list, slices.Delete(slices.Clone(actionsIn(list)), i, i+1))
}

// moveStep lets no action pass a jump on the way down, and no jump go up.
func (f *classic) moveStep(list ID, from, to int) (int, changes) {
	actions := actionsIn(list)
	if isJump(actions[from]) {
		to = max(from, to)
	}
	if n := slices.IndexFunc(actions[from+1:], isJump); n >= 0 {
		to = min(to, from+n)
	}
	if to == from {
		return from, nil
	}
	return to, setActions(list, moved(actions, from, to))
}

func (f *classic) setStep(list ID, i int, s Step) (int, changes) {
	actions := actionsIn(list)
	if len(actions) == 0 || ofTimer(list) && !timerCanRun(s.Kind) && s.Kind != kindOf(&actions[i]) {
		return i, nil
	}
	a := s.action(actions[i])
	if !isJump(a) || isJump(actions[i]) {
		return i, setAction(list, i, a)
	}
	others := slices.Delete(slices.Clone(actions), i, i+1)
	at := stepPlace(others, a, i)
	if at < 0 {
		return i, nil
	}
	return at, setActions(list, slices.Insert(others, at, a))
}

func setAction(list ID, i int, a ccf.Action) changes {
	actions := slices.Clone(actionsIn(list))
	old := actions[i]
	old.Span, a.Span = ccf.Span{}, ccf.Span{}
	if a == old {
		return nil
	}
	actions[i] = a
	return setActions(list, actions)
}

// setCommand gives the action its own IR code, because other actions can use
// the old one. In a colour file, that code gets an empty prefix, because the old
// prefix can name the old command.
func (f *classic) setCommand(list ID, i int, s Step, hex string) (changes, error) {
	old := actionsIn(list)[i]
	if old.Type != ccf.ActionIRCode {
		old = ccf.Action{Type: ccf.ActionIRCode}
	}
	// This also keeps a code that the parser refuses.
	if old.IRCode != nil && strings.EqualFold(strings.Join(strings.Fields(hex), " "), ccf.FormatProntoHex(old.IRCode.Data)) {
		return nil, nil
	}
	data, err := ccf.ParseProntoHex(hex)
	if err != nil {
		return nil, err
	}
	old.IRCode = &ccf.IRCode{Name: s.code.Name, Data: data}
	return setAction(list, i, old), nil
}

var greyNames = [4]string{"black", "dark grey", "light grey", "white"}

func (f *classic) kindWord(control ID) string {
	if control.record.(*ccf.Child).Frame != nil {
		return "frame"
	}
	return "button"
}

func (f *classic) facts(p Part) []Fact {
	var facts []Fact
	look := func(name, value string) { facts = append(facts, Fact{InLook, name, value, notYet}) }
	font := func(font uint8) {
		if points := panel.Points(font); points > 0 {
			look("Font", count(points, "point"))
		} else {
			look("Font", noFont)
		}
	}
	switch r := p.Record().record.(type) {
	case *ccf.Child:
		if frame := r.Frame; frame != nil {
			font(frame.Font)
			look("Colours", colours(frame.Colors))
			look("Image", f.icon(frame.Icon))
			break
		}
		button := idOf(r.Button)
		font(r.Button.Font)
		if tag := textOf(r.Button.IDTag); tag != "" {
			look("Tag", label(tag))
		}
		look("Colours", colours(shownState(button, false).Colors))
		look("Colours, pressed", colours(shownState(button, true).Colors))
	case *ccf.Device:
		if !f.file.HasColor() {
			break
		}
		channel := "Unknown"
		if n, ok := f.file.RFChannel(); ok {
			channel = strconv.Itoa(int(n))
		}
		facts = append(facts, Fact{InSending, "RF channel", channel, "Prontosaurus does not yet know how to change the channel safely."})
	}
	return facts
}

const noFont = "None, so the label is hidden"

func colours(c ccf.Color) string {
	if c.Indexed {
		return fmt.Sprintf("Colour %d for the text on colour %d", c.Foreground(), c.Background())
	}
	return Capital(greyNames[c.Foreground()]) + " text on " + greyNames[c.Background()]
}

// icon describes an image.
func (f *classic) icon(icon *ccf.Icon) string {
	if icon == nil {
		return "None"
	}
	text := fmt.Sprintf("%d × %d", icon.Width, icon.Height)
	if _, err := panel.Pixels(icon, f.file.HasColor()); err != nil {
		text += ", which Prontosaurus cannot read"
	}
	switch others := f.uses.icons[icon] - 1; {
	case others == 1:
		text += ", shared with 1 other control"
	case others > 1:
		text += fmt.Sprintf(", shared with %d other controls", others)
	}
	return text
}

// actionText returns one action in words. Validate reports a missing target.
func (f *classic) actionText(a *ccf.Action) StepText {
	device := ""
	if a.Device != nil {
		device = label(textOf(a.Device.Name))
	}
	switch a.Type {
	case ccf.ActionIRCode:
		switch {
		case a.IRCode == nil:
			return StepText{Icon: "signal", Verb: "Send a missing IR code"}
		case textOf(a.IRCode.Name) == "":
			return StepText{Icon: "signal", Verb: "Send an IR code without a name"}
		}
		return StepText{"signal", "Send IR code", label(textOf(a.IRCode.Name))}
	case ccf.ActionButtonAlias:
		if a.Button == nil {
			return textFor("link", "Press a missing button of", device)
		}
		if name := textOf(a.Button.Name); name != "" {
			return textOn("link", "Press", device, label(name))
		}
		if p, ok := f.placeOf(idOf(a.Button), idOf(a.Device)); ok {
			return textOn("link", fmt.Sprintf("Press the button at %d, %d on", p.at.X, p.at.Y), device, label(f.name(p.panel)))
		}
		return textFor("link", "Press a button without a name of", device)
	case ccf.ActionJump, ccf.ActionMarantzJump:
		if a.IsSpecialJump() {
			return StepText{Icon: "jump", Verb: map[uint32]string{
				ccf.JumpForward: "Go forward", ccf.JumpBack: "Go back",
				ccf.JumpScrollDown: "Scroll down", ccf.JumpScrollUp: "Scroll up", ccf.JumpMouseMode: "Start mouse mode",
			}[a.P2]}
		}
		if a.Panel == nil {
			return textFor("jump", "Go to a missing panel of", device)
		}
		return textOn("jump", "Go to panel", device, label(textOf(a.Panel.Name)))
	case ccf.ActionDelay:
		return waitText(int64(a.P2))
	case ccf.ActionKeyAlias:
		keys := f.file.KeyNames()
		if int64(a.P2) >= int64(len(keys)) {
			return textFor("link", "Press a missing key of", device)
		}
		return textOn("link", "Press the key", device, Capital(keys[a.P2]))
	case ccf.ActionDeviceAlias:
		return textFor("link", "Run the actions of", device)
	case ccf.ActionTimer:
		if a.Timer == nil {
			return StepText{Icon: "more", Verb: "Use a missing timer"}
		}
		return StepText{Icon: "more", Verb: "Use the timer " + hours(a.Timer)}
	case ccf.ActionBeep:
		return StepText{Icon: "beep", Verb: fmt.Sprintf("Beep at %d Hz for %d ms with a duty cycle of %d%%", a.P2>>8&0xffff, a.P2>>24*10, a.P2&0xff)}
	}
	return unknownText()
}

func hours(t *ccf.Timer) string {
	return fmt.Sprintf("from %02d:%02d to %02d:%02d", t.StartTime/60, t.StartTime%60, t.EndTime/60, t.EndTime%60)
}

func textOf(s *ccf.String) string {
	if s == nil {
		return ""
	}
	return s.Text()
}

// newString returns nil for an empty text, as ProntoEdit stores it.
func newString(text string) (*ccf.String, error) {
	const limit = 255 // The length has one byte.
	raw, err := latin1(text)
	if err != nil {
		return nil, err
	}
	if len(raw) > limit {
		return nil, fmt.Errorf("this has %d characters, and the limit is %d. Shorten it", len(raw), limit)
	}
	if raw == nil {
		return nil, nil
	}
	return &ccf.String{Raw: raw}, nil
}
