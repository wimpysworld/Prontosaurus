package pcf

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/image/bmp"
)

// The ProntoNEO dialect has the records of a Pronto NG file with other element
// names. Each record has its own section, such as <Labels><label/></Labels>, and
// comes before the record that uses it. A type in hexadecimal selects the kind
// of a record. Controls and hard keys share the item records and their ids. An
// iPronto file has the same dialect, with more elements.

// Family is a group of remotes whose files have the same XML dialect.
type Family int

// The families of remotes.
const (
	NG      Family = iota
	NEO            // ProntoNEO and the Marantz RC3200.
	IPronto        // TSi6400.
	Pro41          // Pronto Professional and the Marantz RC9001, version 4.1.
)

// neoTypes are the TSU500, RC3200, RU930 and TSU501.
var neoTypes = []string{"000", "001", "002", "006"}

// Family returns the dialect of the XML.
func (v Variant) Family() Family {
	switch {
	case v.Version == "001.000" && slices.Contains(neoTypes, v.Type):
		return NEO
	case v.Type == "004" && (v.Version == "003.000" || v.Version == "003.100"):
		return IPronto
	case v.Version == "004.001" && slices.Contains(pro41Types, v.Type):
		return Pro41
	}
	return NG
}

// neo reports whether the file has the dialect, also for an iPronto.
func (f *File) neo() bool     { return f.Variant.Family() == NEO || f.ipronto() }
func (f *File) ipronto() bool { return f.Variant.Family() == IPronto }

// PageSize returns the size of a page in pixels.
func (f *File) PageSize() Size {
	switch f.Variant.Family() {
	case NEO:
		return Size{neoWidth, neoHeight}
	case IPronto:
		// The page is wider without the tools bar of the remote.
		tools := f.Root
		for _, name := range []string{"SegHeaders", "segheader", "toolsenable"} {
			if tools = tools.Child(name); tools == nil {
				return Size{582, 468}
			}
		}
		if strings.TrimSpace(tools.Text) == "0" {
			return Size{628, 468}
		}
		return Size{582, 468}
	}
	return Size{240, 320}
}

// The types of the records.
const (
	neoButton      = 0x3101
	iprontoPanel   = 0xf000
	neoStartDevice = 0x8004

	neoSystem = 0x80 // This bit marks an item with a system function.
)

// The page area of a ProntoNEO. It starts below a bar of neoTop pixels, and the
// file has that bar in each position.
const (
	neoWidth  = 100
	neoHeight = 129
	neoTop    = 21
)

// top returns the height of the bar that each position has.
func (v Variant) top() int {
	if v.Family() == NEO {
		return neoTop
	}
	return 0
}

// The limits of the vendor editor.
const (
	neoMaxActions = 250
	neoMaxLabel   = 100

	iprontoMaxItems = 255 // On a page.
)

var (
	neoGreys = []Color{{}, {0x55, 0x55, 0x55}, {0xaa, 0xaa, 0xaa}, {0xff, 0xff, 0xff}}
	neoFonts = []Font{{"STANDARD", 8}, {"STANDARD", 10}, {"STANDARD", 12}}

	iprontoFonts = []Font{
		{"NONE", 0},
		{"STANDARD", 8},
		{"STANDARD", 10},
		{"STANDARD", 12},
		{"STANDARD", 14},
		{"STANDARD", 16},
		{"STANDARD", 18},
		{"STANDARD", 20},
	}
)

// neoType returns the type of a record, or 0 for one that is not a number.
func neoType(e *Element) int {
	if e = e.Child("type"); e == nil {
		return 0
	}
	n, _ := strconv.ParseUint(strings.TrimSpace(e.Text), 16, 16)
	return int(n)
}

func isNEOKey(e *Element) bool {
	group := neoType(e) >> 8
	return group == 0x35 || group == 0x39
}

