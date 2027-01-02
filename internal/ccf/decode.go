package ccf

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"slices"
)

// Kinds of error that a reader of any format wraps, so that a caller can tell
// them from damage.
var (
	ErrOtherFile   = errors.New("not a Pronto configuration")
	ErrUnsupported = errors.New("not a supported remote or version")
)

// FormatError describes a value that Decode or Icon.Pixels cannot accept.
type FormatError struct {
	Offset int    // File offset of the bad value.
	Record string // Record that holds the value, with its name if it has one.
	Field  string
	Value  int64
	Reason string
}

func (e *FormatError) Error() string {
	return fmt.Sprintf("ccf: offset %d: %s: %s is %d: %s", e.Offset, e.Record, e.Field, e.Value, e.Reason)
}

type recordKind uint8

const (
	kindNone recordKind = iota
	kindHeader
	kindString
	kindIcon
	kindIRCode
	kindActionList
	kindButton
	kindFrame
	kindPanel
	kindDevice
	kindTimer
)

var kindNames = [...]string{
	kindNone: "", kindHeader: "header", kindString: "string", kindIcon: "icon",
	kindIRCode: "IR code", kindActionList: "action list", kindButton: "button",
	kindFrame: "frame", kindPanel: "panel", kindDevice: "device", kindTimer: "timer",
}

type recordSizes [kindTimer + 1]int

// fixedSizes holds the sizes in a grey file. It excludes string bytes, image
// and IR data, and list items.
var fixedSizes = recordSizes{
	kindHeader: 74, kindString: 1, kindIcon: 8, kindIRCode: 6, kindActionList: 2,
	kindButton: 38, kindFrame: 20, kindPanel: 10, kindDevice: 65, kindTimer: 30,
}

// sizesOf is fixedSizes for the form of one file. Tonto declares 69 bytes for
// the colour header without timers, but the records of real files start after 76.
func sizesOf(capability, attrPos uint32) recordSizes {
	s := fixedSizes
	s[kindHeader] = int(attrPos) + 10
	if capability == CapabilityColor {
		s[kindHeader] = int(attrPos) + 16
		s[kindButton], s[kindFrame], s[kindDevice] = 50, 23, 86
	}
	return s
}

const (
	itemSize = 9 // An action or a child.
	crcSize  = 2
	// tontoHeaderExtra is what Tonto adds to a grey header. The records of
	// ProntoEdit files start without it.
	tontoHeaderExtra = 2

	timerHeaderAttrPos = 64
	plainHeaderAttrPos = 60 // The header has no timer list.

	// prefixSize is the length of IRCode.Prefix.
	prefixSize = 6

	// udbCapability is the bit of a file with IRCode.Prefix.
	udbCapability = 0x00040000
	// unsupportedCapabilities are the colour, Marantz and UDB bits. Each one
	// changes the size of a record. CapabilityTSU2000 and CapabilityColor are
	// the only combinations that Decode knows.
	unsupportedCapabilities = 0x00000b00 | udbCapability
)

type record interface {
	decode(c *cursor)
	encode(e *encoded)
	span() Span
	setSpan(s Span)
}

func (s *Span) span() Span { return *s }

func (s *Span) setSpan(v Span) { *s = v }

type pending struct {
	record record
	cursor *cursor
}

// decoder keeps the first error and ignores later ones.
type decoder struct {
	data    []byte
	color   bool
	prefix  bool // Each infrared code has a prefix.
	sizes   recordSizes
	end     int          // Offset of the CRC. Records end before it.
	owner   []recordKind // The kind of record that covers each byte.
	objects map[int]record
	queue   []pending
	jumps   []*Action // The special jumps.
	// nested holds the links that must not form a cycle, by the offset of the
	// record that contains them.
	nested map[int][]ref
	err    error
}

