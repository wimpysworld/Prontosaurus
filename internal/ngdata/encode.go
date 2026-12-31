package ngdata

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// block is a part of the data. Each block holds the records of one kind, in the order
// of the Philips converter.
type block int

const (
	rootBlock block = iota
	versionBlock
	settingsBlock
	deviceBlock
	keyTables
	pageBlock
	itemTables
	itemBlock // The keys too, and the image table after each button.
	imageBlock
	timerBlock
	otherBlock // The texts, action lists, actions, codes and databases.
	blocks
)

// spot is the place of a record. The zero value is the root, whose offset 0 means that
// there is no record.
type spot struct {
	block block
	at    int
}

// link is an offset in a record. It goes to a spot, or to a device, page or button of
// package pcf, whose spot is not known before the end.
type link struct {
	from spot
	to   any
}

type encoder struct {
	grey     bool
	xml      []byte
	err      error // The first error. The encoder writes nothing after it.
	largest  int   // The limit of the size, without the header.
	tooLarge error // The error for a larger size.

	blocks [blocks][]byte
	size   int
	count  int // The records and the tables.
	links  []link
	spots  map[any]spot     // Of each record of package pcf in the data.
	system map[int]*pcf.Key // The keys of the system device.

	pixels  int // The size of the images, or more.
	reduced int // The images with fewer colours.
	named   int // The controls with a name for the editor.
}

// products holds the number of each product text in the root record. A converter knows
// only its own text, and the TSU3000 one also converts for a TSU3500, for example.
var products = map[string]struct {
	number uint16
	types  []string
}{
	"": {}, "RU950": {0x13ef, []string{"005", "012"}}, "TSU3000": {0x12ef, []string{"003", "011"}},
	"RU980": {0x12ef, []string{"008", "014"}}, "TSU7000": {0x12ef, []string{"007", "013"}},
}

// memories holds the size of the memory for a configuration, without the header of a
// colour one. The firmware and the converter of the grey models have it, and an RU980
// reported it. No evidence shows it for the other colour models.
var memories = map[string]int{"003": 0x240000, "011": 0x240000, "005": 0x210000, "012": 0x210000, "008": 29_491_144}

// maxData limits the memory that a crafted file can take. No remote can store this much.
const maxData = 64 << 20

// Encode returns the raw data of a PCF archive, and notes about what the data cannot
// hold. The time goes into the data as the time of the conversion. The result has the
// form of the Philips converter, so grey data does not end with the byte that Back Up
// adds.
func Encode(archive []byte, now time.Time) (data []byte, notes []string, err error) {
	f, err := pcf.Decode(archive)
	if err != nil {
		return nil, nil, err
	}
	if f.Variant.Family() != pcf.NG || f.Variant.Version == "001.000" {
		return nil, nil, Unsupported("the file is for another kind of remote, or comes from an old editor. Prontosaurus cannot convert it yet")
	}
	e := &encoder{
		grey: f.Variant.Grey(), xml: f.XML, spots: map[any]spot{}, system: map[int]*pcf.Key{},
		largest: maxData, tooLarge: fmt.Errorf("the configuration needs more than %d MiB", maxData>>20),
	}
	if size := memories[f.Variant.Type]; size > 0 {
		e.largest, e.tooLarge = size, fmt.Errorf("the configuration is too large for the remote, which has memory for %d bytes", size)
	}
	e.check(f.Root)
	e.file(f, now)
	data = e.join(now)
	if e.err != nil {
		return nil, nil, e.err
	}

	note := func(count int, one, many string) {
		if count == 1 {
			notes = append(notes, "1 "+one)
		} else if count > 1 {
			notes = append(notes, fmt.Sprintf("%d %s", count, many))
		}
	}
	colours := "65,536 colours"
	if e.grey {
		colours = "16 greys"
	}
	note(e.reduced, "image has more colours than the remote can show. The data has the image in "+colours+".",
		"images have more colours than the remote can show. The data has these images in "+colours+".")
	note(e.unused(f), "record has no use in the configuration. The data does not have it.", "records have no use in the configuration. The data does not have them.")
	note(e.named, "control has a name for the editor. The data does not have it.", "controls have a name for the editor. The data does not have these names.")
	if comments := f.Root.Child("UserComments"); comments != nil && strings.TrimSpace(comments.Text) != "" {
		notes = append(notes, "The file has a comment. The data does not have it.")
	}
	return data, notes, nil
}

