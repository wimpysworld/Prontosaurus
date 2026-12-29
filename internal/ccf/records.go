package ccf

import (
	"encoding/binary"
	"fmt"
)

// cursor reads the fields of one record. The record's bytes are already
// checked against the end of the file.
type cursor struct {
	d     *decoder
	kind  recordKind
	name  *String
	start int
	pos   int
	end   int
}

func (c *cursor) fail(offset int, field string, value int64, format string, args ...any) {
	if c.d.err != nil {
		return
	}
	label := kindNames[c.kind]
	if c.name != nil {
		label = fmt.Sprintf("%s %q", label, c.name.Text())
	}
	c.d.err = &FormatError{offset, label, field, value, fmt.Sprintf(format, args...)}
}

func (c *cursor) u8() uint8 {
	c.pos++
	return c.d.data[c.pos-1]
}

func (c *cursor) u16() uint16 {
	c.pos += 2
	return binary.BigEndian.Uint16(c.d.data[c.pos-2:])
}

func (c *cursor) u32() uint32 {
	c.pos += 4
	return binary.BigEndian.Uint32(c.d.data[c.pos-4:])
}

func (c *cursor) color() Color {
	if c.d.color {
		return Color{Raw: c.u32(), Indexed: true}
	}
	return Color{Raw: uint32(c.u8())}
}

// rest returns the remaining bytes, without spare capacity, so that an append
// by a caller cannot change the next record.
func (c *cursor) rest() []byte {
	return c.d.data[c.pos:c.end:c.end]
}

func (c *cursor) ref(field string) ref {
	offset := c.pos
	return ref{owner: c, offset: offset, field: field, target: c.u32()}
}

// nestedRef returns a pointer that must not lead back to this record.
func (c *cursor) nestedRef(field string) ref {
	r := c.ref(field)
	c.nest(r)
	return r
}

func (c *cursor) nest(r ref) {
	if r.target != 0 {
		c.d.nested[c.start] = append(c.d.nested[c.start], r)
	}
}

func (r ref) string() *String         { return load[String](r, kindString) }
func (r ref) icon() *Icon             { return load[Icon](r, kindIcon) }
func (r ref) irCode() *IRCode         { return load[IRCode](r, kindIRCode) }
func (r ref) actionList() *ActionList { return load[ActionList](r, kindActionList) }
func (r ref) button() *Button         { return load[Button](r, kindButton) }
func (r ref) frame() *Frame           { return load[Frame](r, kindFrame) }
func (r ref) panel() *Panel           { return load[Panel](r, kindPanel) }
func (r ref) device() *Device         { return load[Device](r, kindDevice) }
func (r ref) timer() *Timer           { return load[Timer](r, kindTimer) }

// decode leaves the span and the reserved tail to Decode, because the header
// length depends on where the records start. Decode also reads the capability
// and the attribute position, because they select the layout.
func (h *Header) decode(c *cursor) {
	h.Version = c.ref("version").string()
	h.Reserved1 = c.u32()
	c.pos += 8 // First magic.
	h.noFirstCRCPos = c.u32() == 0
	h.Year = c.u16()
	h.Month = c.u8()
	h.Day = c.u8()
	h.Reserved2 = c.u8()
	h.Hour = c.u8()
	h.Minute = c.u8()
	h.Second = c.u8()
	h.Reserved3 = c.u32()
	c.pos += 8 // Second magic and capability.
	h.CRCPos = c.u32()
	c.pos += 4 // Attribute position.
	h.FirstHome = c.ref("first home").device()
	h.FirstDevice = c.ref("first device").device()
	h.FirstMacro = c.ref("first macro").device()
	if h.attrPos == timerHeaderAttrPos {
		h.FirstTimer = c.ref("first timer").timer()
	}
	h.Attributes = c.u32()
	h.MacroPanel = c.ref("macro panel").panel()
}

func (s *String) decode(c *cursor) {
	c.pos++
	s.Raw = c.rest()
}

func (i *Icon) decode(c *cursor) {
	c.pos += 2
	i.Width = c.u16()
	i.Height = c.u16()
	i.Type = c.u16()
	i.Data = c.rest()
}

func (i *IRCode) decode(c *cursor) {
	c.pos += 2
	i.Name = c.ref("name").string()
	i.Data = c.rest()
	if c.d.prefix {
		n := min(prefixSize, len(i.Data))
		i.Prefix, i.Data = i.Data[:n:n], i.Data[n:]
	}
}

