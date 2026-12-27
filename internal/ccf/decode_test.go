package ccf

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestDecodeMatchesTonto catches wrong field values and duplicated targets.
// The object ids in Tonto's dump repeat only for a shared object.
func TestDecodeMatchesTonto(t *testing.T) {
	compareDump(t, readTestdata(t, "ru940-example.ccf"), string(readTestdata(t, "ru940-example.expected.txt")))
}

func compareDump(t *testing.T, data []byte, want string) {
	t.Helper()
	f, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Split(dump(f, data), "\n")
	var wanted []string
	for line := range strings.SplitSeq(want, "\n") {
		// The models come from a table in Tonto, not from the file.
		if !strings.HasPrefix(line, "header models=") {
			wanted = append(wanted, line)
		}
	}
	for i := range min(len(got), len(wanted)) {
		if got[i] != wanted[i] {
			t.Errorf("line %d:\n got %s\nwant %s", i+1, got[i], wanted[i])
		}
	}
	if len(got) != len(wanted) {
		t.Errorf("got %d lines, want %d", len(got), len(wanted))
	}
}

// TestDecodeRejectsStructuralFaults catches reads beyond the file, dangling
// pointers and traversal that does not end.
func TestDecodeRejectsStructuralFaults(t *testing.T) {
	example := readTestdata(t, "ru940-example.ccf")

	t.Run("truncated", func(t *testing.T) {
		for n := range example {
			if _, err := Decode(example[:n]); err == nil {
				t.Errorf("no error for the first %d bytes", n)
			}
			// Only the pad byte is missing at the last length, so no record
			// is truncated there.
			if n < 76 || n == len(example)-1 {
				continue
			}
			// With correct CRC positions, the records must report the fault.
			short := append([]byte(nil), example[:n]...)
			binary.BigEndian.PutUint32(short[16:], uint32(n-2))
			binary.BigEndian.PutUint32(short[40:], uint32(n-2))
			if _, err := Decode(short); err == nil {
				t.Errorf("no error for a consistent header and %d bytes", n)
			}
		}
	})

	t.Run("dangling icon", func(t *testing.T) {
		_, err := Decode(readTestdata(t, "ru940-invalid-dangling-icon.ccf"))
		want := FormatError{
			Offset: 1316,
			Record: `button "Play"`,
			Field:  "active unselected icon",
			Value:  65536,
			Reason: "target is outside the file of 1858 bytes",
		}
		var got *FormatError
		if !errors.As(err, &got) || *got != want {
			t.Errorf("got %v, want %v", err, &want)
		}
	})

	t.Run("self-referencing list", func(t *testing.T) {
		const device = 1725 // Starts with its next pointer.
		looped := append([]byte(nil), example...)
		binary.BigEndian.PutUint32(looped[device:], device)
		var got *FormatError
		if _, err := Decode(looped); !errors.As(err, &got) || got.Offset != device {
			t.Errorf("got %v, want an error at offset %d", err, device)
		}
	})
}

// dumper prints the format of testdata/reference/src/.../Dump.java.
type dumper struct {
	out, shared strings.Builder
	ids         map[any]string
	next        map[string]int
	color       bool
	prefix      bool
}

func dump(f *File, data []byte) string {
	d := &dumper{ids: map[any]string{}, next: map[string]int{}}
	h := &f.Header
	d.line("file size=%d sha256=%x", len(data), sha256.Sum256(data))
	d.line("crc pos1=%d pos2=%[1]d stored=0x%04x computed=0x%04x", h.CRCPos, f.StoredCRC, f.ComputeCRC())
	d.line("header version=%s id1=%s id2=%s", quote(h.Version), quote(&String{Raw: data[8:16]}), quote(&String{Raw: data[32:36]}))
	d.line("header modified=%04d-%02d-%02d %02d:%02d:%02d", h.Year, h.Month, h.Day, h.Hour, h.Minute, h.Second)
	d.line("header capability=0x%08x attrPos=%d attr=0x%08x factory=%t configReadOnly=%t homeReadOnly=%t",
		h.Capability, h.attrPos, h.Attributes, h.Attributes&1 != 0, h.Attributes&2 != 0, h.Attributes&4 != 0)
	flags := fmt.Sprintf("header color=%t timers=%t udb=%t", h.Capability&0x300 != 0, h.Capability&0x20000 != 0, h.Capability&0x40000 != 0)
	if channel, ok := f.RFChannel(); ok {
		flags += fmt.Sprintf(" channelID=%d", channel)
	}
	d.line("%s", flags)
	d.color, d.prefix = f.HasColor(), f.HasPrefix()
	d.devices("home", h.FirstHome)
	d.devices("device", h.FirstDevice)
	d.devices("macro", h.FirstMacro)
	d.panels("macroPanel", h.MacroPanel, "")
	if h.FirstTimer == nil {
		d.line("timers none")
	}
	i := 0
	for t := h.FirstTimer; t != nil; t = t.Next {
		d.line("timer[%d] %s start=%d/%d end=%d/%d", i, d.id(t), t.StartDays, t.StartTime, t.EndDays, t.EndTime)
		d.action("  startAction", &t.StartAction)
		d.action("  endAction", &t.EndAction)
		i++
	}
	return d.out.String() + d.shared.String()
}

