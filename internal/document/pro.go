package document

import (
	"archive/zip"
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"image"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
	"github.com/wimpysworld/Prontosaurus/internal/xcf"
)

// professional is a Pronto Professional file from version 5.0. An activity and a
// device there have the role of a device, and only an activity has pages. A
// firm key is a control on each page of its activity.
type professional struct {
	file     *xcf.File
	locked   string // Why the file cannot change, or empty.
	password bool
	shown    ID             // The page that images belongs to.
	images   panel.Pictures // What draw decoded.
}

// professionalComment finds each version, because package xcf explains why it
// cannot read one. Version 4.1 has the tables of a Pronto NG file.
var professionalComment = regexp.MustCompile(`^Type:(?:9300|9400|9600|9800|9001|TSW9500)\r?\nVersion:(\S*)`)

// isProfessional reports whether the data is a ZIP archive whose comment names a
// Professional remote and a version other than 4.1.
func isProfessional(data []byte) bool {
	if !isNG(data) {
		return false
	}
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return false // Package pcf says what is wrong with the archive.
	}
	match := professionalComment.FindStringSubmatch(r.Comment)
	return match != nil && match[1] != "004.001"
}

func openProfessional(data []byte, path string) (Configuration, error) {
	if err := needsXCF(path); err != nil {
		return Configuration{}, err
	}
	file, err := xcf.Decode(data)
	if err != nil {
		return Configuration{}, damaged(err)
	}
	f := &professional{file: file, locked: file.ReadOnly(), password: file.HasPassword()}
	return Configuration{format: f, path: path, diagnostics: file.Validate()}, nil
}

// HasPassword reports whether the file holds a Wi-Fi key or password in clear
// text. Nothing returns the value.
func (d *Document) HasPassword() bool {
	switch f := d.format.(type) {
	case *professional:
		return f.password
	case *ng: // Version 4.1.
		return f.file.HasPassword()
	}
	return false
}

func (f *professional) traits() Traits {
	return Traits{
		PanelWord: "page", OwnerWord: "activity", FrameWord: "panel",
		MaxSize: math.MaxInt16, MaxPlace: math.MaxInt16, PressedNeedsNormal: true, Scripts: true,
	}
}

func (f *professional) readOnly() string { return f.locked }

func (f *professional) validate() []ccf.Diagnostic { return f.file.Validate() }

func (f *professional) encode() ([]byte, error) {
	data, err := f.file.Encode()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", pcf.ErrEncode, err)
	}
	return data, nil
}

// full says why the file cannot hold the last edit, or returns nil.
func (f *professional) full() error {
	err := f.file.Full()
	var format *xcf.FormatError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &format):
		return errors.New(format.Reason)
	}
	return errors.New(strings.TrimPrefix(err.Error(), "xcf: "))
}

// checked takes back an edit that the file cannot hold.
func (f *professional) checked(undo changes) (changes, error) {
	if len(undo) == 0 {
		return nil, nil
	}
	if err := f.full(); err != nil {
		undo.back()
		return nil, err
	}
	return undo, nil
}

func (f *professional) rows() []Row {
	var out []Row
	add := func(r Row) {
		if len(out) < maxRows {
			out = append(out, r)
		}
	}
	add(Row{Kind: NodeHeading, Text: "Activities"})
	for _, a := range f.file.Activities {
		add(Row{Kind: NodeActivity, Text: label(a.Name.Value), Device: idOf(a)})
		for _, p := range a.Pages {
			add(Row{Kind: NodePanel, Text: label(p.Name.Value), Device: idOf(a), Panel: idOf(p), Hidden: p.Hidden})
		}
	}
	if len(f.file.Devices) > 0 {
		add(Row{Kind: NodeHeading, Text: "Devices"})
	}
	for _, d := range f.file.Devices {
		add(Row{Kind: NodeDevice, Text: label(f.name(idOf(d))), Device: idOf(d)})
	}
	if len(out) == maxRows {
		out = append(out, Row{Kind: NodeHeading, Text: tooLong})
	}
	return out
}

// activityOf returns the activity with a page, or nil.
func (f *professional) activityOf(p ID) *xcf.Activity {
	page, _ := p.record.(*xcf.Page)
	for _, a := range f.file.Activities {
		if slices.Contains(a.Pages, page) {
			return a
		}
	}
	return nil
}

// area returns the screen of an activity, or that of the remote for nil. The
// macros have no screen, and the vendor files name another remote there.
func (f *professional) area(a *xcf.Activity) image.Rectangle {
	if a == nil || a.Kind == "Macros" {
		a = &xcf.Activity{}
	}
	size := f.file.Screen(a)
	return image.Rect(0, 0, size.Width, size.Height)
}