func (e *encoder) fail(err error) {
	if e.err == nil {
		e.err = err
	}
}

func (e *encoder) refuse(part string) {
	e.fail(Unsupported("the configuration has " + part + ", which Prontosaurus cannot convert yet"))
}

// forms holds the elements that Encode understands in each element. "?" marks an
// optional one, and "*" any number. Without a mark, there must be exactly one.
var forms = map[string]string{
	"ConfigurationFile": "UserComments? Bitmaps? ModuleExtDatas? Actions? ActionLists? Strings? Items? Keys? Pages? Modules UserTimers? Roots",
	"Bitmaps":           "BITMAP*",
	"BITMAP":            "FileName NoTransparency|UpperLeftTransparency|AlphaTransparency|TransparentColorIndex",
	"ModuleExtDatas":    "MODULEEXTDATA*",
	"MODULEEXTDATA":     "UDP_RCSDeviceID UDP_RCSCodeSetID UDP_RCSBrandID ChannelID? ExtenderID?",
	"Actions":           "ACTION*",
	"ACTION":            "IRCODE|BUTTONALIAS|JUMPALIAS|KEYALIAS|Delay",
	"IRCODE":            "BASICIRCODE|DBCODE|SPECIFICDBCODE",
	"BASICIRCODE":       "Duration Code Name?",
	"DBCODE":            "Duration",
	"SPECIFICDBCODE":    "UDP_FunctionID ModuleExtData Duration",
	"BUTTONALIAS":       "ModuleRef ButtonRef",
	"JUMPALIAS":         "ModuleRef PageRef",
	"KEYALIAS":          "ModuleRef KeyId",
	"Duration":          "WhilePressed|Duration?", // A number has the same name as the element around it.
	"ActionLists":       "ACTIONLIST*",
	"ACTIONLIST":        "Action*",
	"Strings":           "STRING*",
	"STRING":            "Value",
	"Items":             "ITEM*",
	"ITEM":              "BUTTON|PANEL|STATUSFIELD|FRAME TextAlignment? SystemObject?", // A frame has neither.
	"FRAME":             "Item*",
	"BUTTON":            "Position Dimension TextColor BGColor TextColorPressed BGColorPressed Font BitmapNormal? BitmapPressed? Label? UDP_FunctionID? ActionList? GID?",
	"PANEL":             "Position Dimension TextColor BGColor Font Bitmap? Label? GID?",
	"STATUSFIELD": "TIMESTATUS|DATESTATUS|BATTERYLEVELSTATUS|PAGENUMBERSTATUS|MODULENAMESTATUS|ACTIONPLAYSTATUS " +
		"Position Dimension TextColor BGColor Font Bitmap* GID",
	"Keys":       "KEY*",
	"KEY":        "FIRMKEY|HARDKEY KeyID UDP_FunctionID?",
	"FIRMKEY":    "Label? KeyActionList? GID?",
	"HARDKEY":    "KeyActionList? GID?",
	"Pages":      "PAGE*",
	"PAGE":       "Name? Hidden Item* Next?",
	"Modules":    "MODULE*",
	"MODULE":     "Position Dimension Hidden Name? FirstPage? Next? ModuleExtData? ActionList? Key*",
	"UserTimers": "USERTIMER*",
	"USERTIMER": "StartTime StopTime StartDate RepeatEndDate RepeatEndDateUsed RepeatRate RepeatDays " +
		"Label? StartActionList? StopActionList? Active",
	"Roots":    "ROOT",
	"ROOT":     "OEMID ProductID UserCF",
	"UserCF":   "SETTINGS SystemModule Home Device TemplateModule? UserTimer?",
	"SETTINGS": "CFReadOnly CFModified",
}