// neoFile reads the tables as file does for Pronto NG.
func (d *decoder) neoFile(f *File, members map[string]*Member) {
	if f.Root.Name != "ConfigurationFile" {
		d.fail(f.Root, "the root element must be ConfigurationFile")
		return
	}
	var items []*Item
	f.Bitmaps, d.bitmaps = readTable[Bitmap](d, f.Root, "Bitmaps", "bitmap")
	f.Settings, d.settings = readTable[Settings](d, f.Root, "ExtendedData", "extdata")
	f.Actions, d.actions = readTable[Action](d, f.Root, "Actions", "action")
	f.ActionLists, d.lists = readTable[ActionList](d, f.Root, "ActionLists", "actionlist")
	f.Strings, d.strings = readTable[String](d, f.Root, "Labels", "label")
	items, d.items = readTable[Item](d, f.Root, "Items", "item")
	f.Pages, d.pages = readTable[Page](d, f.Root, "Pages", "page")
	f.Devices, d.devices = readTable[Device](d, f.Root, "Modules", "module")
	d.keys = map[int]*Key{}
	for _, i := range items {
		if !isNEOKey(i.Element) {
			f.Items = append(f.Items, i)
			continue
		}
		k := &Key{Record: i.Record}
		f.Keys = append(f.Keys, k)
		d.keys[k.ID] = k
		delete(d.items, k.ID)
	}

	for _, b := range f.Bitmaps {
		b.FileName = value(d, b.Element, "data", parseText)
		b.Member = memberOf(members, b.FileName.Value)
	}
	for _, s := range f.Settings {
		d.neoSetting(s)
	}
	for _, a := range f.Actions {
		d.neoAction(a)
	}
	for _, l := range f.ActionLists {
		l.Actions = refs(d, l.Element, "action", d.actions)
	}
	for _, s := range f.Strings {
		d.neoLabel(s)
	}
	for _, i := range f.Items {
		d.neoItem(i)
	}
	for _, k := range f.Keys {
		d.neoKey(k)
	}
	for _, p := range f.Pages {
		p.Name = ref(d, p.Element, "name", d.strings)
		p.Items = refs(d, p.Element, "item", d.items)
		p.Next = ref(d, p.Element, "next", d.pages)
	}
	for _, m := range f.Devices {
		m.Name = ref(d, m.Element, "name", d.strings)
		m.FirstPage = ref(d, m.Element, "firstpage", d.pages)
		m.Next = ref(d, m.Element, "next", d.devices)
		m.Settings = ref(d, m.Element, "extdata", d.settings)
		m.Keys = refs(d, m.Element, "key", d.keys)
		if f.ipronto() {
			m.Hidden = value(d, m.Element, "Hidden", strconv.ParseBool)
		}
	}
	if root := f.neoRoot(); root == nil {
		d.fail(f.Root, "it has no cfroot element")
	} else {
		f.Home = ref(d, root, "homemodule", d.devices)
		ref(d, root, "devicemodule", d.devices) // The writer gets it from FirstDevice.
	}
	d.checkCycles(f)
	if d.err == nil {
		f.neoLinks(d)
	}
}

func (f *File) neoRoot() *Element {
	if roots := f.Root.Child("CFRoots"); roots != nil {
		return roots.Child("cfroot")
	}
	return nil
}

// neoLinks sets what the model holds in another place than the file.
func (f *File) neoLinks(d *decoder) {
	// The home device starts the chain in the file, and is outside it in the model.
	if home := f.Home.Target; home != nil {
		f.FirstDevice, home.Next = home.Next, Ref[Device]{}
	}
	// Devices can share the end of a chain, and the last device gives the database.
	last := map[*Page]*Device{}
	for _, m := range slices.Backward(f.Devices) {
		for p := m.FirstPage.Target; p != nil && last[p] == nil; p = p.Next.Target {
			last[p] = m
		}
	}
	// A database code is the function of its control in the database of its device.
	for _, m := range f.Devices {
		link := func(control *Element, list *ActionList) {
			if list == nil {
				return
			}
			for _, r := range list.Actions {
				if a := r.Target; a != nil && a.Kind == ActionDatabaseCode {
					a.FunctionID = value(d, control, "udp_functionid", parseText)
					a.database = m.Settings.Target
				}
			}
		}
		for _, k := range m.Keys {
			if k.Target != nil {
				link(k.Target.Element, k.Target.ActionList.Target)
			}
		}
		for p := m.FirstPage.Target; p != nil && last[p] == m; p = p.Next.Target {
			for _, i := range p.Items {
				if i.Target != nil {
					link(i.Target.Element, i.Target.ActionList.Target)
				}
			}
		}
	}
}

