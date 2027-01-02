package pcf

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/archive"
	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// maxFrames is the limit for frames inside frames. Real files have none.
const maxFrames = 32

// wrappers holds the extra element that version 001.000 has around a value.
var wrappers = map[string]string{
	"Position": "PosXPosY", "Dimension": "WidthHeight",
	"TextColor": "RGB", "BGColor": "RGB", "TextColorPressed": "RGB", "BGColorPressed": "RGB",
	"Font": "NameSize", "TextAlignment": "HorizontalVerticalAlignment",
}

// decoder keeps the first error and ignores later ones.
type decoder struct {
	err     error
	variant Variant
	records int

	bitmaps  map[int]*Bitmap
	settings map[int]*Settings
	actions  map[int]*Action
	lists    map[int]*ActionList
	strings  map[int]*String
	items    map[int]*Item
	keys     map[int]*Key
	pages    map[int]*Page
	devices  map[int]*Device
	timers   map[int]*Timer
}

func (d *decoder) fail(e *Element, format string, args ...any) {
	if d.err == nil {
		d.err = &FormatError{Offset: e.Offset, Element: e.Name, Reason: fmt.Sprintf(format, args...)}
	}
}

// prefixed names the format in an error of package archive.
func prefixed(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("pcf: %w", err)
}

// Decode reads a configuration. It accepts references and images that are
// missing, and File.Validate reports them.
func Decode(data []byte) (*File, error) {
	data = bytes.Clone(data)
	comment, members, err := archive.Read(data)
	if err != nil {
		return nil, prefixed(err)
	}
	variant, err := parseComment(comment)
	if err != nil {
		return nil, err
	}
	source := members[archive.XMLName]
	if source == nil {
		return nil, fmt.Errorf("%w: pcf: the archive has no ConfigEdit.xml", ccf.ErrOtherFile)
	}
	if source.Err != nil {
		return nil, fmt.Errorf("pcf: ConfigEdit.xml is damaged: %w", source.Err)
	}
	root, err := parseXML(source.Data, variant)
	if err == nil && bytes.HasPrefix(source.Data, []byte("\ufeff")) { // No real file has a byte order mark.
		err = &FormatError{Element: "document", Reason: "it must have one root element and no other text"}
	}
	if syntax := (*xml.SyntaxError)(nil); variant.Family() == IPronto && errors.As(err, &syntax) {
		// The message of the parser can quote a network name.
		err = fmt.Errorf("ConfigEdit.xml: line %d is not correct XML", syntax.Line)
	}
	if err != nil {
		return nil, prefixed(err)
	}
	f := &File{Variant: variant, Comment: comment, Archive: data, XML: source.Data, Root: root, members: members}
	for _, m := range members {
		if m.Err != nil {
			f.damaged = append(f.damaged, m)
		}
	}
	d := &decoder{variant: variant}
	if f.neo() {
		d.neoFile(f, members)
	} else {
		d.file(f, members)
	}
	if d.err != nil {
		return nil, prefixed(d.err)
	}
	f.findForeign(f.Root)
	f.images = f.Bitmaps
	return f, f.addParts()
}

func (f *File) findForeign(e *Element) {
	if !e.Known {
		if id, err := strconv.ParseUint(e.Attr("id"), 10, 31); err == nil {
			f.foreign = append(f.foreign, int(id)) // #nosec G115 -- ParseUint limits it to 31 bits.
		}
	}
	for _, c := range e.Children {
		f.findForeign(c)
	}
}