func (d *Device) decode(c *cursor) {
	next := c.nestedRef("next device")
	d.Name = c.ref("name").string()
	c.name = d.Name
	d.Next = next.device()
	d.IconUnselected = c.ref("unselected icon").icon()
	d.IconSelected = c.ref("selected icon").icon()
	d.Actions = c.ref("action list").actionList()
	keys := d.Keys[:KeyFarLeft]
	if c.d.color {
		keys = d.Keys[:]
	}
	for i := range keys {
		keys[i] = c.ref(fmt.Sprintf("hard key %d", i)).actionList()
	}
	d.Reserved = c.u32()
	d.LeftKeyName = c.ref("left key name").string()
	d.RightKeyName = c.ref("right key name").string()
	if c.d.color {
		d.FarLeftKeyName = c.ref("far left key name").string()
		d.FarRightKeyName = c.ref("far right key name").string()
	}
	d.FirstPanel = c.ref("first panel").panel()
	d.Attributes = c.u8()
	if c.d.color {
		d.RFExtender = c.u8()
		d.Reserved2 = c.u32()
	}
}

// hiddenPanel is a flag in the name pointer of a panel.
const hiddenPanel = 1 << 31

func (p *Panel) decode(c *cursor) {
	next := c.nestedRef("next panel")
	name := c.ref("name")
	p.Hidden = name.target&hiddenPanel != 0
	name.target &^= hiddenPanel
	p.Name = name.string()
	c.name = p.Name
	p.Next = next.panel()
	p.Children = c.children()
}

func (f *Frame) decode(c *cursor) {
	f.Width = c.u16()
	f.Height = c.u16()
	f.Name = c.ref("name").string()
	c.name = f.Name
	f.Icon = c.ref("icon").icon()
	f.Reserved = c.u32()
	f.Font = c.u8()
	f.Colors = c.color()
	f.Children = c.children()
}

func (c *cursor) children() []Child {
	c.pos++ // First count, which equals the second.
	children := make([]Child, c.u8())
	for i := range children {
		children[i].decode(c, i)
	}
	return children
}

func (h *Child) decode(c *cursor, index int) {
	h.Span = Span{Offset: c.pos, Length: itemSize}
	h.X = int16(c.u16()) //nolint:gosec // The file stores signed positions.
	h.Y = int16(c.u16()) //nolint:gosec // The file stores signed positions.
	target := c.ref(fmt.Sprintf("child %d", index))
	typeOffset := c.pos
	h.Type = c.u8()
	switch h.Type {
	case ChildFrame:
		c.nest(target)
		h.Frame = target.frame()
	case ChildButton:
		h.Button = target.button()
	default:
		c.fail(typeOffset, fmt.Sprintf("child %d type", index), int64(h.Type), "neither a frame nor a button")
	}
}

func (b *Button) decode(c *cursor) {
	b.Width = c.u16()
	b.Height = c.u16()
	actions := c.ref("action list")
	b.Name = c.ref("name").string()
	c.name = b.Name
	b.Actions = actions.actionList()
	b.IDTag = c.ref("ID tag").string()
	b.Font = c.u8()
	b.Reserved = c.u8()
	for i, field := range [stateCount]string{
		InactiveUnselected: "inactive unselected icon",
		InactiveSelected:   "inactive selected icon",
		ActiveUnselected:   "active unselected icon",
		ActiveSelected:     "active selected icon",
	} {
		b.States[i].Icon = c.ref(field).icon()
	}
	for i := range b.States {
		b.States[i].Colors = c.color()
	}
}

func (l *ActionList) decode(c *cursor) {
	c.pos++ // First count, which equals the second.
	l.Actions = make([]Action, c.u8())
	for i := range l.Actions {
		l.Actions[i].decode(c, fmt.Sprintf("action %d", i))
	}
}

func (t *Timer) decode(c *cursor) {
	t.Next = c.nestedRef("next timer").timer()
	t.StartDays = c.u8()
	t.Reserved1 = c.u8()
	t.StartTime = c.u16()
	t.EndDays = c.u8()
	t.Reserved2 = c.u8()
	t.EndTime = c.u16()
	t.StartAction.decode(c, "start action")
	t.EndAction.decode(c, "end action")
}

func (a *Action) decode(c *cursor, label string) {
	a.Span = Span{Offset: c.pos, Length: itemSize}
	a.Type = c.u8()
	p1, p2 := c.ref(label+" device"), c.ref(label+" target")
	a.P1, a.P2 = p1.target, p2.target
	switch a.Type {
	case ActionIRCode:
		a.IRCode = p2.irCode()
	case ActionTimer:
		a.Timer = p2.timer()
	case ActionButtonAlias:
		a.Device = p1.device()
		a.Button = p2.button()
	case ActionJump, ActionMarantzJump:
		if a.IsSpecialJump() {
			c.d.jumps = append(c.d.jumps, a)
			return
		}
		a.Device = p1.device()
		a.Panel = p2.panel()
	case ActionKeyAlias, ActionDeviceAlias:
		a.Device = p1.device()
	}
}