// unknown names the elements that a real file can have and Encode refuses.
var unknown = map[string]string{
	"Beep": "a beep",
}

// check refuses each element and attribute that has no known meaning, so that nothing
// of it is lost without an error.
func (e *encoder) check(el *pcf.Element) {
	for _, a := range el.Attrs {
		switch name := a.Name.Local; {
		case name == "id" && el.Known, name == "space" && el.Name == "Strings", name == "Mode" && el.Name == "ConfigurationFile":
		case name == "Version" && el.Name == "ConfigurationFile" && a.Value == "3":
		default:
			e.refuse("an unknown attribute in " + where(el))
		}
	}
	form, ok := forms[el.Name]
	loose := el.Text
	// The reader keeps no text of an element with children.
	at := el.Content.Offset
	for _, c := range el.Children {
		loose += string(bytes.TrimSpace(e.xml[at:c.Offset]))
		at = c.Offset + c.Length
	}
	if len(el.Children) > 0 {
		loose += string(bytes.TrimSpace(e.xml[at : el.Content.Offset+el.Content.Length]))
	}
	if ok && strings.TrimSpace(loose) != "" && (el.Name != "Duration" || len(el.Children) > 0) {
		e.refuse("an unknown text in " + where(el))
	}
	for _, c := range el.Children {
		if part := unknown[c.Name]; part != "" {
			e.refuse(part)
		}
	}
	known := 0
	for _, field := range strings.Fields(form) {
		names, count := strings.Split(strings.TrimRight(field, "?*"), "|"), 0
		for _, c := range el.Children {
			if slices.Contains(names, c.Name) {
				count++
			}
		}
		known += count
		if count > 1 && !strings.HasSuffix(field, "*") || count == 0 && !strings.HasSuffix(field, "*") && !strings.HasSuffix(field, "?") {
			e.refuse("a missing or an extra part in " + where(el))
		}
	}
	if known != len(el.Children) {
		e.refuse("an unknown part in " + where(el))
	}
	for _, c := range el.Children {
		if e.err != nil {
			return
		}
		e.check(c)
	}
}

// where names an element for a message. The name of an unknown one comes from the file.
func where(el *pcf.Element) string {
	if forms[el.Name] == "" {
		return "a value"
	}
	return "the element " + el.Name
}

func (r record) set16(at, value int)        { binary.LittleEndian.PutUint16(r[at:], uint16(value)) } //nolint:gosec // The callers check the range, and a negative position keeps its bits.
func (r record) set32(at int, value uint32) { binary.LittleEndian.PutUint32(r[at:], value) }

func (r record) setDate(at int, t time.Time) {
	r.set16(at, t.Year())
	r.set16(at+2, int(t.Month())<<6|t.Day())
}

func (r record) setClock(at int, t time.Time) {
	r.set16(at, t.Hour())
	r.set16(at+2, t.Minute()<<10|t.Second()<<4)
}

// put adds a record at an even offset. The links have their offset in the record.
func (e *encoder) put(b block, r record, links map[int]any) spot {
	if e.size += (len(r) + 1) &^ 1; e.size > e.largest {
		e.fail(e.tooLarge)
	}
	// A key can get a copy of a long list, and each device can have this key. A file
	// without copies needs at most three records and tables for each of its records.
	if e.count++; e.count > 4*maxRecords {
		e.fail(fmt.Errorf("the configuration needs more than %d records", 4*maxRecords))
	}
	if e.err != nil {
		return spot{}
	}
	at := spot{b, len(e.blocks[b])}
	e.blocks[b] = append(e.blocks[b], r...)
	if len(r)%2 == 1 {
		e.blocks[b] = append(e.blocks[b], 0)
	}
	for offset, to := range links {
		e.links = append(e.links, link{spot{b, at.at + offset}, to})
	}
	return at
}

