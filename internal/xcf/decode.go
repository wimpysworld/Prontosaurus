package xcf

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/archive"
	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

var types = []string{"9300", "9400", "9600", "9800", "TSW9500"}

// decoder keeps the first error and ignores later ones.
type decoder struct {
	err  error
	file *File

	images     map[string]*Image
	extenders  map[string]*Extender
	devices    map[string]*Device
	activities map[string]*Activity
	functions  map[*Device]map[string]*Function
	pages      map[*Activity]map[string]*Page
	records    int
}

// maxRecords limits the memory for a small archive that expands to very many
// records. The largest real file has about 6,000.
const maxRecords = 100_000

// more counts a record. It returns false when the file has an error, so that the
// decoder makes no more records.
func (d *decoder) more(e *Element) bool {
	if d.records++; d.records > maxRecords {
		d.fail(e, fmt.Sprintf("the file has more than %d records", maxRecords))
	}
	return d.err == nil
}

// fail must not get text of the file.
func (d *decoder) fail(e *Element, reason string) {
	if d.err == nil {
		d.err = &FormatError{Offset: e.Offset, Element: e.Name, Reason: reason}
	}
}

// Decode reads a configuration. It accepts references, images and libraries that
// are missing, and File.Validate reports them.
func Decode(data []byte) (*File, error) {
	data = bytes.Clone(data)
	comment, members, err := archive.Read(data)
	if err != nil {
		return nil, fmt.Errorf("xcf: %w", err)
	}
	f := &File{Comment: comment, Archive: data, Members: members, stored: members}
	if f.Type, f.Version, err = parseComment(comment); err != nil {
		return nil, err
	}
	source := members[archive.XMLName]
	if source == nil {
		return nil, fmt.Errorf("%w: xcf: the archive has no ConfigEdit.xml", ccf.ErrOtherFile)
	}
	if source.Err != nil {
		return nil, fmt.Errorf("xcf: ConfigEdit.xml is damaged: %w", source.Err)
	}
	f.XML = source.Data
	if err := f.read(); err != nil {
		return nil, err
	}
	return f, nil
}

// read fills the records from the XML and the members.
func (f *File) read() (err error) {
	f.source = slices.Clip(f.XML)
	if f.Root, err = parseXML(f.XML); err != nil {
		return err
	}
	d := &decoder{file: f, functions: map[*Device]map[string]*Function{}, pages: map[*Activity]map[string]*Page{}}
	d.root(f)
	if d.err != nil {
		return fmt.Errorf("xcf: %w", d.err)
	}
	return nil
}

// parseComment returns the type and the version, such as "6.1".
func parseComment(comment string) (string, string, error) {
	fields := map[string]string{}
	for line := range strings.Lines(comment) {
		name, value, _ := strings.Cut(strings.TrimRight(line, "\r\n"), ":")
		if name == "Comments" { // The free text after it can hold any line.
			break
		}
		fields[name] = value
	}
	model := fields["Type"]
	known := slices.Contains(types, model)
	if !known && model != "9001" {
		return "", "", fmt.Errorf("%w: xcf: the archive comment does not name a Pronto Professional remote", ccf.ErrOtherFile)
	}
	major, minor, _ := strings.Cut(fields["Version"], ".")
	high, err := strconv.ParseUint(major, 10, 16)
	low, minorErr := strconv.ParseUint(minor, 10, 16)
	if err != nil || minorErr != nil {
		return "", "", fmt.Errorf("%w: xcf: type %s without a version number", ccf.ErrUnsupported, model)
	}
	version := fmt.Sprintf("%d.%d", high, low)
	if known && slices.Contains([]string{"5.0", "6.0", "6.1"}, version) {
		return model, version, nil
	}
	return "", "", fmt.Errorf("%w: xcf: type %s, version %s", ccf.ErrUnsupported, model, version)
}

// parseXML returns no text of the file in an error. The errors of encoding/xml
// quote the text after a bad "&", which can be a password.
func parseXML(data []byte) (*Element, error) {
	root, err := archive.ParseXML(data)
	var syntax *xml.SyntaxError
	var format *FormatError
	switch {
	case err == nil:
		return root, nil
	case errors.As(err, &syntax):
		// A script of the vendor editor can hold such a character.
		if strings.HasPrefix(syntax.Msg, "illegal character code") {
			return nil, fmt.Errorf("xcf: ConfigEdit.xml has a character that XML does not permit, such as a control character, at line %d", syntax.Line)
		}
		return nil, fmt.Errorf("xcf: ConfigEdit.xml is not correct XML at line %d", syntax.Line)
	case errors.As(err, &format):
		return nil, fmt.Errorf("xcf: %w", &FormatError{Offset: format.Offset, Element: "document", Reason: format.Reason})
	}
	return nil, errors.New("xcf: ConfigEdit.xml cannot be read as XML")
}