func (d *dumper) line(format string, args ...any) {
	fmt.Fprintf(&d.out, format+"\n", args...)
}

func (d *dumper) devices(list string, dev *Device) {
	if dev == nil {
		d.line("%s none", list)
	}
	labels := [...]string{"Left", "Right", "Vol-", "Vol+", "Chan-", "Chan+", "Mute", "Far Left", "Far Right"}
	for i := 0; dev != nil; dev = dev.Next {
		extender := ""
		if d.color {
			extender = fmt.Sprintf(" rfExtender=%d", dev.RFExtender)
		}
		d.line("%s[%d] %s name=%s attr=0x%02x iconUnselected=%s iconSelected=%s%s",
			list, i, d.id(dev), quote(dev.Name), dev.Attributes, d.id(dev.IconUnselected), d.id(dev.IconSelected), extender)
		d.actions("  ", "action", dev.Actions)
		names := [len(labels)]*String{KeyLeft: dev.LeftKeyName, KeyRight: dev.RightKeyName, KeyFarLeft: dev.FarLeftKeyName, KeyFarRight: dev.FarRightKeyName}
		for k, label := range labels {
			key := fmt.Sprintf("key[%d %s]", k, label)
			if names[k] != nil {
				d.line("  %s name=%s", key, quote(names[k]))
			}
			d.actions("  ", key, dev.Keys[k])
		}
		d.panels("panel", dev.FirstPanel, "  ")
		i++
	}
}

func (d *dumper) panels(label string, p *Panel, in string) {
	for i := 0; p != nil; p = p.Next {
		d.line("%s%s[%d] %s name=%s hidden=%t children=%d", in, label, i, d.id(p), quote(p.Name), p.Hidden, len(p.Children))
		d.children(p.Children, in+"  ")
		i++
	}
}

func (d *dumper) children(children []Child, in string) {
	for i, c := range children {
		at := fmt.Sprintf("%schild[%d] pos=%d,%d", in, i, c.X, c.Y)
		if f := c.Frame; f != nil {
			d.line("%s %s size=%dx%d name=%s font=%s colors=%s icon=%s children=%d", at, d.id(f), f.Width, f.Height,
				quote(f.Name), font(f.Font), colors(f.Colors), d.id(f.Icon), len(f.Children))
			d.children(f.Children, in+"  ")
			continue
		}
		b := c.Button
		if b == nil {
			d.line("%schild[%d] null", in, i)
			continue
		}
		d.line("%s %s size=%dx%d name=%s idtag=%s font=%s", at, d.id(b), b.Width, b.Height, quote(b.Name), quote(b.IDTag), font(b.Font))
		for s, state := range []string{"inactive,unselected", "inactive,selected", "active,unselected", "active,selected"} {
			d.line("%s  state %s icon=%s colors=%s", in, state, d.id(b.States[s].Icon), colors(b.States[s].Colors))
		}
		d.actions(in+"  ", "actions", b.Actions)
	}
}

func (d *dumper) actions(in, label string, l *ActionList) {
	if l == nil {
		return
	}
	d.line("%s%s %s count=%d", in, label, d.id(l), len(l.Actions))
	for i := range l.Actions {
		d.action(fmt.Sprintf("%s  [%d]", in, i), &l.Actions[i])
	}
}

