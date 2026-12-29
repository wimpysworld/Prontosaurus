package ccf

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"slices"
)

const (
	firstMagic  = "@\xa5Z@_CCF"
	secondMagic = "CCF\x00"

	firstCRCPos  = 16
	secondCRCPos = 40
)

// encoded holds the bytes of one record until every record has an offset.
type encoded struct {
	record record
	kind   recordKind
	color  bool // The file is for a colour remote.
	prefix bool // Each infrared code has a prefix.
	offset int
	buf    []byte
	links  []link
	// unread holds stored values that can be pointers and that the model does
	// not explain.
	unread []uint32
}

// link is a pointer field that waits for the offset of its target.
type link struct {
	at     int
	target record
	kind   recordKind
	flags  uint32
}

func (e *encoded) u8(v uint8)   { e.buf = append(e.buf, v) }
func (e *encoded) u16(v uint16) { e.buf = binary.BigEndian.AppendUint16(e.buf, v) }
func (e *encoded) u32(v uint32) { e.buf = binary.BigEndian.AppendUint32(e.buf, v) }

func (e *encoded) colors(c Color) {
	if e.color {
		e.u32(c.Raw)
	} else {
		e.u8(uint8(c.Raw)) //nolint:gosec // Decode read one byte.
	}
}

// size8 and size16 write a length or a count.
func (e *encoded) size8(n int)  { e.u8(uint8(n)) }   //nolint:gosec // Validate limits n.
func (e *encoded) size16(n int) { e.u16(uint16(n)) } //nolint:gosec // Validate limits n.

func (e *encoded) unreadValue(v uint32) {
	if v != 0 {
		e.unread = append(e.unread, v)
	}
	e.u32(v)
}

func pointer[T any, P interface {
	*T
	record
}](e *encoded, target P, kind recordKind, flags uint32) {
	if target != nil {
		e.links = append(e.links, link{len(e.buf), target, kind, flags})
	}
	e.u32(flags)
}

func (e *encoded) string(s *String)         { pointer(e, s, kindString, 0) }
func (e *encoded) icon(i *Icon)             { pointer(e, i, kindIcon, 0) }
func (e *encoded) irCode(i *IRCode)         { pointer(e, i, kindIRCode, 0) }
func (e *encoded) actionList(l *ActionList) { pointer(e, l, kindActionList, 0) }
func (e *encoded) button(b *Button)         { pointer(e, b, kindButton, 0) }
func (e *encoded) frame(f *Frame)           { pointer(e, f, kindFrame, 0) }
func (e *encoded) panel(p *Panel)           { pointer(e, p, kindPanel, 0) }
func (e *encoded) device(d *Device)         { pointer(e, d, kindDevice, 0) }
func (e *encoded) timer(t *Timer)           { pointer(e, t, kindTimer, 0) }

// encode returns the bytes of the file. It fails when it must move records in
// a file with data that can hold offsets it does not know. Call it only for a
// file that passes the limits in Validate.
func (f *File) encode() ([]byte, error) {
	header := &encoded{record: &f.Header, kind: kindHeader, color: f.HasColor(), prefix: f.HasPrefix()}
	items := []*encoded{header}
	index := map[record]*encoded{&f.Header: header}
	for i := 0; i < len(items); i++ {
		item := items[i]
		item.offset = item.record.span().Offset
		item.record.encode(item)
		for _, l := range item.links {
			if index[l.target] == nil {
				target := &encoded{record: l.target, kind: l.kind, color: header.color, prefix: header.prefix}
				index[l.target] = target
				items = append(items, target)
			}
		}
	}

	out := slices.Clone(f.data[:max(0, len(f.data)-crcSize)]) // New has no data.
	if !f.keepsLayout(items) {
		if err := f.checkMovable(items); err != nil {
			return nil, err
		}
		out = f.moveRecords(items)
	}
	for _, item := range items {
		copy(out[item.offset:], item.buf)
		for _, l := range item.links {
			target := uint32(index[l.target].offset) //nolint:gosec // The size check in Validate limits offsets.
			binary.BigEndian.PutUint32(out[item.offset+l.at:], target|l.flags)
		}
	}
	end := uint32(len(out)) //nolint:gosec // The size check in Validate limits offsets.
	if !f.Header.noFirstCRCPos {
		binary.BigEndian.PutUint32(out[firstCRCPos:], end)
	}
	binary.BigEndian.PutUint32(out[secondCRCPos:], end)
	return binary.BigEndian.AppendUint16(out, CRC16(out)), nil
}