func (f *professional) place(p ID) []panel.Control {
	a := f.activityOf(p)
	if a == nil {
		return nil
	}
	return panel.PlaceProfessional(a, p.record.(*xcf.Page), f.area(a))
}

func (f *professional) draw(p ID, controls []panel.Control, pressed func(i int) bool) *image.RGBA {
	if f.images == nil || f.shown != p {
		f.shown, f.images = p, panel.Pictures{}
	}
	a := f.activityOf(p)
	return panel.DrawProfessional(a, controls, pressed, f.images, f.area(a))
}

func (f *professional) outline() *panel.Outline {
	return panel.ProfessionalRemote(f.file.Type, f.area(f.activityOf(f.shown)).Size())
}

// name returns a description for a part whose name cannot change.
func (f *professional) name(record ID) string {
	switch r := record.record.(type) {
	case *xcf.Activity:
		return r.Name.Value
	case *xcf.Page:
		return r.Name.Value
	case *xcf.Key:
		return r.Label.Text.Value
	case *xcf.Device:
		text := strings.TrimSpace(r.Brand.Value + " " + r.Model.Value)
		return fileText(cmp.Or(text, r.DeviceType.Value))
	case *xcf.Item:
		switch r.Kind {
		case xcf.ItemGroup:
			return "Group"
		case xcf.ItemSystem:
			return statusWord(r.Status.Value)
		}
		return r.Label.Text.Value
	}
	return ""
}

// button returns the control itself also for a firm key, because that has actions.
func (f *professional) button(control ID) ID {
	switch r := control.record.(type) {
	case *xcf.Key:
		return control
	case *xcf.Item:
		if r.Kind == xcf.ItemButton {
			return control
		}
	}
	return ID{}
}

func (f *professional) bounds(control ID) (at, size image.Point) {
	var r image.Rectangle
	if i, ok := control.record.(*xcf.Item); ok {
		r = panel.ItemBounds(i)
	} else if l := lookIn(control); l != nil {
		return image.Point(l.Position.Value), image.Pt(l.Size.Value.Width, l.Size.Value.Height)
	}
	return r.Min, r.Size()
}

// put moves each item of a group by the same amount.
func (f *professional) put(control ID, at, size image.Point) changes {
	if i, ok := control.record.(*xcf.Item); ok && i.Kind == xcf.ItemGroup {
		var undo changes
		old, _ := f.bounds(control)
		for _, c := range i.Items {
			from, size := f.bounds(idOf(c))
			to := limit(from.Add(at).Sub(old), math.MinInt16, math.MaxInt16)
			undo = append(undo, f.put(idOf(c), to, size)...)
		}
		return undo
	}
	l := lookIn(control)
	undo := changes{keep(&l.Position), keep(&l.Size)}
	l.Position.Value, l.Size.Value = xcf.Point(at), xcf.Size{Width: size.X, Height: size.Y}
	return undo
}

func isGroup(control ID) bool {
	i, ok := control.record.(*xcf.Item)
	return ok && i.Kind == xcf.ItemGroup
}

func (f *professional) sizeFixed(control ID) bool { return isGroup(control) }

func (f *professional) imageSized(control ID) bool { return isGroup(control) }

func (f *professional) placeOf(ID, ID) (place, bool) { return place{}, false } // No action names a button.

func (f *professional) kindWord(control ID) string {
	i, ok := control.record.(*xcf.Item)
	if !ok {
		return "firm key"
	}
	return map[string]string{
		xcf.ItemButton: "button", xcf.ItemPanel: "panel", xcf.ItemSystem: "status field", xcf.ItemGroup: "group",
	}[i.Kind]
}

func (f *professional) sizeNote(control ID) string {
	k, _ := control.record.(*xcf.Key)
	for _, a := range f.file.Activities {
		if len(a.Pages) > 1 && k != nil && slices.Contains(a.Keys, k) {
			return fmt.Sprintf("This firm key is on %d pages. A change shows on each of them.", len(a.Pages))
		}
	}
	return ""
}

// professionalKeys holds the names of the hard keys by their number. The remotes
// do not have all of them. Their files also hold the numbers 1 and 22, which no
// remote has.
var professionalKeys = map[int]string{
	2: "Page up", 3: "Page down", 4: "Firm key 1", 5: "Firm key 2", 6: "Firm key 3", 7: "Firm key 4", 30: "Firm key 5",
	8: "Volume up", 9: "Volume down", 10: "Channel up", 11: "Channel down",
	12: "Cursor up", 13: "Cursor down", 14: "Cursor left", 15: "Cursor right", 16: "OK", 17: "Mute", 25: "Home",
	31: "Menu", 32: "Guide", 33: "Power", 34: "Info", 35: "Back", 998: "Rotary clockwise", 999: "Rotary anticlockwise",
}

