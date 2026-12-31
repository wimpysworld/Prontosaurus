// Package ngdata converts the raw configuration data of a Pronto NG remote, as Back
// Up saves it, to a Pronto NG (PCF) archive, and such an archive to raw data.
//
// The data is one block of records that refer to each other by offset. A grey and a
// colour remote have the same records with two layouts. The README of the test data
// records the meaning of each field and its evidence.
//
// Convert and Encode refuse each part whose meaning has no clear evidence. No note, and
// no error about such a part, quotes text from the data.
package ngdata

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/archive"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

const (
	headerSize = 0x38 // Of the header that only colour data has.
	rootSize   = 0x40

	greyVersion   = 2
	colourVersion = 3

	// maxRecords is the limit of package pcf. The largest real data has about 10,000.
	maxRecords = 100_000
)

var (
	colourStart = []byte("SEGHEAD")
	// colourTag tells a configuration from the infrared code database of the remote.
	colourTag = []byte("CF1")
	rootStart = []byte("PCCF")
)

// Is reports whether the data starts as the configuration of a grey or a colour
// remote. It does not check the rest.
func Is(data []byte) bool {
	if len(data) < rootSize {
		return false
	}
	return bytes.HasPrefix(data, rootStart) && data[9] == greyVersion ||
		bytes.HasPrefix(data, colourStart) && bytes.HasPrefix(data[8:], colourTag)
}

// kind is a table of the PCF file.
type kind int

const (
	bitmaps kind = iota
	settings
	actions
	lists
	texts
	items
	keys
	pages
	devices
	timers
	kinds
)

// names holds the elements of each table and of its records.
var names = [kinds]struct{ table, record string }{
	{"Bitmaps", "BITMAP"},
	{"ModuleExtDatas", "MODULEEXTDATA"},
	{"Actions", "ACTION"},
	{"ActionLists", "ACTIONLIST"},
	{"Strings", "STRING"},
	{"Items", "ITEM"},
	{"Keys", "KEY"},
	{"Pages", "PAGE"},
	{"Modules", "MODULE"},
	{"UserTimers", "USERTIMER"},
}

// place is a record in the data.
type place struct {
	kind kind
	at   uint32
}

type converter struct {
	data []byte // From the root record to the end of the last record.
	grey bool
	err  error // The first error. The reads after it return zeros.
	// checks is for Check, which goes on after an unsupported part.
	checks bool

	ids     map[place]int // The id of each record that the walk has met.
	queue   []place       // The records without a text yet.
	tables  [kinds]strings.Builder
	last    [kinds]int // The highest id.
	images  []*pcf.Member
	written int // The size of the texts.
	pixels  int // The size of the images, or more.
	lost    int // The disabled keys with a stored label, system function or action.
}

// Convert returns the PCF archive of the raw data, and notes about what it left
// out. The type is that of the archive comment, such as "007". The data does not
// tell it, so the caller chooses one of the same family.
func Convert(data []byte, typ string) (converted []byte, notes []string, err error) {
	c := &converter{ids: map[place]int{}}
	c.open(data)
	if c.err == nil && (pcf.Variant{Type: typ}).Grey() != c.grey {
		family := "colour"
		if c.grey {
			family = "grey"
		}
		return nil, nil, fmt.Errorf("the data comes from a %s remote, and the chosen model is of another kind", family)
	}
	text := c.document()
	if c.err != nil {
		return nil, nil, c.err
	}
	if converted, err = pcf.Build(typ, text, c.images); err != nil {
		return nil, nil, err
	}
	// It refuses a type that no remote has, and pages or devices in a loop.
	if _, err := pcf.Decode(converted); err != nil {
		return nil, nil, fmt.Errorf("the data gives no correct configuration: %w", err)
	}
	switch c.lost {
	case 0:
	case 1:
		notes = append(notes, "1 disabled key has a stored label, function or action. The converted file does not have it.")
	default:
		notes = append(notes, fmt.Sprintf("%d disabled keys have a stored label, function or action. The converted file does not have them.", c.lost))
	}
	return converted, notes, nil
}