// sameDatabase reports whether a database code has the same meaning in both.
func sameDatabase(a, b *Settings) bool {
	return a == b || a != nil && b != nil && a.DeviceType.Value == b.DeviceType.Value &&
		a.CodeSet.Value == b.CodeSet.Value && a.Brand.Value == b.Brand.Value
}

// HasNetX reports whether a device sends by a network extender. Nothing outside
// the XML holds the name of the extender.
func (s *Settings) HasNetX() bool {
	e := cmp.Or(s.Element, s.from)
	return e != nil && e.Child("netx_hostname") != nil
}

// startDevice returns the device that a remote shows first.
func (f *File) startDevice() *Device {
	for _, d := range f.Devices {
		if d.Element != nil && neoType(d.Element) == neoStartDevice {
			return d
		}
	}
	return nil
}

func (d *decoder) neoSetting(s *Settings) {
	s.DeviceType = value(d, s.Element, "udp_rcsdeviceid", parseText)
	s.CodeSet = value(d, s.Element, "udp_rcscodesetid", parseText)
	s.Brand = value(d, s.Element, "udp_rcsbrandid", parseText)
	// The name of a network extender stays in the XML only.
	if e := s.Element.Child("netx_hostname"); e != nil {
		e.Known = true
	}
}

// isWatchDevice reports whether the programme guide of an iPronto uses a device to
// change the channel.
func isWatchDevice(e *Element) bool {
	watch := e.Child("watchdevice")
	return watch != nil && strings.TrimSpace(watch.Text) != "0"
}

func (d *decoder) neoAction(a *Action) {
	e := a.Element
	pointers := func(kind string) {
		a.Kind = kind
		a.Device = ref(d, e, "moduleptr", d.devices)
		a.Page = ref(d, e, "pageptr", d.pages)
		a.Button = ref(d, e, "buttonptr", d.items)
	}
	switch neoType(e) {
	case 0x0a07:
		a.Kind = ActionDelay
		a.Delay = value(d, e, "duration", strconv.Atoi)
	case 0x0a09:
		a.Kind = ActionBeep
	case 0x0d05:
		pointers(ActionButtonAlias)
	case 0x0d06:
		pointers(ActionKeyAlias)
		a.KeyID.Value = -1 // No key has it.
		if k := e.Child("keyid"); k != nil {
			a.KeyID = Value[int]{k.Content, d.id(k)}
		}
	case 0x0d0a:
		pointers(ActionJump)
	case 0x0d30:
		a.Kind = ActionIRCode
		var code []string
		for _, c := range e.Children {
			if c.Name == "code" {
				code = append(code, strings.TrimSpace(c.Text))
				a.Code.Span = c.Content
			}
		}
		if len(code) > 0 { // The form of a Pronto NG file.
			a.Code.Value = fmt.Sprintf("%d %s", len(code), strings.Join(code, " "))
		}
	case 0x0d31:
		a.Kind = ActionDatabaseCode
	}
}

func (d *decoder) neoLabel(s *String) {
	for _, e := range s.Element.Children {
		switch e.Name {
		case "chars":
			for _, c := range []byte(e.Text) {
				if c >= 0x80 {
					d.fail(e, "a character that is not ASCII must be an extended_char")
				}
				s.Raw.Value = append(s.Raw.Value, c)
			}
		case "extended_char":
			c, err := strconv.ParseUint(strings.TrimSpace(e.Text), 10, 8)
			if err != nil {
				d.fail(e, "the value %q is not valid", e.Text)
			}
			s.Raw.Value = append(s.Raw.Value, byte(c))
		default:
			continue
		}
		s.Raw.Span = e.Content
	}
}