func hardKeysOf(device ID) []*xcf.Key {
	var keys []*xcf.Key
	if a, ok := device.record.(*xcf.Activity); ok {
		for _, k := range a.Keys {
			if k.Kind == xcf.KeyHard && k.KeyID.Value != 1 && k.KeyID.Value != 22 {
				keys = append(keys, k)
			}
		}
	}
	return keys
}

// firmKey returns the record with the look of a firm key, or nil.
func firmKey(a *xcf.Activity, number int) *xcf.Key {
	for _, k := range a.Keys {
		if k.Kind == xcf.KeyFirm && k.KeyID.Value == number {
			return k
		}
	}
	return nil
}

func (f *professional) hardKeys(device ID) []HardKey {
	var keys []HardKey
	for i, k := range hardKeysOf(device) {
		number := k.KeyID.Value
		key := HardKey{
			ID: number, List: i + 1, Actions: len(k.Actions),
			Name: professionalKeyName(k),
		}
		if firm := firmKey(device.record.(*xcf.Activity), number); firm != nil {
			key.stored, key.Nameable = firm.Label.Text.Value, true
			key.Label = f.title(idOf(firm))
		}
		keys = append(keys, key)
	}
	return keys
}

func (f *professional) keyList(device ID, object any) int {
	k, _ := object.(*xcf.Key)
	return slices.Index(hardKeysOf(device), k) + 1
}

func (f *professional) hasSystemFunction(ID, int) bool { return false }

func (f *professional) facts(p Part) []Fact {
	var facts []Fact
	add := func(in Group, name, value, why string) {
		if value != "" {
			facts = append(facts, Fact{in, name, fileText(value), why})
		}
	}
	note := func(text, why string) {
		if why != "" && f.locked == "" {
			add(InFirst, "", text+", because "+why+".", "")
		}
	}
	record := p.Record().record
	switch r := record.(type) {
	case nil:
		add(InFirst, "Version", f.file.Version, notYet)
	case *xcf.Activity:
		add(InFirst, "Kind", plainWords(r.Kind), notYet)
		note("You cannot delete this activity", f.file.CannotDelete(r))
		note("You cannot change the layout of its pages", f.file.CannotArrange(r))
		var libraries []string
		for _, l := range r.Libraries {
			libraries = append(libraries, l.FileName.Value)
		}
		add(InFirst, "Libraries", strings.Join(libraries, "\n"), noScripts)
		add(InFirst, "Script", scriptText(r.Script), noScripts)
	case *xcf.Page:
		add(InFirst, "Kind", plainWords(r.Kind), notYet)
		note("You cannot delete this page", f.file.CannotDelete(r))
		add(InFirst, "Script", scriptText(r.Script), noScripts)
		if ms := r.RepeatInterval.Value; ms > 0 {
			add(InFirst, "Repeat", "Every "+strings.TrimPrefix(waitText(int64(ms)).Verb, "Wait "), notYet)
		}
	case *xcf.Key:
		f.lookFacts(&r.Look, add)
	case *xcf.Item:
		if r.Kind == xcf.ItemSystem {
			add(InLook, "Shows", statusWord(r.Status.Value), notYet)
			for n, i := range r.Images {
				add(InLook, fmt.Sprintf("Image %d", n+1), f.pictureText(i.Target), notYet)
			}
		}
		if why := f.file.CannotDelete(r); why != "" {
			note("You cannot copy or delete it", why)
		} else {
			note("You cannot copy it", f.file.CannotCopy(r))
		}
		if r.Linked.Value {
			add(InFirst, "Linked key", linkedKey(r.LinkedKey.Value), notYet)
		}
		add(InFirst, "Script", scriptText(r.Script), noScripts)
		if r.Kind != xcf.ItemGroup {
			f.lookFacts(&r.Look, add)
		}
	case *xcf.Device:
		add(InSending, "Kind", map[string]string{"IR": "Infrared", "RS": "Serial"}[r.ControlType.Value], notYet)
		add(InSending, "Functions", strconv.Itoa(len(r.Functions)), notYet)
	}
	return facts
}

func (f *professional) lookFacts(l *xcf.Look, add func(in Group, name, value, why string)) {
	add(InLook, "Font style", l.Label.FontStyle.Value, notYet)
	if l.Label.UsesSymbol.Value {
		add(InLook, "Symbol", "The remote shows a symbol in place of the label.", notYet)
	}
	if l.Transparent {
		add(InLook, "Background", "None. The page shows through.", notYet)
	}
}

// keyFacts returns what only this format knows about a hard key.
func (f *professional) keyFacts(device ID, list int) []Fact {
	text := scriptText(hardKeysOf(device)[list-1].Script)
	if text == "" {
		return nil
	}
	return []Fact{{InFirst, "Script", text, noScripts}}
}