// Check returns an error for data with a wrong offset or size. Convert stops at the
// first part that it does not know, but Check accepts it and looks at the others.
func Check(data []byte) error {
	c := &converter{ids: map[place]int{}, checks: true}
	c.open(data)
	if c.err == nil {
		c.document()
	}
	return c.err
}

func (c *converter) fail(err error) {
	if c.err == nil {
		c.err = err
	}
}

func (c *converter) damaged(reason string) {
	c.fail(errors.New("the data is damaged: " + reason))
}

// Unsupported is the error about a part that Convert or Encode does not know. The data is not
// damaged.
type Unsupported string

func (e Unsupported) Error() string { return string(e) }

// refuse names a part whose meaning no real file shows.
func (c *converter) refuse(part string) {
	if c.checks {
		return
	}
	c.fail(Unsupported("the configuration has " + part + ", which Prontosaurus cannot convert yet"))
}

// open checks the header and the size, and selects the family.
func (c *converter) open(data []byte) {
	if !Is(data) {
		c.fail(errors.New("the data is not the configuration of a Pronto NG remote"))
		return
	}
	version := byte(greyVersion)
	c.grey = bytes.HasPrefix(data, rootStart)
	if !c.grey {
		version = colourVersion
		header := data[:headerSize]
		if len(data) < headerSize+rootSize || sum(header[:7])&0xff != uint16(header[7]) || sum(header[8:15])&0xff != uint16(header[15]) ||
			sum(header[:0x35]) != binary.LittleEndian.Uint16(header[0x35:]) || header[0x2c] != headerSize {
			c.damaged("the check sums of its header are not correct")
			return
		}
		if uint64(binary.LittleEndian.Uint32(header[0x2d:])) > uint64(len(data)) {
			c.damaged("it is not complete")
			return
		}
		data = data[headerSize:]
	}
	c.data = data
	root := c.record(0, rootSize)
	size := root.u32(0x3a)
	if !bytes.HasPrefix(root, rootStart) || root[9] != version || root.u32(0x0a) != 0x89ab {
		c.damaged("its first record is not correct")
		return
	}
	if uint64(size) > uint64(len(data)) || size < rootSize {
		c.damaged("it is not complete")
		return
	}
	// Back Up adds one byte to the data of a grey remote.
	c.data = data[:size]
	rest := data[size:]
	if size%2 == 1 && len(rest) > 0 && rest[0] == 0 {
		rest = rest[1:]
	}
	if slices.ContainsFunc(rest, func(b byte) bool { return b != 0xff }) {
		c.refuse("extra data after its end, such as from a change on the remote")
	}
	if c.record(root.u32(0x12), 0x20).u32(0x14) != size {
		c.damaged("the two copies of its size are different")
	}
}

func sum(data []byte) uint16 {
	var total uint16
	for _, b := range data {
		total += uint16(b)
	}
	return total
}

// bytes returns a range of the data, or nil when a part of it is outside.
func (c *converter) bytes(at uint32, n int) []byte {
	if c.err != nil {
		return nil
	}
	if uint64(at)+uint64(n) > uint64(len(c.data)) { //nolint:gosec // No caller has a negative length.
		c.damaged("a record is outside of it")
		return nil
	}
	return c.data[at:][:n]
}

type record []byte

func (r record) u16(at int) int    { return int(binary.LittleEndian.Uint16(r[at:])) }
func (r record) s16(at int) int    { return int(int16(binary.LittleEndian.Uint16(r[at:]))) } //nolint:gosec // The data has signed values.
func (r record) u32(at int) uint32 { return binary.LittleEndian.Uint32(r[at:]) }

// record returns a record of a fixed size. It has zeros after an error.
func (c *converter) record(at uint32, n int) record {
	if data := c.bytes(at, n); data != nil {
		return data
	}
	return make(record, n)
}

// table returns the offsets in a table.
func (c *converter) table(at uint32, count int) []uint32 {
	if count == 0 {
		return nil
	}
	data := record(c.bytes(at, 4*count))
	list := make([]uint32, len(data)/4)
	for i := range list {
		list[i] = data.u32(4 * i)
	}
	return list
}

