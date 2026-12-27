package document

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// ng is a Pronto NG file. A page there has the role of a panel.
type ng struct {
	file   *pcf.File
	locked string       // Why the file cannot change, or empty.
	pages  []Row        // The navigation, for placeOf.
	shown  ID           // The page that images belongs to.
	images panel.Images // What draw decoded.
}

type pageList = pcf.Ref[pcf.ActionList]

func (f *ng) traits() Traits {
	return Traits{
		PanelWord:  "page",
		SelectHint: "Select a control on the page to see its properties.",
		DelayLabel: "Delay, stored value", // No source gives the unit.
		MaxSize:    math.MaxInt16,
	}
}

func (f *ng) readOnly() string { return f.locked }

func (f *ng) validate() []ccf.Diagnostic { return f.file.Validate() }

func (f *ng) encode() ([]byte, error) { return f.file.Encode() }

func (f *ng) rows() []Row {
	f.pages = pageRows(f.file)
	return f.pages
}

func (f *ng) place(p ID) []panel.Control {
	if p, ok := p.record.(*pcf.Page); ok {
		return panel.PlacePage(p)
	}
	return nil
}

func (f *ng) draw(p ID, controls []panel.Control, pressed bool) *image.RGBA {
	if f.images == nil || f.shown != p {
		f.shown, f.images = p, panel.Images{}
	}
	return panel.DrawPage(controls, pressed, f.images)
}

func (f *ng) name(record ID) string {
	switch r := record.record.(type) {
	case *pcf.Item:
		return labelOf(r.Label)
	case *pcf.Device:
		return labelOf(r.Name)
	case *pcf.Page:
		return labelOf(r.Name)
	}
	return ""
}

func (f *ng) button(control ID) ID {
	if i, ok := control.record.(*pcf.Item); ok && i.Kind == pcf.ItemButton {
		return control
	}
	return ID{}
}

func (f *ng) bounds(control ID) (at, size image.Point) {
	if i, ok := control.record.(*pcf.Item); ok {
		return image.Point(i.Position.Value), image.Pt(i.Size.Value.Width, i.Size.Value.Height)
	}
	return at, size
}

func (f *ng) rename(button ID, name string) (changes, error) {
	// The file has both characters for the end of a line.
	raw, err := latin1(strings.NewReplacer("\r\n", "\r\n", "\n", "\r\n").Replace(name))
	if err != nil {
		return nil, err
	}
	i := button.record.(*pcf.Item)
	undo := changes{keep(&i.Label), keep(i.Label.Target)} // SetLabel can change either.
	f.file.SetLabel(i, raw)
	return undo, nil
}

func (f *ng) move(control ID, to image.Point) changes {
	i := control.record.(*pcf.Item)
	undo := changes{keep(&i.Position)}
	i.Position.Value = pcf.Point(to)
	return undo
}

func (f *ng) resize(control ID, size image.Point) changes {
	i := control.record.(*pcf.Item)
	undo := changes{keep(&i.Size)}
	i.Size.Value = pcf.Size{Width: size.X, Height: size.Y}
	return undo
}

// The form offers no images, extender or Pronto Hex for a Pronto NG file.

func (f *ng) image(ID, bool) ID { return ID{} }

func (f *ng) imageText(ID, bool) string { return "" }

func (f *ng) imageReader(ID, bool) func(path string) (ID, error) {
	return func(string) (ID, error) { return ID{}, errors.ErrUnsupported }
}

func (f *ng) setImage(ID, bool, ID) changes { return nil }

func (f *ng) setCommand(ID, int, Step, string) (changes, error) {
	return nil, errors.ErrUnsupported
}

// A button can change in its place. The other operations on parts are not here.

func (f *ng) rights(p Part) Rights {
	button := !f.button(p.Control).IsZero()
	return Rights{Rename: button, Place: button}
}

func (f *ng) adds(Part) (kinds []PartKind, names []string) { return nil, nil }

func (f *ng) slots(Part) (slots []Slot, names []string) { return nil, nil }

func (f *ng) addPart(PartKind, Part) (Part, changes, error) {
	return Part{}, nil, errors.ErrUnsupported
}

func (f *ng) copyPart(Part, Slot) (Part, changes, error) {
	return Part{}, nil, errors.ErrUnsupported
}

func (f *ng) movePart(Part, Slot) (Part, changes, error) {
	return Part{}, nil, errors.ErrUnsupported
}

func (f *ng) setHidden(Part, bool) changes { return nil }

func (f *ng) deletePart(Part) (undo changes, uses []string) { return nil, nil }

func (f *ng) extender(ID) uint8 { return 0 }