const noScripts = "View › Script shows it and changes it."

// scriptText describes a script. Its text can hold a password, so it does not show.
func scriptText(s xcf.Script) string {
	if s.Body.Value == "" {
		if s.Plain {
			return "One that Prontosaurus cannot read"
		}
		return ""
	}
	return count(len(strings.Split(strings.TrimRight(s.Body.Value, "\r\n"), "\n")), "line")
}

// statusWord says what a system item shows.
func statusWord(status string) string {
	return cmp.Or(map[string]string{
		"ActionPlayStatus": "Actions that play", "PageNrStatus": "Page number", "WifiStatus": "Wi-Fi signal",
		"UsbStatus": "USB connection",
	}[status], plainWords(strings.TrimSuffix(status, "Status")), "System item")
}

func linkedKey(name string) string {
	if name == "Home_RC54Exit" {
		return "Home"
	}
	return cmp.Or(plainWords(name), "Unknown")
}

func (f *professional) radio(device ID) (Radio, bool) {
	d, ok := device.record.(*xcf.Device)
	if !ok {
		return Radio{}, false
	}
	r := Radio{Extenders: []string{"No extender"}, Channel: -1}
	for i, x := range f.file.Extenders {
		r.Extenders = append(r.Extenders, label(fileText(cmp.Or(x.Name.Value, x.Model.Value))))
		if x == d.Extender.Target {
			r.Extender = i + 1
		}
	}
	if d.Extender.ID != "" && d.Extender.Target == nil {
		r.Extender = unknown(&r.Extenders, fileText(d.Extender.ID))
	}
	return r, true
}

func (f *professional) setRadioExtender(device ID, index int) changes {
	d := device.record.(*xcf.Device)
	undo := changes{keep(&d.Extender)}
	d.Extender = xcf.Ref[xcf.Extender]{}
	if index > 0 {
		d.Extender.Target = f.file.Extenders[index-1]
	}
	undo, _ = f.checked(undo)
	return undo
}

func (f *professional) setChannel(int) changes { return nil }

const (
	systemActions = "Use the actions of the system activity"
	ownActions    = "This key has its own actions."
)

// partFields returns the settings of a device or of a hard key.
func (f *professional) partFields(device ID, list int) []Field {
	if d, ok := device.record.(*xcf.Device); ok {
		return f.deviceFields(d)
	}
	if list < 1 {
		return nil
	}
	k := hardKeysOf(device)[list-1]
	field := Field{
		Label: systemActions, Kind: FieldSwitch, Value: FieldValue{On: !k.NoPunchThrough},
		Sentences: [2]string{ownActions, "This key uses the actions of the system activity."},
	}
	field.set = func(FieldValue) (changes, error) { return f.checked(f.file.SwitchKey(k)) }
	if why := f.file.CannotSwitch(k); why != "" {
		field = field.fixed("You cannot change this, because " + why + ".")
	}
	return []Field{field}
}

func (f *professional) deviceFields(d *xcf.Device) []Field {
	var fields []Field
	for _, v := range []struct {
		name  string
		value *xcf.Value[string]
	}{{"Brand", &d.Brand}, {"Device type", &d.DeviceType}, {"Model", &d.Model}} {
		fields = append(fields, Field{
			Label: v.name, Value: FieldValue{Text: v.value.Value},
			set: func(to FieldValue) (changes, error) { return f.checked(replace(&v.value.Value, to.Text)) },
		})
	}
	if d.Element.Child("ExtenderPort") == nil {
		return fields
	}
	const name = "Port"
	lowest, highest := d.Ports()
	if d.Port < lowest || d.Port > highest {
		port := unknownField(name, FieldChoice, strconv.Itoa(d.Port))
		port.In = InSending
		return append(fields, port)
	}
	port := Field{Label: name, In: InSending, Kind: FieldChoice, Value: FieldValue{Chosen: d.Port - lowest}}
	for n := lowest; n <= highest; n++ {
		port.Options = append(port.Options, strconv.Itoa(n))
	}
	port.set = func(to FieldValue) (changes, error) { return f.checked(replace(&d.Port, lowest+to.Chosen)) }
	return append(fields, port)
}

func (f *professional) timerFields(ID) []Field { return nil }

func (f *professional) systemFields() []Field { return nil }

func (f *professional) cannotAddTimer(Part) string { return "A Professional file has no timers." }

func (f *professional) addTimer(time.Time, Part) (ID, changes, error) {
	return ID{}, nil, errors.ErrUnsupported
}

var errProfessionalCode = errors.New("Prontosaurus cannot read or write the codes of a Professional file yet") //nolint:staticcheck // It starts with a name.

func (f *professional) addCodes(ID, []namedCode) (Part, changes, error) {
	return Part{}, nil, errProfessionalCode
}