func (d *dumper) action(label string, a *Action) {
	var s string
	switch a.Type {
	case ActionIRCode:
		s = "ir code=" + d.id(a.IRCode)
	case ActionButtonAlias:
		s = "buttonAlias device=" + d.id(a.Device) + " button=" + d.id(a.Button)
	case ActionJump, ActionMarantzJump:
		if a.IsSpecialJump() {
			s = fmt.Sprintf("jump special=0x%08x", a.P2)
		} else {
			s = "jump device=" + d.id(a.Device) + " panel=" + d.id(a.Panel)
		}
	case ActionDelay:
		s = fmt.Sprintf("delay ms=%d", a.P2)
	case ActionKeyAlias:
		s = fmt.Sprintf("keyAlias device=%s key=%d", d.id(a.Device), a.P2)
	case ActionDeviceAlias:
		s = "deviceAlias device=" + d.id(a.Device)
	case ActionTimer:
		s = "timer timer=" + d.id(a.Timer)
	case ActionBeep:
		s = fmt.Sprintf("beep p2=0x%08x", a.P2)
	default:
		s = fmt.Sprintf("p1=0x%08x p2=0x%08x", a.P1, a.P2)
	}
	d.line("%s type=%d %s", label, a.Type, s)
}

// id numbers objects by Go pointer, so a duplicated target gets a new number.
// The first use of an icon or an IR code also queues its content line.
func (d *dumper) id(object any) string {
	v := reflect.ValueOf(object)
	if v.IsNil() {
		return "null"
	}
	if id, ok := d.ids[object]; ok {
		return id
	}
	kind := v.Elem().Type().Name()
	d.next[kind]++
	id := fmt.Sprintf("%s#%d@%d", kind, d.next[kind], v.Elem().FieldByName("Offset").Int())
	d.ids[object] = id
	switch o := object.(type) {
	case *Icon:
		pixels, err := o.Pixels()
		digest := fmt.Sprintf("%x", sha256.Sum256(pixels))
		if err != nil {
			digest = err.Error()
		}
		fmt.Fprintf(&d.shared, "icon %s size=%dx%d type=0x%04x compressed=%t bytes=%d sha256=%x pixels.sha256=%s\n",
			id, o.Width, o.Height, o.Type, o.Compressed(), len(o.Data), sha256.Sum256(o.Data), digest)
	case *IRCode:
		data := o.stored(d.prefix)
		fmt.Fprintf(&d.shared, "ir %s name=%s bytes=%d code=%s\n", id, quote(o.Name), len(data), words(data))
	}
	return id
}

func words(data []byte) string {
	var s []string
	for i := 0; i+1 < len(data); i += 2 {
		s = append(s, fmt.Sprintf("%x", data[i:i+2]))
	}
	return strings.Join(s, " ")
}

func colors(c Color) string {
	digits := 2
	if c.Indexed {
		digits = 8
	}
	return fmt.Sprintf("0x%0*x(fg=%d,bg=%d)", digits, c.Raw, c.Foreground(), c.Background())
}

func font(f uint8) string {
	points := 0
	if f > 0 {
		points = 6 + 2*int(f)
	}
	return fmt.Sprintf("%d(%dpt)", f, points)
}

func quote(s *String) string {
	if s == nil {
		return "null"
	}
	var b strings.Builder
	for _, c := range s.Text() {
		switch {
		case c == '"' || c == '\\':
			b.WriteString(`\` + string(c))
		case c < 0x20 || c > 0x7e:
			fmt.Fprintf(&b, `\x%02x`, c)
		default:
			b.WriteRune(c)
		}
	}
	return `"` + b.String() + `"`
}

// FuzzDecode catches a crash on a damaged file, and a save that changes a file
// without an edit.
func FuzzDecode(f *testing.F) {
	for _, name := range []string{"ru940-example.ccf", "ru940-invalid-dangling-icon.ccf", "ru970-example.ccf"} {
		data, err := os.ReadFile("testdata/" + name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if end := len(data) - crcSize; end >= fixedSizes[kindHeader] {
			// With a wrong length or CRC, almost no input gets past the first checks.
			data = bytes.Clone(data)
			binary.BigEndian.PutUint32(data[firstCRCPos:], uint32(end))  //nolint:gosec // The input is small.
			binary.BigEndian.PutUint32(data[secondCRCPos:], uint32(end)) //nolint:gosec // The input is small.
			binary.BigEndian.PutUint16(data[end:], CRC16(data[:end]))
		}
		file, err := Decode(data)
		if err != nil {
			return
		}
		file.Validate()
		saved, err := file.Encode()
		if invalid := (*ValidationError)(nil); errors.As(err, &invalid) {
			return
		}
		if err != nil || !bytes.Equal(saved, data) {
			t.Errorf("a save without an edit changed the file: %v", err)
		}
	})
}