func (d *decoder) neoItem(i *Item) {
	e := i.Element
	kind := neoType(e)
	ipronto := d.variant.Family() == IPronto
	switch {
	case kind&^neoSystem == neoButton:
		i.Kind, i.System = ItemButton, kind&neoSystem != 0
	case ipronto && kind == iprontoPanel:
		i.Kind = ItemPanel
	default:
		return
	}
	number := func(name string, lowest, highest int) Value[int] {
		return value(d, e, name, func(s string) (int, error) {
			n, err := parseNumbers(s, 1, lowest, highest)
			return n[0], err
		})
	}
	colour := func(name string) Value[Color] {
		if ipronto {
			return value(d, e, name+"_RGB", parseColor)
		}
		n := number(name, 0, len(neoGreys)-1)
		return Value[Color]{n.Span, neoGreys[max(0, min(n.Value, len(neoGreys)-1))]}
	}
	i.BGColor, i.TextColor = colour("color_normal"), colour("color_txt_normal")
	i.BGColorPressed, i.TextColorPressed = colour("color_pressed"), colour("color_txt_pressed")
	if ipronto {
		font := number("font", 0, 0xff)
		i.Font = Value[Font]{font.Span, Font{"STANDARD", font.Value}}
		if font.Value == 0 {
			i.Font.Value.Name = "NONE"
		}
	} else {
		font := number("font", 0, len(neoFonts)-1)
		i.Font = Value[Font]{font.Span, neoFonts[max(0, min(font.Value, len(neoFonts)-1))]}
	}
	x, y := number("position_x", -0x8000, 0x7fff), number("position_y", -0x8000, 0x7fff)
	i.Position = Value[Point]{x.Span, Point{x.Value, y.Value - d.variant.top()}}
	smallest := 0
	if ipronto { // A real file has panels without an image that have the size -1.
		smallest = -1
	}
	width, height := number("dimension_width", smallest, 0x7fff), number("dimension_height", smallest, 0x7fff)
	i.Size = Value[Size]{width.Span, Size{width.Value, height.Value}}
	if i.BitmapNormal = ref(d, e, "bitmap_normal", d.bitmaps); i.Kind == ItemPanel {
		if i.BitmapNormal.Element != nil {
			i.Bitmaps = []Ref[Bitmap]{i.BitmapNormal}
		}
		i.BitmapNormal = Ref[Bitmap]{}
	} else {
		i.BitmapPressed = ref(d, e, "bitmap_pressed", d.bitmaps)
	}
	i.Label = ref(d, e, "label", d.strings)
	i.ActionList = ref(d, e, "actionlist", d.lists)
}

// neoKey reads the position of a key in the fixed list of the remote as its
// KeyID. A key alias has the same number.
func (d *decoder) neoKey(k *Key) {
	kind := neoType(k.Element)
	k.Kind, k.System = KeyHard, kind&neoSystem != 0
	id := kind & 0x7f
	if kind>>8 == 0x35 && (id == 5 || id == 6) {
		k.Kind = KeyFirm
	}
	if d.variant.Type == "001" && id >= 0x13 { // The RC3200 has no key 3912.
		id--
	}
	k.KeyID = Value[int]{k.Element.Child("type").Content, id}
	k.Label = ref(d, k.Element, "label", d.strings)
	k.ActionList = ref(d, k.Element, "actionlist", d.lists)
}

// layout gives the line ends and tabs of a text the form of the file. Some files
// have none.
func (f *File) layout(text string) string {
	if f.lines == "" {
		return strings.NewReplacer("\n", "", "\t", "").Replace(text)
	}
	return strings.ReplaceAll(text, "\n", f.lines)
}

// maxComment is larger than the comment of each key in a real file, with its white
// space.
const maxComment = 256

var oneComment = regexp.MustCompile(`^\s*<!--[^<>]*-->\s*$`)

// iprontoSettings are the code set, the type and the brand that iProntoEdit gives a
// device before a person selects others.
const iprontoSettings = `
				<udp_rcscodesetid>2328</udp_rcscodesetid>
				<udp_rcsdeviceid>d</udp_rcsdeviceid>
				<udp_rcsbrandid>15b</udp_rcsbrandid>`