// id returns the id of a record. All references to one record get the same id.
func (c *converter) id(k kind, at uint32) int {
	p := place{k, at}
	if id := c.ids[p]; id != 0 {
		return id
	}
	if len(c.ids) == maxRecords {
		c.fail(fmt.Errorf("the configuration has more than %d records", maxRecords))
	}
	if c.err != nil {
		return 0
	}
	c.last[k]++
	c.ids[p] = c.last[k]
	c.queue = append(c.queue, p)
	return c.last[k]
}

func (c *converter) ref(name string, k kind, at uint32) string {
	if at == 0 {
		c.damaged("it refers to a record that it does not have")
	}
	return fmt.Sprintf("<%s id=\"%d\"/>\n", name, c.id(k, at))
}

// optional returns no reference for the offset 0.
func (c *converter) optional(name string, k kind, at uint32) string {
	if at == 0 {
		return ""
	}
	return c.ref(name, k, at)
}

func (c *converter) refs(name string, k kind, list []uint32) string {
	var out strings.Builder
	for _, at := range list {
		out.WriteString(c.ref(name, k, at))
	}
	return out.String()
}

// document returns the text of ConfigEdit.xml.
func (c *converter) document() string {
	root := c.record(0, rootSize)
	mode := "STANDARD"
	if root[0x3e] == 1 {
		mode = "ADVANCED"
	}
	flags := c.record(root.u32(0x16), 10)
	if flags.u16(0)&^0xc002 != 0 || flags.u16(2) != 0 || flags.u16(4) != 0 || flags.u16(6) != 0 {
		c.refuse("settings with an unknown meaning")
	}

	// The devices of a chain get their ids first, in the order of the chain.
	home, first, template, system := root.u32(0x22), root.u32(0x2a), root.u32(0x32), root.u32(0x26)
	for _, at := range []uint32{home, first, template, system} {
		for at != 0 && c.err == nil && c.ids[place{devices, at}] == 0 {
			c.id(devices, at)
			at = c.record(at, 0x2c).u32(0x0a)
		}
	}
	timer := c.timer(root.u32(0x2e))
	user := fmt.Sprintf("<SETTINGS>\n<CFReadOnly>%t</CFReadOnly>\n<CFModified>%t</CFModified>\n</SETTINGS>\n", flags.u16(0)&2 != 0, flags.u16(0)&0x8000 != 0) +
		c.ref("SystemModule", devices, system) + c.ref("Home", devices, home) + c.optional("Device", devices, first) +
		c.optional("TemplateModule", devices, template) + c.optional("UserTimer", timers, timer)

	for len(c.queue) > 0 && c.err == nil {
		p := c.queue[0]
		c.queue = c.queue[1:]
		text := c.text(p)
		if c.written += len(text) + 64; c.written > archive.MaxXMLSize { // 64 is for the element around it.
			c.fail(fmt.Errorf("the configuration needs more than %d MiB of text", archive.MaxXMLSize>>20))
		}
		fmt.Fprintf(&c.tables[p.kind], "<%s id=\"%d\">\n%s</%[1]s>\n", names[p.kind].record, c.ids[p], text)
	}
	if c.err != nil {
		return ""
	}

	var out strings.Builder
	fmt.Fprintf(&out, "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<ConfigurationFile Mode=\"%s\" Version = \"3\">\n<UserComments></UserComments>\n", mode)
	for k, name := range names {
		space := ""
		if kind(k) == texts {
			space = ` xml:space="preserve"`
		}
		if kind(k) != timers || timer != 0 { // Only a file with a timer has this table.
			fmt.Fprintf(&out, "<%s%s>\n%s</%[1]s>\n", name.table, space, c.tables[k].String())
		}
	}
	out.WriteString("<Roots>\n<ROOT>\n<OEMID>PHILIPS</OEMID>\n<ProductID></ProductID>\n<UserCF>\n" + user + "</UserCF>\n</ROOT>\n</Roots>\n</ConfigurationFile>\n")
	return out.String()
}