func (f *ng) setExtender(ID, uint8) changes { return nil }

func (f *ng) list(owner ID, index int) ID {
	switch o := owner.record.(type) {
	case *pcf.Item:
		return idOf(&o.ActionList)
	case *pcf.Device:
		if index == 0 {
			return idOf(&o.ActionList)
		}
		return idOf(&keysIn(o)[index-1].ActionList)
	}
	return ID{}
}

func (f *ng) hasSystemFunction(owner ID, index int) bool {
	switch o := owner.record.(type) {
	case *pcf.Item:
		return o.System
	case *pcf.Device:
		return index > 0 && keysIn(o)[index-1].System
	}
	return false
}

func (f *ng) keys(device ID) (ids []int, names []string) {
	d, ok := device.record.(*pcf.Device)
	if !ok {
		return nil, nil
	}
	for _, k := range keysIn(d) {
		ids, names = append(ids, k.KeyID.Value), append(names, keyName(k))
	}
	return ids, names
}

func (f *ng) keyList(device ID, object any) int {
	if d, ok := device.record.(*pcf.Device); ok {
		for i, k := range keysIn(d) {
			if object == k {
				return i + 1
			}
		}
	}
	return 0
}

func (f *ng) kinds() (kinds []Kind, names []string) {
	return []Kind{KindWait, KindButton, KindKey, KindPanel}, []string{"Wait", "Press a button", "Press a key", "Go to a page"}
}

func (f *ng) steps(list ID) []Step {
	var all []Step
	for _, r := range pageSteps(list) {
		all = append(all, pageStep(r.Target))
	}
	return all
}

func (f *ng) stepTexts(list ID) []string {
	var texts []string
	for _, r := range pageSteps(list) {
		texts = append(texts, f.pageActionText(r.Target))
	}
	return texts
}

// keepList keeps the reference and the list, because an edit can change either.
func keepList(list ID) changes {
	l := list.record.(*pageList)
	return changes{keep(l), keep(l.Target)}
}

func (f *ng) setPageSteps(list ID, steps []pcf.Ref[pcf.Action]) changes {
	undo := keepList(list)
	f.file.SetActions(list.record.(*pageList), steps)
	return undo
}

func (f *ng) insertStep(list ID, i int, s Step) changes {
	a := s.pageAction()
	return f.setPageSteps(list, slices.Insert(slices.Clone(pageSteps(list)), i, pcf.Ref[pcf.Action]{Target: &a}))
}

func (f *ng) removeStep(list ID, i int) changes {
	return f.setPageSteps(list, slices.Delete(slices.Clone(pageSteps(list)), i, i+1))
}

func (f *ng) moveStep(list ID, from, to int) changes {
	return f.setPageSteps(list, moved(pageSteps(list), from, to))
}

func (f *ng) setStep(list ID, i int, s Step) changes {
	all := f.steps(list)
	if len(all) == 0 || s == all[i] {
		return nil
	}
	undo := append(keepList(list), keep(pageSteps(list)[i].Target))
	f.file.SetAction(list.record.(*pageList), i, s.pageAction())
	return undo
}

// labelOf returns a stored string with one character for the end of a line.
func labelOf(r pcf.Ref[pcf.String]) string {
	if r.Target == nil {
		return ""
	}
	return strings.ReplaceAll(r.Target.Text(), "\r\n", "\n")
}

func pageRows(f *pcf.File) []Row {
	var out []Row
	seen := map[*pcf.Device]bool{nil: true}
	add := func(d *pcf.Device) {
		seen[d] = true
		out = append(out, Row{Text: label(labelOf(d.Name)), Device: idOf(d), Hidden: d.Hidden.Value})
		for p := d.FirstPage.Target; p != nil && len(out) < maxRows; p = p.Next.Target {
			out = append(out, Row{Text: label(labelOf(p.Name)), Device: idOf(d), Panel: idOf(p), Hidden: p.Hidden.Value})
		}
	}
	section := func(title string, devices ...*pcf.Device) {
		devices = slices.DeleteFunc(devices, func(d *pcf.Device) bool { return seen[d] })
		if len(devices) > 0 {
			out = append(out, Row{Text: title})
		}
		for _, d := range devices {
			if len(out) < maxRows {
				add(d)
			}
		}
	}
	section("System", f.SystemDevice.Target)
	section("Home", f.Home.Target)
	var chain []*pcf.Device
	for d := f.FirstDevice.Target; d != nil; d = d.Next.Target {
		chain = append(chain, d)
	}
	section("Devices", chain...)
	section("Other devices", slices.Clone(f.Devices)...)
	if len(out) >= maxRows {
		out = append(out, Row{Text: "The list is too long to show in full."})
	}
	return out
}

