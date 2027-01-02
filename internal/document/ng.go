package document

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
	"github.com/wimpysworld/Prontosaurus/internal/sif"
)

// ng is a Pronto NG, a ProntoNEO or an iPronto file. A page there has the role of a panel.
type ng struct {
	withoutScripts
	file   *pcf.File
	locked string       // Why the file cannot change, or empty.
	pages  []Row        // The navigation, for placeOf.
	shown  ID           // The page that images belongs to.
	images panel.Images // What draw decoded.
}

type pageList = pcf.Ref[pcf.ActionList]

func (f *ng) traits() Traits {
	frame := "panel"
	if f.neo() && !f.ipronto() {
		frame = "" // A ProntoNEO page has none.
	}
	return Traits{
		FrameWord:          frame,
		PanelWord:          "page",
		MaxSize:            math.MaxInt16,
		MaxPlace:           f.maxPlace(),
		OneLine:            f.neo(),
		PressedNeedsNormal: true,
		Scripts:            f.pro41(),
	}
}

func (f *ng) readOnly() string { return f.locked }

func (f *ng) validate() []ccf.Diagnostic { return f.file.Validate() }

func (f *ng) encode() ([]byte, error) { return f.file.Encode() }

func (f *ng) rows() []Row {
	f.pages = timerRows(pageRows(f.file), f.file.Timers, f.name)
	return f.pages
}

func (f *ng) place(p ID) []panel.Control {
	if p, ok := p.record.(*pcf.Page); ok {
		return panel.PlacePage(p, f.area())
	}
	return nil
}

func (f *ng) draw(p ID, controls []panel.Control, pressed func(i int) bool) *image.RGBA {
	if f.images == nil || f.shown != p {
		f.shown, f.images = p, panel.Images{}
	}
	behind := f.behind(p)
	if len(behind) > 0 {
		own := pressed
		controls, pressed = slices.Concat(behind, controls), func(i int) bool { return i >= len(behind) && own(i-len(behind)) }
	}
	return panel.DrawPage(controls, pressed, f.images, f.area(), f.greys(), f.ipronto() || f.pro41())
}

// behind returns what a Pronto NG shows behind a page: the third page of the system
// device, which has the status bar and the background. The original firmware of an
// RU960 and an RU980 does this in an emulator, and also when that page is hidden.
func (f *ng) behind(p ID) []panel.Control {
	system := f.file.SystemDevice.Target
	if f.file.Variant.Family() != pcf.NG || system == nil {
		return nil
	}
	if slices.ContainsFunc(f.pages, func(r Row) bool { return r.Panel == p && r.Device == idOf(system) }) {
		return nil
	}
	page := system.FirstPage.Target
	for range 2 {
		if page != nil {
			page = page.Next.Target
		}
	}
	if page == nil {
		return nil
	}
	return panel.PlacePage(page, f.area())
}

func (f *ng) outline() *panel.Outline {
	switch {
	case f.pro41():
		return panel.ProfessionalRemote(f.file.Variant.Type, f.area().Size())
	case f.ipronto():
		return panel.IProntoRemote(f.area().Size())
	case f.file.Variant.Type == "001":
		return panel.RC3200Remote
	case f.file.Variant.Type == "006":
		return panel.TSU501Remote
	case f.neo():
		return panel.NEORemote
	case !f.file.Variant.Grey():
		return panel.NGColorRemote
	}
	return panel.NGRemote
}

func (f *ng) name(record ID) string {
	if r := nameRef(record); r != nil {
		return labelOf(*r)
	}
	return ""
}

func (f *ng) title(record ID) string { return words(f.name(record)) }

func (f *ng) button(control ID) ID {
	if i, ok := control.record.(*pcf.Item); ok && i.Kind == pcf.ItemButton {
		return control
	}
	return ID{}
}

func (f *ng) bounds(control ID) (at, size image.Point) {
	if i, ok := control.record.(*pcf.Item); ok {
		return i.Bounds().Min, i.Bounds().Size()
	}
	return at, size
}