// table adds a table of offsets.
func (e *encoder) table(b block, list []any) spot {
	if len(list) == 0 {
		return spot{}
	}
	links := map[int]any{}
	for i, to := range list {
		links[4*i] = to
	}
	return e.put(b, make(record, 4*len(list)), links)
}

// join puts the blocks together and fills in the offsets.
func (e *encoder) join(now time.Time) []byte {
	if e.err != nil {
		return nil
	}
	var starts [blocks]int
	data := make(record, 0, headerSize+e.size)
	for b, part := range e.blocks {
		starts[b] = len(data)
		data = append(data, part...)
	}
	for _, l := range e.links {
		to, ok := l.to.(spot)
		if !ok {
			if to, ok = e.spots[l.to]; !ok {
				e.refuse("a link to a device, a page or a button that is in no device")
				return nil
			}
		}
		data.set32(starts[l.from.block]+l.from.at, uint32(starts[to.block]+to.at)) //nolint:gosec // put limits the size.
	}
	size := uint32(len(data)) //nolint:gosec // put limits the size.
	data.set32(0x3a, size)
	data.set32(starts[versionBlock]+0x14, size)
	if e.grey {
		return data
	}
	header := append(bytes.Clone(colourStart), byte(sum(colourStart)&0xff))
	tag := append(bytes.Clone(colourTag), 0xff, 0xff, 0xff, 0xff)
	header = append(append(header, tag...), byte(sum(tag)&0xff))
	header = append(header, "01.00\xff\xff\xff\xff\xff"+fmt.Sprintf("%4d-%2d-%2d%2d:%2d:%2d",
		now.Year(), now.Month(), now.Day(), now.Hour(), now.Minute(), now.Second())...)
	header = binary.LittleEndian.AppendUint32(append(header, headerSize), headerSize+size)
	header = append(header, 0xff, 0xff, 0xff, 0xff)
	header = append(binary.LittleEndian.AppendUint16(header, sum(header)), 0xff)
	return append(header, data...)
}

// target returns the record of a reference, or nil without one.
func target[T any](e *encoder, r pcf.Ref[T]) *T {
	if r.Element != nil && r.Target == nil {
		e.fail(errors.New("the file is damaged: it refers to a record that it does not have"))
	}
	return r.Target
}

// chain returns the records that follow each other and are not in the data yet, with
// the last one first. The converter stores them in this order.
func chain[T any](e *encoder, first *T, next func(*T) pcf.Ref[T]) []*T {
	var list []*T
	for r := first; r != nil && e.spots[r] == (spot{}); r = target(e, next(r)) {
		list = append(list, r)
	}
	slices.Reverse(list)
	return list
}

// value returns the text of an element, or an empty one.
func value(parent *pcf.Element, name string) string {
	if c := parent.Child(name); c != nil {
		return strings.TrimSpace(c.Text)
	}
	return ""
}

// number returns a number with at most the given number of bits. An element that is not
// there gives 0.
func (e *encoder) number(parent *pcf.Element, name string, base, bits int) int {
	if parent.Child(name) == nil {
		return 0
	}
	n, err := strconv.ParseUint(value(parent, name), base, bits)
	if err != nil {
		e.refuse("an unknown number in " + name)
		return 0
	}
	return int(n) //nolint:gosec // No caller asks for more than 31 bits.
}

// choice returns the place of the text of an element in a list.
func (e *encoder) choice(parent *pcf.Element, name string, list ...string) int {
	i := slices.Index(list, value(parent, name))
	if i < 0 {
		e.refuse("an unknown value in " + name)
		return 0
	}
	return i
}

func bit(set bool, mask byte) byte {
	if set {
		return mask
	}
	return 0
}