func keysIn(d *pcf.Device) []*pcf.Key {
	var keys []*pcf.Key
	for _, r := range d.Keys {
		if r.Target != nil {
			keys = append(keys, r.Target)
		}
	}
	return keys
}

// keyName uses the number, because no source says which key it is.
func keyName(k *pcf.Key) string {
	kind := "Hard key"
	if k.Kind == pcf.KeyFirm {
		kind = "Firm key"
	}
	name := fmt.Sprintf("%s %d", kind, k.KeyID.Value)
	if text := labelOf(k.Label); text != "" {
		name += fmt.Sprintf(" %q", text)
	}
	return name
}

func (f *ng) placeOf(button, device ID) (place, bool) {
	if button.IsZero() {
		return place{}, false
	}
	for _, r := range f.pages {
		if r.Panel.IsZero() || r.Device != device {
			continue
		}
		for _, c := range f.place(r.Panel) {
			if button == idOf(c.Item) {
				return place{r.Device, r.Panel, c.Bounds.Min}, true
			}
		}
	}
	return place{}, false
}

func pageSteps(list ID) []pcf.Ref[pcf.Action] {
	if l, ok := list.record.(*pageList); ok && l.Target != nil {
		return l.Target.Actions
	}
	return nil
}

func pageStep(a *pcf.Action) Step {
	s := NewStep(-1)
	if a == nil {
		return s
	}
	s.Device = idOf(a.Device.Target)
	switch a.Kind {
	case pcf.ActionDelay:
		s.Kind, s.Delay = KindWait, a.Delay.Value
	case pcf.ActionButtonAlias:
		s.Kind, s.Button = KindButton, idOf(a.Button.Target)
	case pcf.ActionJump:
		s.Kind, s.Panel = KindPanel, idOf(a.Page.Target)
	case pcf.ActionKeyAlias:
		s.Kind, s.Key = KindKey, a.KeyID.Value
	}
	return s
}

// pageAction returns the step for a Pronto NG file. The form offers no other
// kind there.
func (s Step) pageAction() pcf.Action {
	var a pcf.Action
	a.Device.Target, _ = s.Device.record.(*pcf.Device)
	switch s.Kind {
	case KindWait:
		a.Kind, a.Delay.Value = pcf.ActionDelay, s.Delay
	case KindButton:
		a.Kind = pcf.ActionButtonAlias
		a.Button.Target, _ = s.Button.record.(*pcf.Item)
	case KindPanel:
		a.Kind = pcf.ActionJump
		a.Page.Target, _ = s.Panel.record.(*pcf.Page)
	case KindKey:
		a.Kind, a.KeyID.Value = pcf.ActionKeyAlias, s.Key
	}
	return a
}

// pageActionText returns one action in words. Validate reports a missing
// target.
func (f *ng) pageActionText(a *pcf.Action) string {
	if a == nil {
		return "A missing action"
	}
	device := "a missing device"
	if a.Device.Target != nil {
		device = fmt.Sprintf("%q", labelOf(a.Device.Target.Name))
	}
	switch a.Kind {
	case pcf.ActionIRCode:
		if name := labelOf(a.Name); name != "" {
			return fmt.Sprintf("Send the IR code %q", name)
		}
		return "Send an IR code without a name"
	case pcf.ActionDatabaseCode:
		return fmt.Sprintf("Send the database function %s", a.FunctionID.Value)
	case pcf.ActionButtonAlias:
		if a.Button.Target == nil {
			return "Press a missing button of " + device
		}
		if name := labelOf(a.Button.Target.Label); name != "" {
			return fmt.Sprintf("Press the button %q of %s", name, device)
		}
		if p, ok := f.placeOf(idOf(a.Button.Target), idOf(a.Device.Target)); ok {
			return fmt.Sprintf("Press the button at %d, %d on the page %q of %s", p.at.X, p.at.Y, f.name(p.panel), device)
		}
		return "Press a button without a name of " + device
	case pcf.ActionJump:
		if a.Page.Target == nil {
			return "Go to a missing page of " + device
		}
		return fmt.Sprintf("Go to the page %q of %s", labelOf(a.Page.Target.Name), device)
	case pcf.ActionKeyAlias:
		if a.KeyRef.Element != nil {
			return fmt.Sprintf("Press the key with the reference %d of %s", a.KeyRef.ID, device)
		}
		if a.Key() == nil {
			return "Press a missing key of " + device
		}
		name := keyName(a.Key())
		return fmt.Sprintf("Press the %s of %s", strings.ToLower(name[:1])+name[1:], device)
	case pcf.ActionDelay:
		return fmt.Sprintf("Wait, stored value %d", a.Delay.Value)
	case pcf.ActionBeep:
		return "Beep, stored values " + a.Beep.Value
	}
	return "An unknown action"
}