// neoParts returns the text that an added part starts from. A new device has the
// keys of the start device, because they depend on the remote. On an iPronto, most
// devices have no keys.
func (f *File) neoParts() string {
	if f.ipronto() {
		const place = `
				<font>14</font>
				<position_x>231</position_x>
				<position_y>214</position_y>
				<dimension_width>120</dimension_width>
				<dimension_height>40</dimension_height>
				<label id="0"/>`
		return f.layout(`<Parts><item id="0">
				<type>3101</type>
				<color_txt_normal_RGB>0 0 0</color_txt_normal_RGB>
				<color_txt_pressed_RGB>255 255 255</color_txt_pressed_RGB>
				<color_normal_RGB>170 170 170</color_normal_RGB>
				<color_pressed_RGB>0 0 0</color_pressed_RGB>` + place + `
				<actionlist id="0"/>
			</item><item id="0">
				<type>F000</type>
				<color_normal_RGB>255 255 255</color_normal_RGB>
				<color_txt_normal_RGB>0 0 0</color_txt_normal_RGB>` + place + `
			</item><page id="0">
				<type>4101</type>
				<name id="0"/>
			</page><extdata id="0">` + iprontoSettings + `
			</extdata><module id="0">
				<type>8008</type>
				<position_x>0</position_x>
				<position_y>0</position_y>
				<dimension_width>582</dimension_width>
				<dimension_height>468</dimension_height>
				<name id="0"/>
				<watchdevice>0</watchdevice>
				<Hidden>false</Hidden>
				<firstpage id="0"/>
				<extdata id="0"/>
			</module></Parts>`)
	}
	var b strings.Builder
	b.WriteString(`<Parts><item id="0">
				<type>3101</type>
				<color_normal>2</color_normal>
				<color_txt_normal>0</color_txt_normal>
				<color_pressed>0</color_pressed>
				<color_txt_pressed>3</color_txt_pressed>
				<font>1</font>
				<position_x>27</position_x>
				<position_y>75</position_y>
				<dimension_width>46</dimension_width>
				<dimension_height>22</dimension_height>
				<label id="0"/>
				<actionlist id="0"/>
			</item><page id="0">
				<type>4101</type>
				<name id="0"/>
			</page><module id="0">
				<type>8008</type>
				<position_x>0</position_x>
				<position_y>0</position_y>
				<dimension_width>1</dimension_width>
				<dimension_height>1</dimension_height>
				<name id="0"/>
				<firstpage id="0"/>
			</module>`)
	if start := f.startDevice(); start != nil {
		for _, r := range start.Keys {
			if r.Target == nil {
				continue
			}
			e := r.Target.Element
			comment, after := "", e.Child("type")
			for _, c := range e.Children {
				from := after.Offset + after.Length
				if c.Offset < from {
					continue
				}
				// Many references to one key would copy a long comment many times.
				if text := f.XML[from:c.Offset]; len(text) <= maxComment && oneComment.Match(text) {
					comment = string(bytes.TrimSpace(text))
				}
				break
			}
			b.WriteString(neoKeyText(0, neoType(e)&^neoSystem, comment, 0, r.Target.Kind == KeyFirm, 0))
		}
	}
	b.WriteString("</Parts>")
	return f.layout(b.String())
}

func neoKeyText(id, kind int, comment string, list int, firm bool, label int) string {
	text := fmt.Sprintf("<item id=\"%d\">\n\t\t\t\t<type>%04x</type>", id, kind)
	if comment != "" {
		text += "\n\t\t\t\t" + comment
	}
	text += fmt.Sprintf("\n\t\t\t\t<actionlist id=\"%d\"/>", list)
	if firm {
		text += fmt.Sprintf("\n\t\t\t\t<label id=\"%d\"/>", label)
	}
	return text + "\n\t\t\t</item>"
}