// Decode reads a configuration. It returns a *FormatError for a file with a
// structural fault or an unsupported format.
func Decode(data []byte) (*File, error) {
	if err := checkFormat(data); err != nil {
		return nil, err
	}
	data = bytes.Clone(data)
	end := len(data) - crcSize
	d := &decoder{
		data:    data,
		end:     end,
		owner:   make([]recordKind, end),
		objects: map[int]record{},
		nested:  map[int][]ref{},
	}
	f := &File{data: data, StoredCRC: binary.BigEndian.Uint16(data[end:])}
	f.Header.Capability = binary.BigEndian.Uint32(data[36:])
	f.Header.attrPos = binary.BigEndian.Uint32(data[44:])
	d.color, d.prefix, d.sizes = f.HasColor(), f.HasPrefix(), sizesOf(f.Header.Capability, f.Header.attrPos)
	d.claim(Span{Length: d.sizes[kindHeader]}, kindHeader)
	f.Header.decode(&cursor{d: d, kind: kindHeader})
	// A queue keeps the stack flat when frames nest deeply.
	for len(d.queue) > 0 && d.err == nil {
		last := len(d.queue) - 1
		next := d.queue[last]
		d.queue = d.queue[:last]
		next.record.decode(next.cursor)
	}
	if d.err == nil {
		d.checkCycles()
	}
	if d.err != nil {
		return nil, d.err
	}
	// Some files name a device in a special jump, where most have 0. It is a
	// link when a device is there, and then it moves with the device.
	for _, a := range d.jumps {
		a.Device, _ = d.objects[int(a.P1)].(*Device)
	}
	f.Header.Span = d.headerSpan()
	f.Header.ReservedTail = slices.Clip(data[f.Header.attrPos+8 : f.Header.Length])
	f.Opaque = d.opaque()
	f.starts = map[int]bool{0: true}
	for start := range d.objects {
		f.starts[start] = true
	}
	return f, nil
}

func checkFormat(data []byte) error {
	fail := func(offset int, field string, value int64, format string, args ...any) error {
		return &FormatError{offset, "header", field, value, fmt.Sprintf(format, args...)}
	}
	other := func(err error) error { return fmt.Errorf("%w: %w", ErrOtherFile, err) }
	unsupported := func(err error) error { return fmt.Errorf("%w: %w", ErrUnsupported, err) }
	u32 := func(offset int) uint32 { return binary.BigEndian.Uint32(data[offset:]) }

	if len(data) >= 12 && string(data[8:12]) == "MLZO" {
		return unsupported(fail(8, "magic", int64(u32(8)), "compressed CCF is not supported"))
	}
	if len(data) < fixedSizes[kindHeader]+crcSize {
		return other(fail(0, "file size", int64(len(data)), "the file is too short for a header and a CRC"))
	}
	if string(data[8:16]) != firstMagic {
		return other(fail(8, "magic", int64(u32(8)), "this is not a CCF file"))
	}
	if string(data[32:36]) != secondMagic {
		return other(fail(32, "second magic", int64(u32(32)), "this is not a CCF file"))
	}
	capability, attrPos := u32(36), u32(44)
	if capability&unsupportedCapabilities != 0 && capability != CapabilityTSU2000 && capability != CapabilityColor {
		return unsupported(fail(36, "capability", int64(capability), "unsupported colour, Marantz or UDB model (0x%08x)", capability))
	}
	plain := attrPos == plainHeaderAttrPos &&
		(capability == earlyCapability || capability == CapabilityGrey || capability == CapabilityTSU2000 || capability == CapabilityColor)
	if attrPos != timerHeaderAttrPos && !plain {
		return unsupported(fail(44, "attribute position", int64(attrPos), "unsupported header without timers"))
	}
	if len(data) < sizesOf(capability, attrPos)[kindHeader]+crcSize {
		return fail(0, "file size", int64(len(data)), "the file is too short for a header and a CRC")
	}
	for _, offset := range []int{firstCRCPos, secondCRCPos} {
		v := int64(u32(offset))
		if offset == firstCRCPos && v == 0 {
			continue // A published transfer of an RU890 file has 0 here.
		}
		if v != int64(len(data)-crcSize) {
			return fail(offset, "CRC position", v, "does not match the file of %d bytes", len(data))
		}
	}
	return nil
}

func (d *decoder) headerSpan() Span {
	length := d.sizes[kindHeader]
	if !d.color && d.end >= length+tontoHeaderExtra && d.owner[length] == kindNone && d.owner[length+1] == kindNone {
		length += tontoHeaderExtra
		d.claim(Span{Length: length}, kindHeader)
	}
	return Span{Length: length}
}

func (d *decoder) opaque() []Span {
	var spans []Span
	for i, kind := range d.owner {
		switch {
		case kind != kindNone:
		case i > 0 && d.owner[i-1] == kindNone:
			spans[len(spans)-1].Length++
		default:
			spans = append(spans, Span{Offset: i, Length: 1})
		}
	}
	return spans
}