func (e *encoder) file(f *pcf.File, now time.Time) {
	if e.err != nil {
		return
	}
	root, version, flags := make(record, rootSize), make(record, 0x20), make(record, 10)
	copy(root, rootStart)
	root[9] = colourVersion
	if e.grey {
		root[9] = greyVersion
	}
	root.set32(0x0a, 0x89ab)
	owner := f.Root.Child("Roots").Child("ROOT")
	user := owner.Child("UserCF")
	e.choice(owner, "OEMID", "PHILIPS")
	product, ok := products[value(owner, "ProductID")]
	if !ok {
		e.refuse("an unknown value in ProductID")
	}
	if slices.Contains(product.types, f.Variant.Type) {
		root.set16(0x0e, int(product.number))
	}
	switch f.Root.Attr("Mode") {
	case "ADVANCED":
		root[0x3e] = 1
	case "STANDARD":
	default:
		e.refuse("an unknown mode")
	}
	e.put(rootBlock, root, map[int]any{
		0x12: spot{versionBlock, 0}, 0x16: spot{settingsBlock, 0}, 0x2e: spot{timerBlock, 0},
		0x22: f.Home.Target, 0x26: f.SystemDevice.Target, 0x2a: f.FirstDevice.Target,
	})
	if first := target(e, f.TemplateDevice); first != nil {
		e.links = append(e.links, link{spot{rootBlock, 0x32}, first})
	}
	copy(version, "TSU")
	version.setDate(0x18, now)
	version.setClock(0x1c, now)
	e.put(versionBlock, version, nil)
	// Bit 14 tells that the margins, which are 0, have a value.
	flags[0] = byte(e.choice(user.Child("SETTINGS"), "CFReadOnly", "false", "true") << 1)      //nolint:gosec // 0 or 1.
	flags[1] = byte(0x40 | e.choice(user.Child("SETTINGS"), "CFModified", "false", "true")<<7) //nolint:gosec // 0 or 1.
	e.put(settingsBlock, flags, nil)

	if system := target(e, f.SystemDevice); system != nil {
		for _, r := range slices.Backward(system.Keys) {
			if k := target(e, r); k != nil {
				e.system[k.KeyID.Value] = k // The first key with an id counts.
			}
		}
	}
	for _, r := range []pcf.Ref[pcf.Device]{f.Home, f.FirstDevice, f.TemplateDevice, f.SystemDevice} {
		for _, d := range chain(e, target(e, r), func(d *pcf.Device) pcf.Ref[pcf.Device] { return d.Next }) {
			e.device(d)
		}
	}
	e.timers(f)
}

// place fills in the height, the width, y and x of a device or an item.
func (e *encoder) place(r record, height, width, y, x int, parent *pcf.Element) {
	numbers := func(name string, lowest int, offsets ...int) {
		fields := strings.Fields(value(parent, name))
		if len(fields) != len(offsets) {
			e.refuse("an unknown value in " + name)
			return
		}
		for i, field := range fields {
			n, err := strconv.ParseInt(field, 10, 16)
			if err != nil || int(n) < lowest {
				e.refuse("an unknown value in " + name)
			}
			r.set16(offsets[i], int(n))
		}
	}
	numbers("Position", math.MinInt16, x, y)
	numbers("Dimension", 0, width, height)
}

func (e *encoder) device(d *pcf.Device) {
	r := make(record, 0x2c)
	r[0], r[1] = bit(d.Hidden.Value, 0x10), 0x82
	e.place(r, 2, 4, 6, 8, d.Element)
	links := map[int]any{0x0e: e.text(d.Name, false), 0x16: e.list(d.ActionList, false)}
	if first := target(e, d.FirstPage); first != nil {
		for _, p := range chain(e, first, func(p *pcf.Page) pcf.Ref[pcf.Page] { return p.Next }) {
			e.page(p)
		}
		links[0x1a] = first
	}
	if next := target(e, d.Next); next != nil {
		links[0x0a] = next
	}
	links[0x24] = e.database(d.Settings)
	var keys []any
	for _, k := range d.Keys {
		if k := target(e, k); k != nil && e.err == nil {
			keys = append(keys, e.key(k))
		}
	}
	if len(keys) > 0xff {
		e.refuse("a device with more than 255 keys")
	}
	r[0x1e] = byte(len(keys)) //nolint:gosec // The check above limits it.
	links[0x20] = e.table(keyTables, keys)
	e.spots[d] = e.put(deviceBlock, r, links)
}