// keepsLayout reports whether every record still fits its place in the file.
func (f *File) keepsLayout(items []*encoded) bool {
	for i, item := range items {
		if (i > 0 && item.offset == 0) || len(item.buf) != item.record.span().Length {
			return false
		}
	}
	return len(items) == len(f.starts)
}

func (f *File) checkMovable(items []*encoded) error {
	for _, s := range f.Opaque {
		if !f.isPadding(s) {
			return fmt.Errorf("the file has %d bytes of unknown data at offset %d, and this edit moves the data around them", s.Length, s.Offset)
		}
	}
	for _, item := range items {
		for _, v := range item.unread {
			if f.starts[int(v)] {
				return fmt.Errorf("an action in the %s at offset %d has an unknown link to offset %d, and this edit moves the data", kindNames[item.kind], item.offset, v)
			}
		}
	}
	return nil
}

func (f *File) isPadding(s Span) bool {
	return s.Length == 1 && (f.data[s.Offset] == 0 || f.data[s.Offset] == 0xff)
}

// placement is the order of the record kinds in a ProntoEdit file.
var placement = [...]int{
	kindHeader: 0, kindIcon: 1, kindString: 2, kindTimer: 3, kindIRCode: 4, kindActionList: 5,
	kindButton: 6, kindFrame: 7, kindPanel: 8, kindDevice: 9,
}

// moveRecords gives each record a new offset and returns an output of the new
// size, filled with padding. Existing records keep their order.
func (f *File) moveRecords(items []*encoded) []byte {
	var order, added []*encoded
	for i, item := range items {
		if i > 0 && item.offset == 0 {
			added = append(added, item)
		} else {
			order = append(order, item)
		}
	}
	slices.SortStableFunc(order, func(a, b *encoded) int { return cmp.Compare(a.offset, b.offset) })
	slices.SortStableFunc(added, func(a, b *encoded) int { return cmp.Compare(placement[a.kind], placement[b.kind]) })
	for start := 0; start < len(added); {
		end := start + 1
		for end < len(added) && added[end].kind == added[start].kind {
			end++
		}
		at := len(order)
		for placement[order[at-1].kind] > placement[added[start].kind] {
			at--
		}
		order = slices.Insert(order, at, added[start:end]...)
		start = end
	}

	position := 0
	for _, item := range order {
		switch item.kind {
		case kindIcon:
			position += position % 2
		case kindIRCode, kindButton: // Real colour files have these at odd offsets too.
			if !item.color {
				position += position % 2
			}
		}
		item.offset = position
		position += len(item.buf)
	}
	out := make([]byte, position+position%2)
	if n := len(f.Opaque); n > 0 {
		pad := f.data[f.Opaque[n-1].Offset]
		for i := range out {
			out[i] = pad
		}
	}
	return out
}

func (h *Header) encode(e *encoded) {
	e.string(h.Version)
	e.u32(h.Reserved1)
	e.buf = append(e.buf, firstMagic...)
	if h.noFirstCRCPos {
		e.u32(0)
	} else {
		e.u32(h.CRCPos)
	}
	e.u16(h.Year)
	e.u8(h.Month)
	e.u8(h.Day)
	e.u8(h.Reserved2)
	e.u8(h.Hour)
	e.u8(h.Minute)
	e.u8(h.Second)
	e.u32(h.Reserved3)
	e.buf = append(e.buf, secondMagic...)
	e.u32(h.Capability)
	e.u32(h.CRCPos)
	e.u32(h.attrPos)
	e.device(h.FirstHome)
	e.device(h.FirstDevice)
	e.device(h.FirstMacro)
	if h.attrPos == timerHeaderAttrPos { // Validate refuses a timer in another file.
		e.timer(h.FirstTimer)
	}
	e.u32(h.Attributes)
	e.panel(h.MacroPanel)
	e.buf = append(e.buf, h.ReservedTail...)
}

func (s *String) encode(e *encoded) {
	e.size8(len(s.Raw))
	e.buf = append(e.buf, s.Raw...)
}