func (d *decoder) root(f *File) {
	if f.Root.Name != "ConfigurationFile" {
		d.fail(f.Root, "the root element must be ConfigurationFile")
		return
	}
	// A record can refer to a later one, so all of them exist before the links.
	f.Images, d.images = readTable[Image](d, f.Root, "Images", "Image")
	f.Extenders, d.extenders = readTable[Extender](d, f.Root, "Extenders", "Extender")
	f.Devices, d.devices = readTable[Device](d, f.Root, "Devices", "Device")
	f.Activities, d.activities = readTable[Activity](d, f.Root, "Activities", "Activity")
	for _, v := range f.Devices {
		v.Functions, d.functions[v] = readTable[Function](d, v.Element, "Functions", "Function")
	}
	for _, a := range f.Activities {
		a.Pages, d.pages[a] = readTable[Page](d, a.Element, "Pages", "Page")
	}

	for _, i := range f.Images {
		i.FileName = value(d, i.Element, "FileName", parseText)
		name := strings.ReplaceAll(strings.TrimPrefix(i.FileName.Value, `.\`), `\`, "/")
		i.Member = f.Members[archive.Key(name)]
	}
	for _, x := range f.Extenders {
		x.Model = value(d, x.Element, "Model", parseText)
		x.ExtenderID = value(d, x.Element, "ExtenderID", strconv.Atoi)
		x.Name = value(d, x.Element, "Name", parseText)
	}
	for _, v := range f.Devices {
		d.device(v)
	}
	for _, a := range f.Activities {
		d.activity(a)
	}
}

// children returns the elements with a name in each list with another name.
func children(parent *Element, list, name string) []*Element {
	var found []*Element
	for _, l := range parent.Children {
		if l.Name != list {
			continue
		}
		for _, e := range l.Children {
			if e.Name == name {
				found = append(found, e)
			}
		}
	}
	return found
}

// readTable returns the records of a list in file order and by id.
func readTable[T any, P recorder[T]](d *decoder, parent *Element, list, name string) ([]*T, map[string]*T) {
	var records []*T
	byID := map[string]*T{}
	for _, e := range children(parent, list, name) {
		id := e.Attr("Id")
		if _, err := strconv.ParseUint(id, 10, 31); err != nil {
			d.fail(e, "its id is not a decimal number")
		}
		if byID[id] != nil {
			d.fail(e, "another record has the same id")
		}
		if !d.more(e) {
			return nil, nil
		}
		r := new(T)
		*P(r).base() = newRecord(e)
		records = append(records, r)
		byID[id] = r
	}
	return records, byID
}

func newRecord(e *Element) Record { return Record{ID: e.Attr("Id"), Element: e} }

// ref returns a reference without a target for a nil table.
func ref[T any](parent *Element, name string, table map[string]*T) Ref[T] {
	e := parent.Child(name)
	if e == nil {
		return Ref[T]{}
	}
	return refTo(e, table)
}

func refTo[T any](e *Element, table map[string]*T) Ref[T] {
	id := strings.TrimSpace(e.Text)
	return Ref[T]{ID: id, Element: e, Target: table[id]}
}

func value[T any](d *decoder, parent *Element, name string, parse func(string) (T, error)) Value[T] {
	e := parent.Child(name)
	if e == nil {
		return Value[T]{}
	}
	v, err := parse(e.Text)
	if err != nil {
		d.fail(e, "its value cannot be read")
	}
	return Value[T]{e.Content, v}
}

var errValue = errors.New("bad value")

func parseText(s string) (string, error) { return s, nil }

func parseNumbers(s string, count, lowest, highest int) ([]int, error) {
	fields := strings.Fields(s)
	numbers := make([]int, count)
	if len(fields) != count {
		return numbers, errValue
	}
	for i, field := range fields {
		n, err := strconv.Atoi(field)
		if err != nil || n < lowest || n > highest {
			return numbers, errValue
		}
		numbers[i] = n
	}
	return numbers, nil
}

func parsePoint(s string) (Point, error) {
	n, err := parseNumbers(s, 2, -0x8000, 0x7fff)
	return Point{n[0], n[1]}, err
}

func parseSize(s string) (Size, error) {
	n, err := parseNumbers(s, 2, 0, 0x7fff)
	return Size{n[0], n[1]}, err
}

func parseColor(s string) (Color, error) {
	fields := strings.Fields(s)
	if len(fields) != 3 {
		return Color{}, errValue
	}
	var c Color
	for i, channel := range []*uint8{&c.R, &c.G, &c.B} {
		n, err := strconv.ParseUint(fields[i], 10, 8)
		if err != nil {
			return Color{}, errValue
		}
		*channel = uint8(n)
	}
	return c, nil
}

// kind returns the first child with one of the names, or nil.
func kind(e *Element, names ...string) *Element {
	for _, c := range e.Children {
		if slices.Contains(names, c.Name) {
			return c
		}
	}
	return nil
}

func (d *decoder) device(v *Device) {
	v.ControlType = value(d, v.Element, "ControlType", parseText)
	v.Brand = value(d, v.Element, "Brand", parseText)
	v.DeviceType = value(d, v.Element, "DeviceType", parseText)
	v.Model = value(d, v.Element, "Model", parseText)
	v.Extender = ref(v.Element, "ExtenderId", d.extenders)
	if port := v.Element.Child("ExtenderPort"); port != nil {
		v.Port, _ = strconv.Atoi(port.Attr("Number"))
	}
	for _, f := range v.Functions {
		f.Name = value(d, f.Element, "Name", parseText)
		if e := f.Element.Child("Ir"); e != nil {
			f.Code = value(d, e, "IrCode", parseText)
			f.Protected = e.Child("Protected") != nil
		}
		if e := f.Element.Child("Serial"); e != nil {
			f.Command = value(d, e, "Command", parseText)
			f.CommandType = value(d, e, "CommandType", parseText)
		}
	}
}

func (d *decoder) activity(a *Activity) {
	if e := kind(a.Element, "Normal", "Home", "System", "Macros", "EscientServer", "LutronLighting"); e != nil {
		a.Kind = e.Name
		a.Extender = ref(e, "ExtenderId", d.extenders)
	}
	a.Name = value(d, a.Element, "Name", parseText)
	a.ProntoType = value(d, a.Element, "ProntoType", parseText)
	a.Background = ref(a.Element, "BackgroundImageId", d.images)
	a.Script = d.script(a.Element)
	for _, e := range children(a.Element, "Includes", "Script") {
		l := &Library{Record: newRecord(e), FileName: value(d, e, "FileName", parseText)}
		l.Member = d.file.Members[archive.Key("Libraries/"+l.FileName.Value)]
		a.Libraries = append(a.Libraries, l)
	}
	a.ListID, a.Actions = d.actions(a.Element)
	for _, p := range a.Pages {
		d.page(p)
	}
	for _, e := range children(a.Element, "Keys", "Key") {
		if d.more(e) {
			a.Keys = append(a.Keys, d.key(e))
		}
	}
}

func (d *decoder) script(parent *Element) Script {
	s := Script{Name: value(d, parent, "ScriptName", parseText)}
	found := false
	for _, e := range parent.Children {
		switch {
		case e.Name != "Script":
		case found:
			s.Repeated = true
		default:
			content := d.file.source[e.Content.Offset:][:e.Content.Length]
			text, ok := readScript(content)
			if !ok {
				text = readPlain(content)
			}
			s.Body, s.Plain, found = Value[string]{e.Content, text}, !ok, true
		}
	}
	return s
}

func (d *decoder) page(p *Page) {
	if e := kind(p.Element, "Normal", "Home", "System", "Macro", "EscientServer", "LutronLighting", "Overlay"); e != nil {
		p.Kind = e.Name
	}
	p.Name = value(d, p.Element, "Name", parseText)
	p.Hidden = p.Element.Child("Hidden") != nil
	p.Script = d.script(p.Element)
	p.RepeatInterval = value(d, p.Element, "ScriptRepeatInterval", strconv.Atoi)
	for _, e := range children(p.Element, "Items", "Item") {
		if d.more(e) {
			p.Items = append(p.Items, d.item(e))
		}
	}
}

// item recurses for the items of a group. ParseXML limits the depth.
func (d *decoder) item(record *Element) *Item {
	i := &Item{Record: newRecord(record)}
	e := kind(record, ItemButton, ItemPanel, ItemSystem, ItemGroup)
	if e == nil {
		return i
	}
	i.Kind = e.Name
	i.Look = d.look(e)
	i.Status = value(d, e, "Type", parseText)
	i.DefaultImage = ref(e, "DefaultImageId", d.images)
	i.Script = d.script(e)
	i.ListID, i.Actions = d.actions(e)
	i.Linked = value(d, e, "HardKeyLinkEnabled", strconv.ParseBool)
	i.LinkedKey = value(d, e, "KeyId", parseText)
	for _, c := range e.Children {
		if c.Name == "Item" && d.more(c) {
			i.Items = append(i.Items, d.item(c))
		}
	}
	return i
}

func (d *decoder) key(record *Element) *Key {
	k := &Key{Record: newRecord(record), KeyID: value(d, record, "KeyID", strconv.Atoi)}
	k.NoPunchThrough = record.Child("NoPunchThrough") != nil
	if e := kind(record, KeyFirm, KeyHard); e != nil {
		k.Kind = e.Name
		k.Look = d.look(e)
		k.Script = d.script(e)
		k.ListID, k.Actions = d.actions(e)
	}
	return k
}

func (d *decoder) look(e *Element) Look {
	l := Look{
		Position:          value(d, e, "Position", parsePoint),
		Size:              value(d, e, "Dimension", parseSize),
		Background:        value(d, e, "BackgroundColor", parseColor),
		BackgroundPressed: value(d, e, "BackgroundColorPressed", parseColor),
		Transparent:       e.Child("Transparent") != nil,
		Pressed:           ref(e, "ImagePressedId", d.images),
	}
	for _, c := range e.Children {
		if c.Name == "ImageId" {
			l.Images = append(l.Images, refTo(c, d.images))
		}
	}
	label := e.Child("Label")
	if label == nil {
		return l
	}
	l.Label = Label{
		Text:       value(d, label, "Text", parseText),
		UsesSymbol: value(d, label, "UsesSymbol", strconv.ParseBool),
		Symbol:     value(d, label, "Symbol", parseText),
		Color:      value(d, label, "TextColor", parseColor),
		Alignment:  value(d, label, "TextAlignment", parseText),
	}
	if font := label.Child("Font"); font != nil {
		l.Label.FontName = value(d, font, "FontName", parseText)
		l.Label.FontSize = value(d, font, "FontSize", strconv.Atoi)
		if style := font.Child("FontStyle"); style != nil {
			var names []string
			for _, c := range style.Children {
				names = append(names, c.Name)
			}
			l.Label.FontStyle = Value[string]{style.Content, strings.Join(names, " ")}
		}
	}
	return l
}

// actions also returns the id of the list.
func (d *decoder) actions(parent *Element) (string, []*Action) {
	list := parent.Child("ActionList")
	if list == nil {
		return "", nil
	}
	var actions []*Action
	for _, e := range list.Children {
		if d.more(e) {
			actions = append(actions, d.action(e))
		}
	}
	return list.Attr("Id"), actions
}

func (d *decoder) action(e *Element) *Action {
	a := &Action{Record: newRecord(e), Kind: e.Name}
	switch e.Name {
	case ActionFunction:
		a.Device = ref(e, "DeviceId", d.devices)
		a.Function = ref(e, "FunctionId", d.functions[a.Device.Target])
		a.LastFunction = value(d, e, "LastValidFunctionName", parseText)
	case ActionJump:
		for _, c := range e.Children {
			if strings.HasSuffix(c.Name, "Jump") {
				a.Jump = c.Name
			}
		}
		a.Activity = ref(e, "ActivityId", d.activities)
		a.Page = ref(e, "PageId", d.pages[a.Activity.Target])
		a.OverlayMode = value(d, e, "OverlayDisplayMode", parseText)
		a.TransitionMode = value(d, e, "TransitionMode", parseText)
	case ActionChannelMacro:
		a.Channel = value(d, e, "Channel", parseText)
		a.Device = ref(e, "DeviceId", d.devices)
		a.Start = d.within(e, "Start")
		a.End = d.within(e, "End")
		a.Delay = value(d, e, "Delay", strconv.Atoi)
		if delay := e.Child("Delay"); delay != nil {
			a.delayID = delay.Attr("Id")
		}
	case ActionRelay:
		a.Extender = ref(e, "ExtenderId", d.extenders)
		if port := e.Child("ExtenderPort"); port != nil {
			var err error
			if a.Port, err = strconv.Atoi(port.Attr("Number")); err != nil {
				d.fail(port, "its number cannot be read")
			}
		}
		a.Command = value(d, e, "Command", parseText)
	case ActionDelay:
		n, err := strconv.Atoi(e.Text)
		if err != nil {
			d.fail(e, "its value cannot be read")
		}
		a.Delay = Value[int]{e.Content, n}
	case ActionSound:
		a.Sound = value(d, e, "FileName", parseText)
	default:
		a.Kind = ""
	}
	return a
}

// within returns the function in the Start or the End of a channel macro.
func (d *decoder) within(e *Element, name string) *Action {
	if list := e.Child(name); list != nil {
		if f := list.Child(ActionFunction); f != nil {
			return d.action(f)
		}
	}
	return nil
}