func (d *decoder) claim(s Span, kind recordKind) {
	for i := range s.Length {
		d.owner[s.Offset+i] = kind
	}
}

// ref is a pointer field that is not yet resolved.
type ref struct {
	owner  *cursor
	offset int
	field  string
	target uint32
}

func (r ref) fail(format string, args ...any) {
	r.owner.fail(r.offset, r.field, int64(r.target), format, args...)
}

// load returns the object at the target of r, or nil for a null pointer. A new
// object is only placed here, and the queue decodes its fields later.
func load[T any, P interface {
	*T
	record
}](r ref, kind recordKind) P {
	d := r.owner.d
	if r.target == 0 || d.err != nil {
		return nil
	}
	if int64(r.target) >= int64(len(d.data)) {
		r.fail("target is outside the file of %d bytes", len(d.data))
		return nil
	}
	start := int(r.target)
	if known, ok := d.objects[start]; ok {
		object, ok := known.(P)
		if !ok {
			r.fail("target is used as %s and as %s", kindNames[d.owner[start]], kindNames[kind])
		}
		return object
	}
	c := &cursor{d: d, kind: kind, start: start, pos: start}
	span, ok := d.place(r, c)
	if !ok {
		return nil
	}
	object := P(new(T))
	object.setSpan(span)
	c.end = start + span.Length
	d.objects[start] = object
	if kind == kindString {
		// Names must be ready at once, because errors use them.
		object.decode(c)
	} else {
		d.queue = append(d.queue, pending{object, c})
	}
	return object
}

// place measures the record that c points to and claims its bytes. Claiming
// before decoding limits the total work to the size of the file.
func (d *decoder) place(r ref, c *cursor) (Span, bool) {
	fixed := d.sizes[c.kind]
	if c.start < d.sizes[kindHeader] {
		r.fail("target is inside the header")
		return Span{}, false
	}
	if !d.fits(r, c, fixed) {
		return Span{}, false
	}
	length := d.measure(c, fixed)
	if d.err != nil || !d.fits(r, c, length) {
		return Span{}, false
	}
	span := Span{Offset: c.start, Length: length}
	for _, kind := range d.owner[c.start : c.start+length] {
		if kind != kindNone {
			r.fail("target %s of %d bytes overlaps another record (%s)", kindNames[c.kind], length, kindNames[kind])
			return Span{}, false
		}
	}
	d.claim(span, c.kind)
	return span, true
}

func (d *decoder) fits(r ref, c *cursor, length int) bool {
	if length > d.end-c.start {
		r.fail("target %s of %d bytes runs past the end of the data at %d", kindNames[c.kind], length, d.end)
		return false
	}
	return true
}

func (d *decoder) measure(c *cursor, fixed int) int {
	switch c.kind {
	case kindString:
		return fixed + int(d.data[c.start])
	case kindIcon, kindIRCode:
		size := int(binary.BigEndian.Uint16(d.data[c.start:]))
		if size < fixed {
			c.fail(c.start, "size", int64(size), "smaller than the %d bytes before the data", fixed)
		}
		return size
	case kindActionList, kindFrame, kindPanel:
		// The two counts are the last fixed fields of all three records.
		at := c.start + fixed - 2
		count1, count2 := d.data[at], d.data[at+1]
		if count1 != count2 {
			c.fail(at+1, "second count", int64(count2), "does not match the first count %d", count1)
		}
		return fixed + int(count1)*itemSize
	default:
		return fixed
	}
}

// checkCycles walks the lists and the nested frames depth first.
func (d *decoder) checkCycles() {
	type visit struct{ record, next int }
	const active, done = 1, 2
	state := map[int]int{}
	for _, start := range slices.Sorted(maps.Keys(d.nested)) {
		if state[start] != 0 {
			continue
		}
		state[start] = active
		stack := []visit{{record: start}}
		for len(stack) > 0 {
			top := &stack[len(stack)-1]
			links := d.nested[top.record]
			if top.next == len(links) {
				state[top.record] = done
				stack = stack[:len(stack)-1]
				continue
			}
			link := links[top.next]
			top.next++
			target := int(link.target)
			switch state[target] {
			case active:
				link.fail("target closes a cycle")
				return
			case done:
			default:
				state[target] = active
				stack = append(stack, visit{record: target})
			}
		}
	}
}