func (i *Icon) encode(e *encoded) {
	e.size16(fixedSizes[kindIcon] + len(i.Data))
	e.u16(i.Width)
	e.u16(i.Height)
	e.u16(i.Type)
	e.buf = append(e.buf, i.Data...)
}

func (i *IRCode) encode(e *encoded) {
	data := i.stored(e.prefix)
	e.size16(fixedSizes[kindIRCode] + len(data))
	e.string(i.Name)
	e.buf = append(e.buf, data...)
}

func (d *Device) encode(e *encoded) {
	e.device(d.Next)
	e.string(d.Name)
	e.icon(d.IconUnselected)
	e.icon(d.IconSelected)
	e.actionList(d.Actions)
	keys := d.Keys[:KeyFarLeft]
	if e.color {
		keys = d.Keys[:]
	}
	for _, key := range keys {
		e.actionList(key)
	}
	e.u32(d.Reserved)
	e.string(d.LeftKeyName)
	e.string(d.RightKeyName)
	if e.color {
		e.string(d.FarLeftKeyName)
		e.string(d.FarRightKeyName)
	}
	e.panel(d.FirstPanel)
	e.u8(d.Attributes)
	if e.color {
		e.u8(d.RFExtender)
		e.u32(d.Reserved2)
	}
}

func (p *Panel) encode(e *encoded) {
	var flags uint32
	if p.Hidden {
		flags = hiddenPanel
	}
	e.panel(p.Next)
	pointer(e, p.Name, kindString, flags)
	e.children(p.Children)
}

func (f *Frame) encode(e *encoded) {
	e.u16(f.Width)
	e.u16(f.Height)
	e.string(f.Name)
	e.icon(f.Icon)
	e.u32(f.Reserved)
	e.u8(f.Font)
	e.colors(f.Colors)
	e.children(f.Children)
}

func (e *encoded) children(children []Child) {
	e.size8(len(children))
	e.size8(len(children))
	for i := range children {
		c := &children[i]
		e.u16(uint16(c.X)) //nolint:gosec // The file stores signed positions.
		e.u16(uint16(c.Y)) //nolint:gosec // The file stores signed positions.
		if c.Type == ChildFrame {
			e.frame(c.Frame)
		} else {
			e.button(c.Button)
		}
		e.u8(c.Type)
	}
}

func (b *Button) encode(e *encoded) {
	e.u16(b.Width)
	e.u16(b.Height)
	e.actionList(b.Actions)
	e.string(b.Name)
	e.string(b.IDTag)
	e.u8(b.Font)
	e.u8(b.Reserved)
	for _, s := range b.States {
		e.icon(s.Icon)
	}
	for _, s := range b.States {
		e.colors(s.Colors)
	}
}

func (l *ActionList) encode(e *encoded) {
	e.size8(len(l.Actions))
	e.size8(len(l.Actions))
	for i := range l.Actions {
		e.action(&l.Actions[i])
	}
}

func (t *Timer) encode(e *encoded) {
	e.timer(t.Next)
	e.u8(t.StartDays)
	e.u8(t.Reserved1)
	e.u16(t.StartTime)
	e.u8(t.EndDays)
	e.u8(t.Reserved2)
	e.u16(t.EndTime)
	e.action(&t.StartAction)
	e.action(&t.EndAction)
}

func (e *encoded) action(a *Action) {
	e.u8(a.Type)
	switch a.Type {
	case ActionIRCode:
		e.unreadValue(a.P1)
		e.irCode(a.IRCode)
	case ActionTimer:
		e.unreadValue(a.P1)
		e.timer(a.Timer)
	case ActionButtonAlias:
		e.device(a.Device)
		e.button(a.Button)
	case ActionJump, ActionMarantzJump:
		if a.IsSpecialJump() {
			if a.Device != nil {
				e.device(a.Device)
			} else {
				e.unreadValue(a.P1)
			}
			e.u32(a.P2)
			return
		}
		e.device(a.Device)
		e.panel(a.Panel)
	case ActionKeyAlias, ActionDeviceAlias:
		e.device(a.Device)
		e.u32(a.P2)
	case ActionDelay, ActionBeep:
		e.u32(a.P1)
		e.u32(a.P2)
	default:
		e.unreadValue(a.P1)
		e.unreadValue(a.P2)
	}
}