func (f *ng) put(control ID, at, size image.Point) changes {
	i := control.record.(*pcf.Item)
	undo := changes{keep(&i.Position), keep(&i.Size)}
	if _, old := f.bounds(control); size != old { // A move keeps a size of -1.
		i.Size.Value = pcf.Size{Width: size.X, Height: size.Y}
	}
	i.Position.Value = pcf.Point(at)
	return undo
}

// sizeFixed reports whether the item has an image. ProntoProEdit NG gives such a
// button the size of its normal image. In the real files of version 3, that is
// the size of each button and panel with an image.
func (f *ng) sizeFixed(control ID) bool {
	i, ok := control.record.(*pcf.Item)
	return ok && (i.BitmapNormal.Target != nil || len(i.Bitmaps) > 0 && i.Bitmaps[0].Target != nil)
}

func (f *ng) imageSized(control ID) bool { return f.sizeFixed(control) }

// setCommand keeps the duration of an IR code. An action of another kind becomes
// a new IR code.
func (f *ng) setCommand(list ID, i int, s Step, hex string) (changes, error) {
	switch {
	case f.neo():
		return nil, errNEOCode
	case f.pro41():
		return nil, errProfessionalCode
	}
	// This also keeps a code that has no Pronto Hex.
	if old := f.steps(list)[i]; old.Kind == KindIRCode && strings.EqualFold(strings.Join(strings.Fields(hex), " "), old.CodeHex()) {
		return nil, nil
	}
	if why := s.CodeLock(); why != "" {
		return nil, errors.New(strings.TrimSuffix(why, "."))
	}
	code, err := sif.FromHex(hex)
	if err != nil {
		return nil, err
	}
	if s.page.Kind == "" {
		s.page.Kind, s.name = pcf.ActionIRCode, string(pageText(s.CodeName()))
	}
	s.page.Code.Value = pcf.CodeText(code)
	_, undo := f.setStep(list, i, s)
	return undo, nil
}