// route shows the stored text, because no source gives the form of the
// numbers.
func (f *ng) route(device ID) string {
	s := device.record.(*pcf.Device).Settings.Target
	if s == nil {
		return "The file has no radio or database settings for this device."
	}
	return fmt.Sprintf("Stored values, which you cannot change here:\nRF channel: %s\nRF extender: %s\nDatabase device type: %s\nDatabase code set: %s\nDatabase brand: %s",
		cmp.Or(s.Channel.Value, "none"), cmp.Or(s.Extender.Value, "none"),
		cmp.Or(s.DeviceType.Value, "none"), cmp.Or(s.CodeSet.Value, "none"), cmp.Or(s.Brand.Value, "none"))
}

// sizeNote says that an edit of the button shows on other pages, or returns
// an empty string.
func (f *ng) sizeNote(button ID) string {
	n := 0
	for _, p := range f.file.Pages {
		if slices.ContainsFunc(panel.PlacePage(p), func(c panel.Control) bool { return button == idOf(c.Item) }) {
			n++
		}
	}
	if n < 2 {
		return ""
	}
	return fmt.Sprintf("This button is on %d pages. A change shows on each of them.", n)
}

// describe returns the properties of the selected item or device. A file
// that cannot change has no form, so the text then has everything.
func (f *ng) describe(c *panel.Control, shown ID) string {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	actions := func(list ID) {
		for n, r := range pageSteps(list) {
			line("%d. %s", n+1, f.pageActionText(r.Target))
		}
	}
	if c == nil {
		device := shown.record.(*pcf.Device)
		line("Kind: device\nName: %q\n\n%s", labelOf(device.Name), f.route(shown))
		line("\nActions of the device itself: %d", len(pageSteps(idOf(&device.ActionList))))
		actions(idOf(&device.ActionList))
		for _, k := range keysIn(device) {
			line("\n%s, %s", keyName(k), count(len(pageSteps(idOf(&k.ActionList))), "action"))
			actions(idOf(&k.ActionList))
		}
		return b.String()
	}

	i := c.Item
	kind := map[string]string{pcf.ItemButton: "button", pcf.ItemPanel: "panel", pcf.ItemStatus: "status field"}[i.Kind]
	line("Kind: %s", kind)
	if f.locked != "" || i.Kind != pcf.ItemButton {
		line("Name: %q", labelOf(i.Label))
		at, size := f.bounds(idOf(i))
		line("Position: %d, %d\nSize: %d x %d", at.X, at.Y, size.X, size.Y)
	}
	if i.Status != "" {
		line("Shows: %s", i.Status)
	}
	if i.SystemObject.Value != "" {
		line("System object: %s", i.SystemObject.Value)
	}
	if font := i.Font.Value; font.Size > 0 {
		line("Font: %s, %d pt", font.Name, font.Size)
	} else {
		line("Font: none, so the name is hidden")
	}
	line("Alignment: %s", i.TextAlignment.Value)
	line("Colours: %s", pageColours(i.TextColor.Value, i.BGColor.Value))
	for _, r := range i.Bitmaps {
		line("Image: %s", pageImage(r))
	}
	if i.Kind == pcf.ItemButton {
		line("Image: %s", pageImage(i.BitmapNormal))
		line("\nPressed")
		line("Colours: %s", pageColours(i.TextColorPressed.Value, i.BGColorPressed.Value))
		line("Image: %s", pageImage(i.BitmapPressed))
		if f.locked != "" {
			line("\nActions, in order: %d", len(pageSteps(idOf(&i.ActionList))))
			actions(idOf(&i.ActionList))
		}
	}
	return b.String()
}

func pageColours(text, background pcf.Color) string {
	return fmt.Sprintf("#%02x%02x%02x text on #%02x%02x%02x", text.R, text.G, text.B, background.R, background.G, background.B)
}

func pageImage(r pcf.Ref[pcf.Bitmap]) string {
	if r.Target == nil {
		return "none"
	}
	img, err := r.Target.Image()
	if err != nil {
		return fmt.Sprintf("not readable (%v)", err)
	}
	size := img.Bounds().Size()
	return fmt.Sprintf("%d x %d, %s", size.X, size.Y, cmp.Or(r.Target.Transparency, "no transparency mode"))
}