func (d *decoder) file(f *File, members map[string]*Member) {
	if f.Root.Name != "ConfigurationFile" {
		d.fail(f.Root, "the root element must be ConfigurationFile")
		return
	}
	// A record can refer to a later one, so all of them exist before the links.
	f.Bitmaps, d.bitmaps = readTable[Bitmap](d, f.Root, "Bitmaps", "BITMAP")
	f.Settings, d.settings = readTable[Settings](d, f.Root, "ModuleExtDatas", "MODULEEXTDATA")
	f.Actions, d.actions = readTable[Action](d, f.Root, "Actions", "ACTION")
	f.ActionLists, d.lists = readTable[ActionList](d, f.Root, "ActionLists", "ACTIONLIST")
	f.Strings, d.strings = readTable[String](d, f.Root, "Strings", "STRING")
	f.Items, d.items = readTable[Item](d, f.Root, "Items", "ITEM")
	f.Keys, d.keys = readTable[Key](d, f.Root, "Keys", "KEY")
	f.Pages, d.pages = readTable[Page](d, f.Root, "Pages", "PAGE")
	f.Devices, d.devices = readTable[Device](d, f.Root, "Modules", "MODULE")
	f.Timers, d.timers = readTable[Timer](d, f.Root, "UserTimers", "USERTIMER")

	for _, b := range f.Bitmaps {
		d.bitmap(b, members)
	}
	for _, s := range f.Settings {
		d.setting(s)
	}
	for _, a := range f.Actions {
		d.action(a)
	}
	for _, l := range f.ActionLists {
		l.Actions = refs(d, l.Element, "Action", d.actions)
	}
	for _, s := range f.Strings {
		d.string(s)
	}
	for _, i := range f.Items {
		d.item(i)
	}
	for _, k := range f.Keys {
		d.key(k)
	}
	for _, p := range f.Pages {
		p.Name = ref(d, p.Element, "Name", d.strings)
		p.Hidden = value(d, p.Element, "Hidden", strconv.ParseBool)
		p.Items = refs(d, p.Element, "Item", d.items)
		p.Next = ref(d, p.Element, "Next", d.pages)
	}
	for _, m := range f.Devices {
		m.Name = ref(d, m.Element, "Name", d.strings)
		m.Hidden = value(d, m.Element, "Hidden", strconv.ParseBool)
		m.FirstPage = ref(d, m.Element, "FirstPage", d.pages)
		m.Next = ref(d, m.Element, "Next", d.devices)
		m.Settings = ref(d, m.Element, "ModuleExtData", d.settings)
		m.ActionList = ref(d, m.Element, "ActionList", d.lists)
		m.Keys = refs(d, m.Element, "Key", d.keys)
	}
	for _, t := range f.Timers {
		d.timer(t)
	}
	d.roots(f)
	d.pro41Extenders(f)
	f.readScripts()
	d.checkCycles(f)
}

// maxRecords limits the memory for a small archive that expands to very many
// records. The largest real file has about 31,000.
const maxRecords = 100_000

// readTable returns the records of a table in file order and by id.
func readTable[T any, P interface {
	*T
	base() *Record
}](d *decoder, root *Element, table, record string) ([]*T, map[int]*T) {
	var list []*T
	byID := map[int]*T{}
	for _, t := range root.Children {
		if t.Name != table {
			continue
		}
		for _, e := range t.Children {
			if e.Name != record {
				continue
			}
			id := d.id(e)
			if byID[id] != nil {
				d.fail(e, "two records have the id %d", id)
			}
			if d.records++; d.records > maxRecords {
				d.fail(e, "the file has more than %d records", maxRecords)
			}
			if d.err != nil {
				return nil, nil
			}
			r := new(T)
			*P(r).base() = Record{ID: id, Element: e}
			list = append(list, r)
			byID[id] = r
		}
	}
	return list, byID
}

func (d *decoder) id(e *Element) int {
	e.Known = true
	id, err := strconv.ParseUint(e.Attr("id"), 10, 31)
	if err != nil {
		d.fail(e, "the id %q is not a decimal number", e.Attr("id"))
	}
	return int(id) // #nosec G115 -- ParseUint limits it to 31 bits.
}

func refs[T any](d *decoder, parent *Element, name string, table map[int]*T) []Ref[T] {
	var list []Ref[T]
	for _, e := range parent.Children {
		if e.Name == name {
			id := d.id(e)
			list = append(list, Ref[T]{ID: id, Element: e, Target: table[id]})
		}
	}
	return list
}

func ref[T any](d *decoder, parent *Element, name string, table map[int]*T) Ref[T] {
	e := parent.Child(name)
	if e == nil {
		return Ref[T]{}
	}
	id := d.id(e)
	return Ref[T]{ID: id, Element: e, Target: table[id]}
}

func value[T any](d *decoder, parent *Element, name string, parse func(string) (T, error)) Value[T] {
	e := parent.Child(name)
	if e == nil {
		return Value[T]{}
	}
	if inner := e.Child(wrappers[name]); inner != nil {
		e = inner
	}
	v, err := parse(strings.TrimSpace(e.Text))
	if err != nil {
		d.fail(e, "the value %q is not valid", e.Text)
	}
	return Value[T]{e.Content, v}
}

var errValue = errors.New("bad value")

func parseText(s string) (string, error) { return s, nil }