// text returns the content of the XML element of a record.
func (c *converter) text(p place) string {
	switch p.kind {
	case bitmaps:
		return c.bitmap(p.at)
	case settings:
		return c.settings(p.at)
	case actions:
		return c.action(p.at)
	case lists:
		list := c.record(p.at, 6) // An empty list refers to itself.
		return c.refs("Action", actions, c.table(list.u32(2), list.u16(0)))
	case texts:
		size := int(c.record(p.at, 2)[0])
		text := c.record(p.at, size+3)
		if text[1] != 0x14 || text[size+2] != 0 {
			c.damaged("a text is not correct")
		}
		return "<Value>" + pcf.Escape(text[2:size+2]) + "</Value>\n"
	case items:
		return c.item(p.at)
	case keys:
		return c.key(p.at)
	case pages:
		return c.page(p.at)
	case devices:
		return c.device(p.at)
	case timers:
		return c.timerText(p.at)
	}
	return ""
}

func (c *converter) device(at uint32) string {
	r := c.record(at, 0x2c)
	if r[1] != 0x82 {
		c.damaged("a device is not correct")
	}
	if r[0]&^0x10 != 0 || r[0x1f] != 0 || r.u32(0x28) != 0 {
		c.refuse("a device with an unknown setting")
	}
	if r.u32(0x12) != 0 {
		c.refuse("a device with an image")
	}
	return fmt.Sprintf("<Position>\n%d %d</Position>\n<Dimension>\n%d %d</Dimension>\n<Hidden>%t</Hidden>\n",
		r.s16(8), r.s16(6), r.s16(4), r.s16(2), r[0]&0x10 != 0) +
		c.optional("Name", texts, r.u32(0x0e)) + c.optional("FirstPage", pages, r.u32(0x1a)) +
		c.optional("Next", devices, r.u32(0x0a)) + c.optional("ModuleExtData", settings, r.u32(0x24)) +
		c.optional("ActionList", lists, r.u32(0x16)) + c.refs("Key", keys, c.table(r.u32(0x20), int(r[0x1e])))
}

func (c *converter) page(at uint32) string {
	r := c.record(at, 0x1c)
	switch {
	case r[1] != 0x42:
		c.damaged("a page is not correct")
	case r[0]&^8 != 0 || r.u32(6) != 0 || r.u32(0x18) != 0:
		c.refuse("a page with an unknown setting")
	case r[0x0a] != 0:
		c.refuse("a page with its own keys")
	}
	return c.optional("Name", texts, r.u32(0x14)) + fmt.Sprintf("<Hidden>%t</Hidden>\n", r[0] != 0) +
		c.refs("Item", items, c.table(r.u32(0x0c), int(r[0x0b]))) + c.optional("Next", pages, r.u32(2))
}

func (c *converter) settings(at uint32) string {
	r := c.record(at, 8)
	if r[6] > 4 || r[7] > 16 {
		c.refuse("an unknown radio channel or extender")
	}
	if r[1] != 0 {
		c.refuse("a code database with an unknown setting")
	}
	text := fmt.Sprintf("<UDP_RCSDeviceID>%x</UDP_RCSDeviceID>\n<UDP_RCSCodeSetID>%x</UDP_RCSCodeSetID>\n<UDP_RCSBrandID>%x</UDP_RCSBrandID>\n",
		r[0], r.u16(2), r.u16(4))
	// The data has 0 for no value, and 1 more than each value.
	if r[6] != 0 {
		text += fmt.Sprintf("<ChannelID>%x</ChannelID>\n", r[6]-1)
	}
	if r[7] != 0 {
		text += fmt.Sprintf("<ExtenderID>%x</ExtenderID>\n", r[7]-1)
	}
	return text
}