func (f *ng) list(owner ID, index int) ID {
	switch o := owner.record.(type) {
	case *pcf.Item:
		return idOf(&o.ActionList)
	case *pcf.Device:
		if index == 0 {
			if f.neo() { // Its devices have no actions of their own.
				return ID{}
			}
			return idOf(&o.ActionList)
		}
		return idOf(&keysIn(o)[index-1].ActionList)
	case *pcf.Timer:
		return idOf([]*pageList{&o.Start, &o.Stop}[index])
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

func (f *ng) hardKeys(device ID) []HardKey {
	d, ok := device.record.(*pcf.Device)
	if !ok {
		return nil
	}
	var keys []HardKey
	for i, k := range keysIn(d) {
		key := f.hardKey(k)
		key.List, key.Actions = i+1, len(pageSteps(idOf(&k.ActionList)))
		keys = append(keys, key)
	}
	return keys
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

func (f *ng) kinds(ID, int) (kinds []Kind, names []string) {
	kinds = []Kind{KindIRCode, KindWait, KindButton, KindKey, KindPanel}
	names = []string{"Send an IR code", "Wait", "Press a button", "Press a key", "Go to a page"}
	switch {
	case f.ipronto(), f.pro41(): // No real file shows how an action names a hard key.
		return []Kind{KindWait, KindButton, KindPanel}, []string{names[1], names[2], names[4]}
	case f.neo():
		return kinds[1:], names[1:]
	}
	return kinds, names
}

func (f *ng) stepNote(list ID) string {
	if f.isFull(list) {
		return fmt.Sprintf("This list is full. It can have only %d actions.", neoMaxActions)
	}
	return ""
}

func (f *ng) steps(list ID) []Step {
	var all []Step
	for _, r := range pageSteps(list) {
		s := pageStep(r.Target)
		if f.neo() || f.pro41() {
			s = neoStep(s)
		}
		all = append(all, s)
	}
	return all
}

func (f *ng) stepTexts(list ID) []StepText {
	var texts []StepText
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
	return append(undo, f.file.SetActions(list.record.(*pageList), steps)...)
}

func (f *ng) insertStep(list ID, i int, s Step) (int, changes) {
	if s.Kind == KindIRCode && !s.HasCode() || f.isFull(list) {
		return i, nil
	}
	a := s.pageAction()
	added, undo := &a, changes(nil)
	if s.page.Kind != "" {
		added, undo = f.file.CopyAction(s.page, []byte(s.name))
	}
	return i, append(undo, f.setPageSteps(list, slices.Insert(slices.Clone(pageSteps(list)), i, pcf.Ref[pcf.Action]{Target: added}))...)
}

func (f *ng) removeStep(list ID, i int) changes {
	return f.setPageSteps(list, slices.Delete(slices.Clone(pageSteps(list)), i, i+1))
}

func (f *ng) moveStep(list ID, from, to int) (int, changes) {
	return to, f.setPageSteps(list, moved(pageSteps(list), from, to))
}

func (f *ng) setStep(list ID, i int, s Step) (int, changes) {
	all := f.steps(list)
	if len(all) == 0 || s == all[i] || s.Kind == KindIRCode && !s.HasCode() {
		return i, nil
	}
	if s.page.Kind != "" {
		if s.Kind == KindIRCode && all[i].Kind == KindIRCode && (s.page.Record == pcf.Record{} || s.page.Record == all[i].page.Record) {
			return i, f.file.SetCode(list.record.(*pageList), i, s.page.Code.Value, []byte(s.name))
		}
		copied, undo := f.file.CopyAction(s.page, []byte(s.name))
		actions := slices.Clone(pageSteps(list))
		actions[i].Target = copied
		return i, append(undo, f.setPageSteps(list, actions)...)
	}
	undo := append(keepList(list), keep(pageSteps(list)[i].Target))
	f.file.SetAction(list.record.(*pageList), i, s.pageAction())
	return i, undo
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
	add := func(kind NodeKind, d *pcf.Device) {
		out = append(out, Row{Kind: kind, Text: spell(labelOf(d.Name)), Device: idOf(d), Hidden: d.Hidden.Value})
		for p := d.FirstPage.Target; p != nil && len(out) < maxRows; p = p.Next.Target {
			out = append(out, Row{Kind: NodePanel, Text: spell(labelOf(p.Name)), Device: idOf(d), Panel: idOf(p), Hidden: p.Hidden.Value})
		}
	}
	section := func(title string, kind NodeKind, devices ...*pcf.Device) {
		devices = slices.DeleteFunc(devices, func(d *pcf.Device) bool {
			shown := seen[d]
			seen[d] = true
			return shown
		})
		if len(devices) > 0 {
			out = append(out, Row{Kind: NodeHeading, Text: title})
		}
		for _, d := range devices {
			if len(out) < maxRows {
				add(kind, d)
			}
		}
	}
	section("System", NodeDevice, f.SystemDevice.Target)
	section("Home", NodeHome, f.Home.Target)
	section("Devices", NodeDevice, f.DeviceChain(f.FirstDevice.Target)...)
	section("Other devices", NodeDevice, append(f.DeviceChain(f.TemplateDevice.Target), f.Devices...)...)
	if len(out) >= maxRows {
		out = append(out, Row{Kind: NodeHeading, Text: tooLong})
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

// keyNames holds the names of the hard keys by their KeyID.
var keyNames = map[int]string{
	4: "Firm key 1", 5: "Firm key 2", 6: "Firm key 3", 7: "Firm key 4",
	8: "Volume up", 9: "Volume down", 10: "Channel up", 11: "Channel down",
	12: "Cursor up", 13: "Cursor down", 14: "Cursor left", 15: "Cursor right",
	17: "Mute", 22: "Toggle", 23: "Free key", 24: "OK", 25: "Home",
}

// hardKey returns what the record of a key gives, without its List and Actions.
func (f *ng) hardKey(k *pcf.Key) HardKey {
	id := k.KeyID.Value
	return HardKey{
		ID: id, Name: cmp.Or(f.keyName(id), fmt.Sprintf("Hard key %d", id)), Label: words(labelOf(k.Label)), stored: labelOf(k.Label),
		Nameable: k.Kind == pcf.KeyFirm,
	}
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
	case pcf.ActionIRCode:
		s.Kind, s.code, s.page, s.name = KindIRCode, nil, *a, string(a.NameBytes())
	case pcf.ActionDatabaseCode, pcf.ActionDeviceCode: // It cannot change, but it has a CodeLock.
		s.page = *a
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

// pageAction returns the step for a Pronto NG file, but not a code, which
// CopyAction makes. The form offers no other kind there.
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
func (f *ng) pageActionText(a *pcf.Action) StepText {
	if a == nil {
		return StepText{Icon: "more", Verb: "A missing action", Broken: true}
	}
	device := ""
	if a.Device.Target != nil {
		device = spell(labelOf(a.Device.Target.Name))
	}
	switch a.Kind {
	case pcf.ActionIRCode:
		missing := a.Code.Value == ""
		if name := labelOf(a.Name); name != "" {
			return StepText{Icon: "signal", Verb: "Send IR code", Name: spell(name), Broken: missing}
		}
		if f.neo() { // No code there has a name.
			return StepText{Icon: "signal", Verb: "Send a learned IR code", Broken: missing}
		}
		return StepText{Icon: "signal", Verb: "Send an IR code without a name", Broken: missing}
	case pcf.ActionDatabaseCode:
		return StepText{Icon: "signal", Verb: "Send the database function", Name: a.FunctionID.Value}
	case pcf.ActionDeviceCode:
		return StepText{Icon: "signal", Verb: "Send the database function of this control"}
	case pcf.ActionButtonAlias:
		if a.Button.Target == nil {
			return textFor("link", "Press a missing button of", device)
		}
		if name := labelOf(a.Button.Target.Label); name != "" {
			return textOn("link", "Press", device, spell(name))
		}
		if p, ok := f.placeOf(idOf(a.Button.Target), idOf(a.Device.Target)); ok {
			return textOn("link", fmt.Sprintf("Press the button at %d, %d on", p.at.X, p.at.Y), device, label(f.title(p.panel)))
		}
		return textFor("link", "Press a button without a name of", device)
	case pcf.ActionJump:
		if a.Page.Target == nil {
			return textFor("jump", "Go to a missing page of", device)
		}
		return textOn("jump", "Go to page", device, spell(labelOf(a.Page.Target.Name)))
	case pcf.ActionKeyAlias:
		if a.Key() == nil {
			return textFor("link", "Press a missing key of", device)
		}
		return textOn("link", "Press the key", device, f.hardKey(a.Key()).Name)
	case pcf.ActionDelay:
		return waitText(int64(a.Delay.Value))
	case pcf.ActionBeep:
		return StepText{Icon: "beep", Verb: "Beep"}
	}
	return keptText(a)
}

// sizeNote says that an edit shows on other pages. It can be empty.
func (f *ng) sizeNote(control ID) string {
	word, n := f.kindWord(control), 0
	for _, p := range f.file.Pages {
		if slices.ContainsFunc(panel.PlacePage(p, f.area()), func(c panel.Control) bool { return control == idOf(c.Item) }) {
			n++
		}
	}
	if n > 1 {
		return fmt.Sprintf("This %s is on %d pages. A change shows on each of them.", word, n)
	}
	return ""
}

var itemWords = map[string]string{pcf.ItemButton: "button", pcf.ItemPanel: "panel", pcf.ItemStatus: "status field"}

func (f *ng) kindWord(control ID) string { return itemWords[control.record.(*pcf.Item).Kind] }

// statusWords says what a status field shows.
var statusWords = map[string]string{
	"TIMESTATUS": "Time", "DATESTATUS": "Date", "BATTERYLEVELSTATUS": "Battery level",
	"MODULENAMESTATUS": "Device name", "ACTIVITYNAMESTATUS": "Activity name", "WIFISTATUS": "Wi-Fi signal", "USBSTATUS": "USB connection",
	"PAGENUMBERSTATUS": "Page number", "ACTIONPLAYSTATUS": "Actions that play",
}

func (f *ng) facts(p Part) []Fact {
	var facts []Fact
	note := func(text string) { facts = append(facts, Fact{In: InFirst, Value: text}) }
	look := func(name, value string) { facts = append(facts, Fact{InLook, name, value, notYet}) }
	switch r := p.Record().record.(type) {
	case *pcf.Device:
		if why := f.file.CannotDelete(r); why != "" && f.locked == "" {
			note("You cannot delete this device, because " + why + ".")
		}
		s := r.Settings.Target
		if s == nil {
			break
		}
		if s.HasNetX() {
			note("This device sends by a NetX extender. Prontosaurus keeps its network name.")
		}
		for _, v := range []struct{ name, value string }{
			{"Device type", s.DeviceType.Value},
			{"Code set", s.CodeSet.Value},
			{"Brand", s.Brand.Value},
		} {
			facts = append(facts, Fact{InSending, v.name, cmp.Or(v.value, "None"), "Prontosaurus cannot change these values yet."})
		}
	case *pcf.Page:
		if why := f.file.CannotDelete(r); why != "" && f.locked == "" {
			note("You cannot delete this page, because " + why + ".")
		}
	case *pcf.Timer:
		if why := f.file.CannotDelete(r); why != "" && f.locked == "" {
			note("You cannot delete this timer, because " + why + ".")
		}
	case *pcf.Item:
		if why := f.file.CannotDelete(r); why != "" && f.locked == "" {
			note("You cannot copy or delete it, because " + why + ".")
		}
		if r.Status != "" {
			look("Shows", cmp.Or(statusWords[r.Status], "A status that Prontosaurus does not know"))
		}
		if r.NoFill {
			look("Background", "None. The page shows through.")
		}
		if r.SystemObject.Value != "" {
			look("System function", plainWords(r.SystemObject.Value))
		}
		// Else, the control has fields for these.
		fixed := f.locked != "" || f.states(p.Control) == nil
		if fixed {
			if font := r.Font.Value; font.Size > 0 {
				look("Font", font.Name+", "+count(font.Size, "point"))
			} else {
				look("Font", noFont)
			}
			if r.TextAlignment.Value != "" {
				look("Alignment", alignment(r.TextAlignment.Value))
			}
			look("Colours", pageColours(r.TextColor.Value, r.BGColor.Value))
		}
		if r.Kind == pcf.ItemButton {
			if fixed {
				look("Colours, pressed", pageColours(r.TextColorPressed.Value, r.BGColorPressed.Value))
			}
			break
		}
		// The first image of a panel has its own controls.
		if len(r.Bitmaps) == 0 && r.Kind != pcf.ItemPanel {
			look("Image", "None")
		}
		for n, image := range r.Bitmaps {
			if n == 0 && r.Kind == pcf.ItemPanel {
				continue
			}
			name := "Image"
			if len(r.Bitmaps) > 1 {
				name = fmt.Sprintf("Image %d", n+1)
			}
			look(name, pageImage(image))
		}
	}
	return facts
}

// plainWords returns a name of the file such as FirmKey4 as "Firm key 4".
func plainWords(name string) string {
	var b strings.Builder
	for i, r := range name {
		if i > 0 && (unicode.IsUpper(r) || unicode.IsDigit(r)) {
			b.WriteByte(' ')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return Capital(b.String())
}

// alignment returns a value of the file such as "CENTER TOP" as "Centre, top".
func alignment(value string) string {
	return Capital(strings.ReplaceAll(strings.ReplaceAll(strings.ToLower(value), "center", "centre"), " ", ", "))
}

func pageColours(text, background pcf.Color) string {
	return fmt.Sprintf("#%02x%02x%02x text on #%02x%02x%02x", text.R, text.G, text.B, background.R, background.G, background.B)
}

func pageImage(r pcf.Ref[pcf.Bitmap]) string {
	if r.Target == nil {
		return "None"
	}
	img, err := r.Target.Image()
	if err != nil {
		return "An image that Prontosaurus cannot read"
	}
	size := img.Bounds().Size()
	return fmt.Sprintf("%d × %d", size.X, size.Y)
}