// addNEODevice is AddDevice for the dialect. A new device of a ProntoNEO has no
// settings, because its code database is not known.
func (f *File) addNEODevice(name []byte) (*Device, []func()) {
	read := &decoder{variant: f.Variant}
	p := f.newPage([]byte("New page"))
	d := fresh[Device](f.parts.Child("module"), nil)
	d.Name.Target, d.FirstPage.Target = newText(name), p
	added := &File{Pages: []*Page{p}, Devices: []*Device{d}}
	if e := f.parts.Child("extdata"); e != nil {
		d.Settings.Target = fresh(e, read.neoSetting)
		added.Settings = []*Settings{d.Settings.Target}
	}
	for _, e := range f.parts.Children {
		if !isNEOKey(e) {
			continue
		}
		k := fresh(e, read.neoKey)
		k.ActionList.Target = &ActionList{}
		if k.Kind == KeyFirm {
			k.Label.Target = newText(nil)
		}
		added.Keys = append(added.Keys, k)
		d.Keys = append(d.Keys, Ref[Key]{Target: k})
	}
	var undo []func()
	f.include(&undo, added)
	f.insertDevice(&undo, nil, d)
	return d, undo
}

type neoKeyKind struct {
	kind int
	name string
}

// neoKeys are the keys that a new file has for each remote, with the comments of
// the vendor editor.
var neoKeys = []neoKeyKind{
	{0x3505, "Hard button midleft"},
	{0x3506, "Hard button midright"},
	{0x3908, "Volume +"},
	{0x3909, "Volume -"},
	{0x390a, "Channel +"},
	{0x390b, "Channel -"},
	{0x390c, "Up"},
	{0x390d, "Down"},
	{0x390e, "Left"},
	{0x390f, "Right"},
	{0x3910, "OK"},
	{0x3911, "Mute"},
}

// neoVariants holds what differs in a new file between the types: the last keys,
// and the numbers that the vendor editor writes at the end of the file.
var neoVariants = map[string]struct {
	keys           []neoKeyKind
	minor          int
	oem, productID string
}{
	"000": {[]neoKeyKind{{0x3912, "f-key"}}, 7, "89ab", "12ef"},
	"001": {[]neoKeyKind{{0x3913, "Exit"}, {0x3914, "Menu"}, {0x3915, "Status"}}, 7, "B10B", "12ef"},
	"002": {[]neoKeyKind{{0x3912, "f-key"}}, 7, "89ab", "12ef"},
	"006": {[]neoKeyKind{{0x391c, "TVSource"}, {0x391a, "Power"}, {0x391b, "TVPower"}}, 8, "B0AC", "14EF"},
}

// newNEO returns a configuration with a start device, which has the page Home,
// and one more device.
func newNEO(typ string) ([]byte, error) {
	variant, ok := neoVariants[typ]
	if !ok {
		return nil, fmt.Errorf("pcf: a new file of type %q is not supported", typ)
	}
	var b strings.Builder
	section := func(name, text string) {
		fmt.Fprintf(&b, "\t\t<%s>\n\t\t\t%s\n\t\t</%[1]s>\n", name, text)
	}
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<ConfigurationFile>\n\t\t<Bitmaps>\n\t\t</Bitmaps>\n\n<!--  Start of Module -->\n")
	label := func(id int, text string) {
		section("Labels", fmt.Sprintf("<label id=\"%d\">\n\t\t\t\t<type>15</type>\n\t\t\t\t<chars>%s</chars>\n\t\t\t</label>", id, text))
	}
	label(1, "Home") // The page.
	label(2, "Home") // The device.
	section("Pages", "<page id=\"1\">\n\t\t\t\t<type>4101</type>\n\t\t\t\t<name id=\"1\"/>\n\t\t\t</page>")
	refs := ""
	for n, k := range slices.Concat(neoKeys, variant.keys) {
		id, firm := n+1, n < 2
		if firm {
			label(id+2, "")
		}
		section("ActionLists", fmt.Sprintf("<actionlist id=\"%d\">\n\t\t\t</actionlist>", id))
		section("Items", neoKeyText(id, k.kind, "<!-- KeyType : "+k.name+" -->", id, firm, id+2))
		refs += fmt.Sprintf("\n\t\t\t\t<key id=\"%d\"/>", id)
	}
	section("Modules", `<module id="1">
				<type>8004</type>
				<position_x>0</position_x>
				<position_y>0</position_y>
				<dimension_width>1</dimension_width>
				<dimension_height>1</dimension_height>
				<name id="2"/>
				<firstpage id="1"/>
				<next id="0"/>`+refs+`
			</module>`)
	b.WriteString("<!--  End of Module -->\n\n")
	b.WriteString(neoEnd(5, variant.minor, variant.oem, variant.productID, "", ""))
	f, err := decodeNew("ConfigEdit.xml", b.String(), "Type:"+typ+"\nVersion:001.000\n")
	if err != nil {
		return nil, err
	}
	f.AddDevice([]byte("New device"))
	return f.Encode()
}