func (e *encoder) page(p *pcf.Page) {
	var items []any
	for _, i := range p.Items {
		if i := target(e, i); i != nil && e.err == nil {
			items = append(items, e.item(i))
		}
	}
	if len(items) > 0xff {
		e.refuse("a page with more than 255 items")
	}
	r := make(record, 0x1c)
	r[0], r[1], r[0x0b] = bit(p.Hidden.Value, 8), 0x42, byte(len(items)) //nolint:gosec // The check above limits it.
	links := map[int]any{0x0c: e.table(itemTables, items), 0x14: e.text(p.Name, false)}
	if next := target(e, p.Next); next != nil {
		links[2] = next
	}
	e.spots[p] = e.put(pageBlock, r, links)
}

func (e *encoder) key(k *pcf.Key) spot {
	if at, ok := e.spots[k]; ok {
		return at
	}
	firm, r, mark := k.Kind == pcf.KeyFirm, make(record, 8), byte(0x38)
	at := 4 // The action list or the system function.
	if firm {
		r, at, mark = make(record, 12), 8, 0x34
	}
	bits := 6
	if e.grey {
		r, bits, mark = append(r, 0, 0, 0, 0), 7, mark|2
	}
	r[1] = mark
	r[0] = byte(e.number(k.Element, "KeyID", 10, bits)) //nolint:gosec // The number of bits limits it.
	function := e.number(k.Element, "UDP_FunctionID", 16, 16)
	if firm && function != 0 {
		e.refuse("a firm key with a function in the code database")
	}
	if !firm {
		r.set16(2, function)
	}

	// The remote does not use a key without a function, an action or a label when the
	// system device has the key. The converter then marks the key as disabled, and
	// stores what the key of the system device does.
	own, label := k.Element.Child(k.Kind), target(e, k.Label)
	list, use, system := target(e, k.ActionList), own, e.system[k.KeyID.Value]
	disabled := system != nil && system != k && !k.System && (list == nil || len(list.Actions) == 0) && (label == nil || len(label.Raw.Value) == 0)
	links := map[int]any{}
	if disabled {
		use = system.Element.Child(system.Kind)
		disabled = system.System || target(e, system.ActionList) != nil
	}
	if firm {
		if disabled && target(e, system.Label) != nil {
			links[4] = e.text(system.Label, true)
		} else {
			links[4] = e.text(k.Label, false)
		}
	}
	switch {
	case disabled && !system.System:
		links[at] = e.list(system.ActionList, true)
	default:
		links[at] = e.list(k.ActionList, false)
	}
	if k.System && list != nil && len(list.Actions) > 0 {
		e.refuse("a key with a system function and actions")
	}
	if k.System || disabled && system.System {
		delete(links, at)
		r[0] |= 0x80
		r.set16(at, e.number(use, "GID", 16, 16))
	}
	if disabled && e.grey {
		r.set16(len(r)-2, 1)
	} else if disabled {
		r[0] |= 0x40
	}
	e.spots[k] = e.put(itemBlock, r, links)
	return e.spots[k]
}