func (c *converter) key(at uint32) string {
	mark := c.record(at, 2)[1]
	firm := mark&^3 == 0x34
	if !firm && mark&^3 != 0x38 {
		c.damaged("a key is not correct")
		return ""
	}
	// Bit 1 of the mark tells that a grey key has the field for disabled keys.
	size, target, flag := 8, 4, 0
	if firm {
		size, target = 12, 8
	}
	if c.grey {
		size, flag = size+4, 2
	}
	if int(mark&3) != flag {
		c.refuse("a key with an unknown setting")
	}
	r := c.record(at, size)
	id, disabled := int(r[0]&0x3f), r[0]&0x40 != 0
	if c.grey {
		id, disabled = int(r[0]&0x7f), r.u16(size-2) == 1
		if r.u16(size-2) > 1 {
			c.refuse("a key with an unknown setting")
		}
	}

	system, use := r[0]&0x80 != 0, ""
	switch {
	case disabled:
		list, label := r.u32(target), uint32(0)
		if firm {
			label = r.u32(4)
		}
		if system || list != 0 && c.record(list, 6).u16(0) > 0 || label != 0 && c.record(label, 1)[0] > 0 {
			c.lost++
		}
	case system:
		use = fmt.Sprintf("<GID>%x</GID>\n", r.u16(target))
	default:
		use = c.optional("KeyActionList", lists, r.u32(target))
	}
	number := fmt.Sprintf("<KeyID>%d</KeyID>\n", id)
	if firm {
		if r.u16(2) != 0 {
			c.refuse("a key with an unknown setting")
		}
		if !disabled {
			use = c.optional("Label", texts, r.u32(4)) + use
		}
		return "<FIRMKEY>\n" + use + "</FIRMKEY>\n" + number
	}
	return "<HARDKEY>\n" + use + "</HARDKEY>\n" + number + function(r.u16(2), system)
}

// function returns the function in the code database of the device. In real files,
// a control with a system function has it only when it is not 0.
func function(id int, system bool) string {
	if system && id == 0 {
		return ""
	}
	return fmt.Sprintf("<UDP_FunctionID>%x</UDP_FunctionID>\n", id)
}

// timer returns the offset of the timer in the table of timers, or 0.
func (c *converter) timer(table uint32) uint32 {
	const slotSize = 0x20
	if table == 0 {
		return 0
	}
	found := uint32(0)
	count := uint32(c.record(table, 2)[0])
	if count > 20 {
		c.damaged("it has too many timers")
		return 0
	}
	for i := range count {
		at := table + 2 + i*slotSize
		switch free := c.record(at, slotSize)[0]&0x10 != 0; {
		case free || c.err != nil:
		case found != 0:
			c.refuse("more than one timer")
		default:
			found = at
		}
	}
	return found
}

func (c *converter) timerText(at uint32) string {
	r := c.record(at, 0x20)
	unknown := r.u16(0) != 0 || r.u16(0x16) != 0 // Its dates can have another form.
	if unknown {
		c.refuse("a timer that is active or that repeats")
	}
	date := func(at int) string {
		year, month, day := r.u16(at), r.u16(at+2)>>6, r.u16(at+2)&63
		if year > 0x1fff {
			c.refuse("a timer with a day of the week")
		} else if !unknown && (year > 9999 || month < 1 || month > 12 || day < 1 || day > 31) {
			c.damaged("the date of a timer is not correct")
		}
		return fmt.Sprintf("000;%04d/%02d/%02d", year, month, day)
	}
	clock := func(at int) string {
		hour, minute, second := r.u16(at), r.u16(at+2)>>10, r.u16(at+2)>>4&63
		if !unknown && (hour > 23 || minute > 59 || second > 59) {
			c.damaged("the time of a timer is not correct")
		}
		return fmt.Sprintf("%02d:%02d:%02d", hour, minute, second)
	}
	return fmt.Sprintf("<StartTime>%s</StartTime>\n<StopTime>%s</StopTime>\n<StartDate>%s</StartDate>\n<RepeatEndDate>%s</RepeatEndDate>\n",
		clock(6), clock(0x0a), date(2), date(0x18)) +
		"<RepeatEndDateUsed>false</RepeatEndDateUsed>\n<RepeatRate>NONE</RepeatRate>\n<RepeatDays></RepeatDays>\n" +
		c.optional("Label", texts, r.u32(0x1c)) + c.optional("StartActionList", lists, r.u32(0x0e)) +
		c.optional("StopActionList", lists, r.u32(0x12)) + "<Active>false</Active>\n"
}