// newIPronto returns the empty configuration of the vendor editor and one more
// device.
func newIPronto() ([]byte, error) {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<ConfigurationFile>\n\t\t<Bitmaps>\n\t\t</Bitmaps>\n\n<!--  Start of Module -->\n")
	for n, text := range []string{"Home", "Home", "New page", "New device"} {
		fmt.Fprintf(&b, "\t\t<Labels>\n\t\t\t<label id=\"%d\">\n\t\t\t\t<type>15</type>\n\t\t\t\t%s\n\t\t\t</label>\n\t\t</Labels>\n", n+1, neoLabelText([]byte(text)))
	}
	refs := ""
	for n, k := range []neoKeyKind{{0x3908, "Volume +"}, {0x3909, "Volume -"}, {0x390a, "Channel +"}, {0x390b, "Channel -"}, {0x390c, "Mute"}} {
		// No real file has a key without an action, and the vendor editor adds this one.
		fmt.Fprintf(&b, `		<Actions>
			<action id="%d">
				<type>0A07</type>
				<!-- Action Delay! -->
				<duration>100</duration>
			</action>
		</Actions>
		<ActionLists>
			<actionlist id="%[1]d">
			<action id="%[1]d"/>
			</actionlist>
		</ActionLists>
		<Items>
			%s
		</Items>
`, n+1, neoKeyText(n+1, k.kind, "<!-- KeyType : "+k.name+" -->", n+1, false, 0))
		refs += fmt.Sprintf("\n\t\t\t\t<key id=\"%d\"/>", n+1)
	}
	for n, d := range []struct{ kind, more, end string }{
		{"8004", "", "\n\t\t\t\t<next id=\"2\"/>" + refs},
		{"8008", "\n\t\t\t\t<watchdevice>0</watchdevice>\n\t\t\t\t<Hidden>false</Hidden>", ""},
	} {
		fmt.Fprintf(&b, `		<Pages>
			<page id="%d">
				<type>4101</type>
				<name id="%d"/>
			</page>
		</Pages>
		<ExtendedData>
			<extdata id="%[1]d">`+iprontoSettings+`
			</extdata>
		</ExtendedData>
		<Modules>
			<module id="%[1]d">
				<type>%[3]s</type>
				<position_x>0</position_x>
				<position_y>0</position_y>
				<dimension_width>582</dimension_width>
				<dimension_height>468</dimension_height>
				<name id="%[4]d"/>%[5]s
				<firstpage id="%[1]d"/>
				<extdata id="%[1]d"/>%[6]s
			</module>
		</Modules>
`, n+1, 2*n+1, d.kind, 2*n+2, d.more, d.end)
	}
	b.WriteString("<!--  End of Module -->\n\n")
	b.WriteString(neoEnd(4, 8, "89ab", "12ef", "\n\t\t\t\t<toolsenable>1</toolsenable>",
		"\n\t\t\t\t<Optimization_type>0</Optimization_type>\n\t\t\t\t<threshold_size>4</threshold_size>"))
	return newArchive("ConfigEdit.xml", b.String(), "Type:004\nVersion:003.100\n")
}