// text adds a label or a name. With again, it adds another copy.
func (e *encoder) text(ref pcf.Ref[pcf.String], again bool) spot {
	s := target(e, ref)
	if s == nil {
		return spot{}
	}
	if at, ok := e.spots[s]; ok && !again {
		return at
	}
	if len(s.Raw.Value) > 0xff {
		e.refuse("a text with more than 255 characters")
	}
	at := e.put(otherBlock, slices.Concat(record{byte(len(s.Raw.Value)), 0x14}, s.Raw.Value, record{0}), nil) //nolint:gosec // The check above limits it.
	if !again {
		e.spots[s] = at
	}
	return at
}

func (e *encoder) database(ref pcf.Ref[pcf.Settings]) spot {
	s := target(e, ref)
	if s == nil {
		return spot{}
	}
	if at, ok := e.spots[s]; ok {
		return at
	}
	r := make(record, 8)
	r[0] = byte(e.number(s.Element, "UDP_RCSDeviceID", 16, 8)) //nolint:gosec // The number of bits limits it.
	r.set16(2, e.number(s.Element, "UDP_RCSCodeSetID", 16, 16))
	r.set16(4, e.number(s.Element, "UDP_RCSBrandID", 16, 16))
	// A device without a channel or an extender keeps 0, and each value is 1 more.
	if s.Element.Child("ChannelID") != nil {
		r[6] = byte(e.number(s.Element, "ChannelID", 16, 2) + 1) //nolint:gosec // The number of bits limits it.
	}
	if s.Element.Child("ExtenderID") != nil {
		r[7] = byte(e.number(s.Element, "ExtenderID", 16, 4) + 1) //nolint:gosec // The number of bits limits it.
	}
	e.spots[s] = e.put(otherBlock, r, nil)
	return e.spots[s]
}

// list adds an action list. With again, it adds another copy of the list and all its
// actions, names and codes.
func (e *encoder) list(ref pcf.Ref[pcf.ActionList], again bool) spot {
	l := target(e, ref)
	if l == nil {
		return spot{}
	}
	if at, ok := e.spots[l]; ok && !again {
		return at
	}
	var actions []any
	for _, a := range l.Actions {
		if a := target(e, a); a != nil && e.err == nil {
			actions = append(actions, e.action(a, again))
		}
	}
	if len(actions) > 0xffff {
		e.refuse("a list with more than 65535 actions")
	}
	r := make(record, 6)
	r.set16(0, len(actions))
	table := e.table(otherBlock, actions)
	at := spot{otherBlock, len(e.blocks[otherBlock])}
	if len(actions) == 0 {
		table = at // An empty list refers to itself.
	}
	e.put(otherBlock, r, map[int]any{2: table})
	if !again {
		e.spots[l] = at
	}
	return at
}

func (e *encoder) action(a *pcf.Action, again bool) spot {
	if at, ok := e.spots[a]; ok && !again {
		return at
	}
	r, links := make(record, 6), map[int]any{}
	r[1] = actionMark
	content := a.Element.Child(a.Kind)
	if ir := a.Element.Child("IRCODE"); ir != nil {
		content = ir.Child(a.Kind)
	}
	device := target(e, a.Device)
	switch a.Kind {
	case pcf.ActionButtonAlias:
		r[0] = 0x05
		if button := target(e, a.Button); button != nil {
			links[2] = e.put(otherBlock, make(record, 8), map[int]any{0: device, 4: button})
		}
	case pcf.ActionJump:
		r[0] = 0x0a
		if page := target(e, a.Page); page != nil {
			links[2] = e.put(otherBlock, make(record, 8), map[int]any{0: device, 4: page})
		}
	case pcf.ActionKeyAlias:
		r[0] = 0x06
		key := make(record, 6)
		key.set16(4, e.number(content, "KeyId", 10, 7))
		links[2] = e.put(otherBlock, key, map[int]any{0: device})
	case pcf.ActionDelay:
		r[0], r[1] = 0x07, delayMark
		r.set32(2, uint32(e.number(a.Element, "Delay", 10, 31))) //nolint:gosec // The number of bits limits it.
	case pcf.ActionIRCode:
		r[0] = 0x30
		code, err := a.CodeBytes()
		if err != nil || len(code) > 0xffff {
			e.refuse("an infrared code without correct bytes")
			return spot{}
		}
		target := make(record, 8, 8+len(code))
		if length := e.duration(content); length > 0 {
			target.set16(4, 0x8000)
			r[1] = timedMark
			r = append(r, 0, 0, 0, 0)
			r.set16(8, length)
		}
		target.set16(6, len(code))
		links[2] = e.put(otherBlock, append(target, code...), map[int]any{0: e.text(a.Name, again)})
	case pcf.ActionDeviceCode, pcf.ActionDatabaseCode:
		r[0] = 0x31
		if e.duration(content) > 0 {
			e.refuse("a code of a database with a duration")
		}
		if a.Kind == pcf.ActionDatabaseCode {
			r[0] = 0x33
			target := make(record, 8)
			target.set16(0, e.number(content, "UDP_FunctionID", 16, 16))
			links[2] = e.put(otherBlock, target, map[int]any{4: e.database(a.Settings)})
		}
	default:
		e.refuse("an action of an unknown kind")
	}
	at := e.put(otherBlock, r, links)
	if !again {
		e.spots[a] = at
	}
	return at
}