func parseNumbers(s string, count, lowest, highest int) ([]int, error) {
	fields := strings.Fields(s)
	if len(fields) != count {
		return make([]int, count), errValue
	}
	numbers := make([]int, count)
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

func parseFont(s string) (Font, error) {
	name, size, _ := strings.Cut(s, " ")
	n, err := parseNumbers(size, 1, 0, 0xff)
	return Font{name, n[0]}, err
}

// memberOf returns the member of an image, or nil. The records have Windows paths.
func memberOf(members map[string]*Member, path string) *Member {
	return members[archive.Key(strings.ReplaceAll(strings.TrimPrefix(path, `.\`), `\`, "/"))]
}

func (d *decoder) bitmap(b *Bitmap, members map[string]*Member) {
	b.FileName = value(d, b.Element, "FileName", parseText)
	b.Member = memberOf(members, b.FileName.Value)
	for _, e := range b.Element.Children {
		switch e.Name {
		case "AlphaTransparency", "NoTransparency", "UpperLeftTransparency", "TransparentColorIndex":
			b.Transparency = e.Name
		}
	}
	b.TransparentColorIndex = value(d, b.Element, "TransparentColorIndex", strconv.Atoi)
}

func (d *decoder) setting(s *Settings) {
	s.DeviceType = value(d, s.Element, "UDP_RCSDeviceID", parseText)
	s.CodeSet = value(d, s.Element, "UDP_RCSCodeSetID", parseText)
	s.Brand = value(d, s.Element, "UDP_RCSBrandID", parseText)
	s.Channel = value(d, s.Element, "ChannelID", parseText)
	s.Extender = value(d, s.Element, "ExtenderID", parseText)
}

func (d *decoder) timer(t *Timer) {
	for _, v := range t.values() {
		*v.value = value(d, t.Element, v.name, parseText)
	}
	t.Label = ref(d, t.Element, "Label", d.strings)
	t.Start = ref(d, t.Element, "StartActionList", d.lists)
	t.Stop = ref(d, t.Element, "StopActionList", d.lists)
}

func (d *decoder) string(s *String) {
	if e := s.Element.Child("Value"); e != nil {
		s.Raw.Span = e.Content
	}
	var err error
	if s.Raw.Value, err = unescape(s.Element); err != nil {
		d.fail(s.Element, "%v", err)
	}
}

// unescape returns the value of a STRING.
func unescape(record *Element) ([]byte, error) {
	e := record.Child("Value")
	if e == nil {
		return nil, nil
	}
	var raw []byte
	for i := 0; i < len(e.Text); i++ {
		c := e.Text[i]
		if c == '\\' {
			if i+4 > len(e.Text) || e.Text[i+1] != 'x' {
				return nil, errors.New(`a backslash must start an escape such as \x2d`)
			}
			n, err := strconv.ParseUint(e.Text[i+2:i+4], 16, 8)
			if err != nil {
				return nil, fmt.Errorf("the escape %q is not valid", e.Text[i:i+4])
			}
			c = byte(n)
			i += 3
		} else if c >= 0x80 {
			return nil, errors.New("a character that is not ASCII has no escape")
		}
		raw = append(raw, c)
	}
	return raw, nil
}

func (d *decoder) item(i *Item) {
	i.TextAlignment = value(d, i.Element, "TextAlignment", parseText)
	i.SystemObject = value(d, i.Element, "SystemObject", parseText)
	for _, e := range i.Element.Children {
		switch e.Name {
		case ItemButton, ItemPanel, ItemStatus, ItemFrame:
		default:
			continue
		}
		i.Kind = e.Name
		i.Position = value(d, e, "Position", parsePoint)
		i.Size = value(d, e, "Dimension", parseSize)
		i.TextColor = value(d, e, "TextColor", parseColor)
		i.BGColor = value(d, e, "BGColor", parseColor)
		i.TextColorPressed = value(d, e, "TextColorPressed", parseColor)
		i.BGColorPressed = value(d, e, "BGColorPressed", parseColor)
		i.Font = value(d, e, "Font", parseFont)
		i.BitmapNormal = ref(d, e, "BitmapNormal", d.bitmaps)
		i.BitmapPressed = ref(d, e, "BitmapPressed", d.bitmaps)
		i.Bitmaps = refs(d, e, "Bitmap", d.bitmaps)
		i.Label = ref(d, e, "Label", d.strings)
		i.ActionList = ref(d, e, "ActionList", d.lists)
		i.Items = refs(d, e, "Item", d.items)
		i.NoFill = e.Child("NoFill") != nil
		i.System = e.Child("GID") != nil
		for _, s := range e.Children {
			if i.Kind == ItemStatus && strings.HasSuffix(s.Name, "STATUS") {
				i.Status = s.Name
			}
		}
		return
	}
}

func (d *decoder) key(k *Key) {
	k.KeyID = value(d, k.Element, "KeyID", strconv.Atoi)
	for _, e := range k.Element.Children {
		if e.Name == KeyFirm || e.Name == KeyHard {
			k.Kind = e.Name
			k.Label = ref(d, e, "Label", d.strings)
			k.ActionList = ref(d, e, "KeyActionList", d.lists)
			k.System = e.Child("GID") != nil
			k.NoPunchThrough = k.Element.Child("NoPunchThrough") != nil
			return
		}
	}
}

func (d *decoder) action(a *Action) {
	if d.variant.Family() == Pro41 && d.pro41Action(a) {
		return
	}
	parent := a.Element
	if ir := parent.Child("IRCODE"); ir != nil {
		parent = ir
	}
	for _, e := range parent.Children {
		switch e.Name {
		case ActionIRCode:
			a.Code = value(d, e, "Code", parseText)
			a.Name = ref(d, e, "Name", d.strings)
			if a.Name.Element == nil {
				a.Name = ref(d, e, "Label", d.strings) // Before version 3.
			}
		case ActionDatabaseCode:
			a.FunctionID = value(d, e, "UDP_FunctionID", parseText)
			a.Settings = ref(d, e, "ModuleExtData", d.settings)
		case ActionDeviceCode:
		case ActionButtonAlias, ActionJump, ActionKeyAlias:
			a.Device = ref(d, e, "ModuleRef", d.devices)
			a.Button = ref(d, e, "ButtonRef", d.items)
			a.Page = ref(d, e, "PageRef", d.pages)
			a.KeyID = value(d, e, "KeyId", strconv.Atoi)
			if a.KeyID.Span == (Span{}) {
				a.KeyID.Value = -1 // No key has it.
				if r := e.Child("KeyRef"); r != nil {
					a.KeyID.Value = d.id(r) // Version 001.000.
				}
			}
		case ActionDelay:
			a.Delay = value(d, parent, ActionDelay, strconv.Atoi)
		case ActionBeep:
			a.Beep = value(d, parent, ActionBeep, parseText)
		default:
			continue
		}
		a.Kind = e.Name
		return
	}
}

func (d *decoder) roots(f *File) {
	e := f.Root
	for _, name := range []string{"Roots", "ROOT", "UserCF"} {
		next := e.Child(name)
		if next == nil {
			d.fail(e, "it has no %s element", name)
			return
		}
		e = next
	}
	f.SystemDevice = ref(d, e, "SystemModule", d.devices)
	f.Home = ref(d, e, "Home", d.devices)
	f.FirstDevice = ref(d, e, "Device", d.devices)
	f.TemplateDevice = ref(d, e, "TemplateModule", d.devices)
	f.FirstTimer = ref(d, e, "UserTimer", d.timers)
	if settings := e.Child("SETTINGS"); settings != nil {
		f.CFReadOnly = value(d, settings, "CFReadOnly", strconv.ParseBool)
	}
}

// checkCycles refuses links that a caller cannot follow to an end.
func (d *decoder) checkCycles(f *File) {
	if p := findCycle(f.Pages, func(p *Page) *Page { return p.Next.Target }); p != nil {
		d.fail(p.Element, "the Next links from page %d form a cycle", p.ID)
	}
	if m := findCycle(f.Devices, func(m *Device) *Device { return m.Next.Target }); m != nil {
		d.fail(m.Element, "the Next links from device %d form a cycle", m.ID)
	}
	heights := map[*Item]int{}
	for _, i := range f.Items {
		if frameHeight(i, heights, 0) > maxFrames {
			d.fail(i.Element, "the frames from item %d form a cycle or nest more than %d levels", i.ID, maxFrames)
			return
		}
	}
}

func findCycle[T any](nodes []*T, next func(*T) *T) *T {
	seenFrom := map[*T]*T{}
	for _, start := range nodes {
		n := start
		for n != nil && seenFrom[n] == nil {
			seenFrom[n] = start
			n = next(n)
		}
		if n != nil && seenFrom[n] == start {
			return n
		}
	}
	return nil
}

// frameHeight returns the number of levels of items inside i. The result is
// more than maxFrames for a cycle.
func frameHeight(i *Item, heights map[*Item]int, depth int) int {
	if h, ok := heights[i]; ok {
		return h
	}
	if depth > maxFrames {
		return maxFrames + 1
	}
	height := 0
	for _, r := range i.Items {
		if r.Target != nil {
			height = max(height, 1+frameHeight(r.Target, heights, depth+1))
		}
		if height > maxFrames {
			return height
		}
	}
	heights[i] = height
	return height
}