// neoEnd returns the text after the devices. The values are the most common ones
// of real files. The two last texts are the elements that only an iPronto file has.
func neoEnd(backlight, minor int, oem, productID, header, root string) string {
	return fmt.Sprintf(`		<SegHeaders>
			<segheader id="0">
				<version></version>
				<size>AAAA</size>
				<creationdate>000;2001/01/01</creationdate>
				<creationtime>00:00:00</creationtime>%s
			</segheader>
		</SegHeaders>
		<Settings>
			<settings id="0">
				<flags>18</flags>
				<lcdtimeout>a</lcdtimeout>
				<settings>98</settings>
				<buttonbacklighttimeout>%d</buttonbacklighttimeout>
				<lcdbacklighttimeout>%[2]d</lcdbacklighttimeout>
				<keypresssound_duration>2</keypresssound_duration>
				<keypresssound_frequency>7000</keypresssound_frequency>
				<keypresssound_volume>128</keypresssound_volume>
				<successsound_duration>2</successsound_duration>
				<successsound_frequency>9000</successsound_frequency>
				<successsound_volume>128</successsound_volume>
				<failuresound_duration>4</failuresound_duration>
				<failuresound_frequency>4000</failuresound_frequency>
				<failuresound_volume>128</failuresound_volume>
			</settings>
		</Settings>
		<CFRoots>
			<cfroot id="0">
				<version_major>1</version_major>
				<version_minor>%d</version_minor>
				<oemid>%s</oemid>
				<productid>%s</productid>
				<segheader id="0"/>
				<settings id="0"/>
				<homemodule id="1"/>%s
				<devicemodule id="0"/>
			</cfroot>
		</CFRoots>
</ConfigurationFile>
`, header, backlight, minor, oem, productID, root)
}

// NewNEOBitmap returns an image record for SetImage on a ProntoNEO. It is a BMP
// image with the 4 greys. The format has no transparency, so a pixel that is more
// than half transparent becomes white.
func NewNEOBitmap(img image.Image) (*Bitmap, error) {
	const step = 85 // Between two of the greys.
	var greys color.Palette
	for level := range neoGreys {
		greys = append(greys, color.Gray{Y: uint8(level * step)}) //nolint:gosec // At most 255.
	}
	bounds := img.Bounds()
	levels := image.NewPaletted(image.Rectangle{Max: bounds.Size()}, greys)
	for y := range bounds.Dy() {
		for x := range bounds.Dx() {
			c := color.NRGBAModel.Convert(img.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.NRGBA)
			level := len(neoGreys) - 1
			if c.A >= 128 {
				c.A = 255
				level = (int(color.GrayModel.Convert(c).(color.Gray).Y) + step/2) / step
			}
			levels.SetColorIndex(x, y, uint8(level)) //nolint:gosec // At most 3.
		}
	}
	var out bytes.Buffer
	err := bmp.Encode(&out, levels)
	return &Bitmap{Member: &Member{Data: out.Bytes()}}, err
}

// NewIProntoBitmap returns an image record for SetImage on an iPronto. It is a PNG
// image on white, because no real file shows how the remote draws transparency.
func NewIProntoBitmap(img image.Image) (*Bitmap, error) {
	flat := image.NewNRGBA(image.Rectangle{Max: img.Bounds().Size()})
	draw.Draw(flat, flat.Rect, image.White, image.Point{}, draw.Src)
	draw.Draw(flat, flat.Rect, img, img.Bounds().Min, draw.Over)
	var out bytes.Buffer
	err := png.Encode(&out, flat)
	return &Bitmap{Member: &Member{Data: out.Bytes()}}, err
}

// checkNEOBitmap refuses a new image that the remote cannot show.
func (f *File) checkNEOBitmap(data []byte) error {
	decode, reason := bmp.DecodeConfig, "an image of a ProntoNEO file must be a BMP image"
	if f.ipronto() {
		decode, reason = png.DecodeConfig, "a new image of an iPronto file must be a PNG image"
	}
	config, err := decode(bytes.NewReader(data))
	if err != nil {
		return errors.New(reason)
	}
	page := f.PageSize()
	if f.ipronto() {
		page.Width++ // As the images of the vendor editor for a full page.
	}
	if config.Width > page.Width || config.Height > page.Height {
		return fmt.Errorf("the image is %d x %d, and the limit is %d x %d", config.Width, config.Height, page.Width, page.Height)
	}
	return nil
}