// duration returns how long the remote sends a code in milliseconds, or 0 for as long as the
// person presses the control.
func (e *encoder) duration(code *pcf.Element) int {
	d := code.Child("Duration")
	if d.Child("WhilePressed") != nil {
		return 0
	}
	n := e.number(d, "Duration", 10, 16)
	if n == 0 {
		e.refuse("an unknown number in Duration")
	}
	return n
}

// timers adds the table of 20 timers, which each configuration has.
func (e *encoder) timers(f *pcf.File) {
	const count, slotSize = 20, 0x20
	table, links := make(record, 2+count*slotSize), map[int]any{}
	table[0] = count
	for i := range count {
		table[2+i*slotSize] = 0x10 // A free place.
	}
	if len(f.Timers) > 1 {
		e.refuse("more than one timer")
	}
	if t := target(e, f.FirstTimer); t != nil && e.err == nil {
		r := table[2:][:slotSize]
		r[0] = 0
		e.choice(t.Element, "Active", "false")
		e.choice(t.Element, "RepeatEndDateUsed", "false")
		e.choice(t.Element, "RepeatRate", "NONE")
		e.choice(t.Element, "RepeatDays", "")
		moment := func(name, form string) time.Time {
			at, err := time.Parse(form, value(t.Element, name))
			if err != nil {
				e.refuse("an unknown value in " + name)
			}
			return at
		}
		r.setDate(2, moment("StartDate", "000;2006/01/02"))
		r.setDate(0x18, moment("RepeatEndDate", "000;2006/01/02"))
		r.setClock(6, moment("StartTime", time.TimeOnly))
		r.setClock(0x0a, moment("StopTime", time.TimeOnly))
		links = map[int]any{2 + 0x1c: e.text(t.Label, false), 2 + 0x0e: e.list(t.Start, false), 2 + 0x12: e.list(t.Stop, false)}
		e.spots[t] = spot{timerBlock, 2}
	}
	e.put(timerBlock, table, links)
}

// unused returns the number of records that nothing uses, or that only such records use.
// An empty text or list has no content to lose.
func (e *encoder) unused(f *pcf.File) int {
	count := len(f.Bitmaps) + len(f.Settings) + len(f.Actions) + len(f.ActionLists) + len(f.Strings) + len(f.Items) +
		len(f.Keys) + len(f.Pages) + len(f.Devices) + len(f.Timers) - len(e.spots)
	for _, s := range f.Strings {
		if _, ok := e.spots[s]; !ok && len(s.Raw.Value) == 0 {
			count--
		}
	}
	for _, l := range f.ActionLists {
		if _, ok := e.spots[l]; !ok && len(l.Actions) == 0 {
			count--
		}
	}
	return count
}
