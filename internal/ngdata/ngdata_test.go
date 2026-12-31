package ngdata

import (
	"encoding/binary"
	"fmt"
	"image/color"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// examples holds the type for each example.
var examples = map[string]string{"grey": "003", "colour": "007"}

func example(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name + "-example.bin")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestConvert catches a wrong field, text, code or image in the converted file, and
// a shared record that it stores twice. build.py wrote the expected text.
func TestConvert(t *testing.T) {
	for name, typ := range examples {
		want, err := os.ReadFile("testdata/" + name + "-example.expected.txt")
		if err != nil {
			t.Fatal(err)
		}
		data, notes, err := Convert(example(t, name), typ)
		if err != nil {
			t.Fatal(name, err)
		}
		f, err := pcf.Decode(data)
		if err != nil {
			t.Fatal(name, err)
		}
		if diagnostics := f.Validate(); len(diagnostics) > 0 {
			t.Errorf("%s: %v", name, diagnostics)
		}
		if got := dump(t, f); got != string(want) {
			t.Errorf("%s: got:\n%s\nwant:\n%s", name, got, want)
		}
		if len(notes) != 1 || !strings.HasPrefix(notes[0], "3 disabled keys ") { // The keys 6, 9 and 22.
			t.Errorf("%s: got the notes %q", name, notes)
		}
	}
}

// TestDamaged catches a panic or an endless loop on data with a wrong offset or count,
// and a fault that gives a wrong or incomplete configuration without an error.
func TestDamaged(t *testing.T) {
	const (
		home, firstDevice = 0x22, 0x2a // In the root record.
		database          = 0x45c      // In a code from a database, in the grey example.
	)
	for name, damage := range map[string]func(data []byte){
		"devices in a loop": func(data []byte) {
			first := binary.LittleEndian.Uint32(data[firstDevice:])
			binary.LittleEndian.PutUint32(data[first+0x0a:], first)
		},
		"pages in a loop": func(data []byte) {
			page := binary.LittleEndian.Uint32(data[binary.LittleEndian.Uint32(data[home:])+0x1a:])
			binary.LittleEndian.PutUint32(data[page+2:], page)
		},
		"offset outside the data": func(data []byte) { binary.LittleEndian.PutUint32(data[home:], 0xfffffff0) },
		"count too large": func(data []byte) {
			list := binary.LittleEndian.Uint32(data[binary.LittleEndian.Uint32(data[firstDevice:])+0x16:])
			binary.LittleEndian.PutUint16(data[list:], 0xffff)
		},
		"code without its database": func(data []byte) { binary.LittleEndian.PutUint32(data[database:], 0) },
		"unknown byte in a database": func(data []byte) {
			data[binary.LittleEndian.Uint32(data[database:])+1] = 1
		},
		"extra data that is not text": func(data []byte) { data[len(data)-1] = 0xfe },
	} {
		data := example(t, "grey")
		damage(data)
		if _, _, err := Convert(data, "003"); err == nil {
			t.Errorf("%s: got no error", name)
		}
	}
}

// edited returns the file with other names for the system and the home device, and with
// a copy of the pressed image of each button, which for colour has another transparency.
// The Philips editors send the same data for it.
func edited(t *testing.T, data []byte, typ string) []byte {
	t.Helper()
	f, err := pcf.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.NewReplacer("<Value>Home<", "<Value>Start<", "<Value>System<", "<Value>Other<").Replace(string(f.XML))
	copies := ""
	var images []*pcf.Member
	for _, b := range f.Bitmaps {
		images = append(images, b.Member)
		pressed := fmt.Sprintf(`<BitmapPressed id="%d"/>`, b.ID)
		if strings.Contains(text, pressed) {
			text = strings.ReplaceAll(text, pressed, fmt.Sprintf(`<BitmapPressed id="9%d"/>`, b.ID))
			mode := "NoTransparency"
			if typ == examples["grey"] {
				mode = b.Transparency
			}
			copies += fmt.Sprintf("<BITMAP id=\"9%d\"><FileName>%s</FileName><%s/></BITMAP>\n", b.ID, b.FileName.Value, mode)
		}
	}
	if copies == "" {
		t.Fatal("the example has no button with a pressed image")
	}
	data, err = pcf.Build(typ, strings.Replace(text, "</Bitmaps>", copies+"</Bitmaps>", 1), images)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestEncode catches a page, an action, a code or a picture that the raw data loses or
// changes, a disabled key that does not get what the system device does, and a name, a
// size or an image that the Philips editors would send in another form. build.py wrote
// the expected text.
func TestEncode(t *testing.T) {
	for name, typ := range examples {
		want, err := os.ReadFile("testdata/" + name + "-example.expected.txt")
		if err != nil {
			t.Fatal(err)
		}
		first, _, err := Convert(example(t, name), typ)
		if err != nil {
			t.Fatal(name, err)
		}
		data, notes, err := Encode(edited(t, first, typ), time.Date(2026, 12, 31, 1, 2, 3, 0, time.UTC))
		if err != nil || len(notes) != 1 { // The original names have no use.
			t.Fatal(name, err, notes)
		}
		again, notes, err := Convert(data, typ)
		if err != nil {
			t.Fatal(name, err)
		}
		f, err := pcf.Decode(again)
		if err != nil {
			t.Fatal(name, err)
		}
		// Each user of a record of these kinds gets a copy.
		counts := regexp.MustCompile(` (strings|lists|actions|databases) \d+`)
		sized := counts.ReplaceAllString(strings.ReplaceAll(string(want), "size 2x3 hidden", "size 240x320 hidden"), "")
		if got := counts.ReplaceAllString(dump(t, f), ""); got != sized {
			t.Errorf("%s: got:\n%s\nwant:\n%s", name, got, sized)
		}
		if len(notes) != 1 || !strings.HasPrefix(notes[0], "3 disabled keys ") {
			t.Errorf("%s: got the notes %q", name, notes)
		}
	}
}

// FuzzConvert catches a crash or an endless loop on damaged data, and an image that
// nobody can open.
func FuzzConvert(f *testing.F) {
	for name := range examples {
		f.Add(example(f, name))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if !Is(data) {
			return
		}
		name, header := "grey", 0
		if data[0] == colourStart[0] {
			name, header = "colour", headerSize
		}
		typ := examples[name]
		if _, _, err := Convert(data, typ); err != nil && len(data) >= header+0x60 {
			// Almost every change breaks a check sum or the size. The walk of the records
			// starts only when they are correct.
			data = append(example(t, name)[:header+0x16], data[header+0x16:]...)
			size := uint32(len(data) - header) //nolint:gosec // The fuzzer makes no input of 4 GiB.
			binary.LittleEndian.PutUint32(data[header+0x3a:], size)
			binary.LittleEndian.PutUint32(data[header+0x54:], size) // In the version record.
		}
		converted, _, err := Convert(data, typ)
		if err != nil {
			return
		}
		file, err := pcf.Decode(converted)
		if err != nil {
			t.Fatal(err)
		}
		file.Validate()
		for _, b := range file.Bitmaps {
			if _, err := b.Image(); err != nil {
				t.Error(err)
			}
		}
	})
}

// FuzzEncode catches a crash or an endless loop on a damaged PCF file, and raw data that
// nobody can read.
func FuzzEncode(f *testing.F) {
	images := map[bool][]*pcf.Member{}
	for name, typ := range examples {
		data, _, err := Convert(example(f, name), typ)
		if err != nil {
			f.Fatal(err)
		}
		file, err := pcf.Decode(data)
		if err != nil {
			f.Fatal(err)
		}
		for _, b := range file.Bitmaps {
			images[name == "grey"] = append(images[name == "grey"], b.Member)
		}
		f.Add(string(file.XML), name == "grey")
	}
	f.Fuzz(func(t *testing.T, text string, grey bool) {
		typ := examples["colour"]
		if grey {
			typ = examples["grey"]
		}
		file, err := pcf.Build(typ, text, images[grey])
		if err != nil {
			return
		}
		data, _, err := Encode(file, time.Time{})
		if err != nil {
			return
		}
		if _, _, err := Convert(data, typ); err != nil {
			t.Error(err)
		}
	})
}

// text returns the text of the first element with the name in e, or nothing.
func text(e *pcf.Element, name string) string {
	if e.Name == name && len(e.Children) == 0 {
		return e.Text
	}
	for _, c := range e.Children {
		if t := text(c, name); t != "" {
			return t
		}
	}
	return ""
}

// dump writes the configuration in the form of build.py.
func dump(t *testing.T, f *pcf.File) string {
	t.Helper()
	var out strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&out, format+"\n", args...) }
	quote := func(s *pcf.String) string {
		var q strings.Builder
		for _, b := range s.Raw.Value {
			if b < ' ' || b > '~' || b == '"' || b == '\\' {
				fmt.Fprintf(&q, `\x%02x`, b)
			} else {
				q.WriteByte(b)
			}
		}
		return `"` + q.String() + `"`
	}
	label := func(s *pcf.String) string {
		if s == nil {
			return ""
		}
		return " " + quote(s)
	}
	value := func(e *pcf.Element, name, word string) string {
		if s := text(e, name); s != "" && s != "0" {
			return " " + word + " " + s
		}
		return ""
	}
	database := func(s *pcf.Settings) string {
		radio := ""
		if s.Channel.Value != "" {
			radio += " channel " + s.Channel.Value
		}
		if s.Extender.Value != "" {
			radio += " extender " + s.Extender.Value
		}
		return s.DeviceType.Value + " " + s.CodeSet.Value + " " + s.Brand.Value + radio
	}
	actions := func(indent string, l *pcf.ActionList) {
		if l == nil {
			return
		}
		line("%slist of %d", indent, len(l.Actions))
		for _, r := range l.Actions {
			a, content := r.Target, ""
			switch a.Kind {
			case pcf.ActionIRCode:
				content = label(a.Name.Target) + " " + a.Code.Value + value(a.Element, "Duration", "for")
			case pcf.ActionDatabaseCode:
				content = " " + a.FunctionID.Value + " " + database(a.Settings.Target)
			case pcf.ActionButtonAlias:
				content = label(a.Device.Target.Name.Target) + label(a.Button.Target.Label.Target)
			case pcf.ActionJump:
				content = label(a.Device.Target.Name.Target) + label(a.Page.Target.Name.Target)
			case pcf.ActionKeyAlias:
				content = label(a.Device.Target.Name.Target) + fmt.Sprint(" ", a.KeyID.Value)
			case pcf.ActionDelay:
				content = fmt.Sprint(" ", a.Delay.Value)
			}
			line("%s  %s%s", indent, a.Kind, content)
		}
	}
	picture := func(b *pcf.Bitmap) {
		if b == nil {
			return
		}
		img, err := b.Image()
		if err != nil {
			t.Fatal(err)
		}
		size, mode := img.Bounds().Size(), b.Transparency
		if mode == "TransparentColorIndex" {
			mode += fmt.Sprint(" ", b.TransparentColorIndex.Value)
		}
		if strings.HasSuffix(b.Member.Name, ".png") {
			mode += " png" // Only the form with alpha values gives a PNG file.
		}
		pixels := ""
		for y := range size.Y {
			for x := range size.X {
				c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
				pixels += fmt.Sprintf(" %02x%02x%02x%02x", c.R, c.G, c.B, c.A)
			}
		}
		line("      picture %dx%d %s%s", size.X, size.Y, mode, pixels)
	}
	var item func(i *pcf.Item)
	item = func(i *pcf.Item) {
		if i.Kind == pcf.ItemFrame {
			line("    FRAME of %d", len(i.Items))
			for _, r := range i.Items {
				item(r.Target)
			}
			return
		}
		colours := []pcf.Color{i.TextColor.Value, i.BGColor.Value}
		if i.Kind == pcf.ItemButton {
			colours = append(colours, i.TextColorPressed.Value, i.BGColorPressed.Value)
		}
		look := ""
		for _, c := range colours {
			look += fmt.Sprintf(" %02x%02x%02x", c.R, c.G, c.B)
		}
		if i.Status != "" {
			look += " " + i.Status
		}
		line("    %s%s at %d,%d size %dx%d %s %d %s%s%s%s", i.Kind, label(i.Label.Target), i.Position.Value.X, i.Position.Value.Y,
			i.Size.Value.Width, i.Size.Value.Height, i.Font.Value.Name, i.Font.Value.Size, i.TextAlignment.Value, look,
			value(i.Element, "UDP_FunctionID", "function"), value(i.Element, "GID", "system"))
		picture(i.BitmapNormal.Target)
		picture(i.BitmapPressed.Target)
		for _, b := range i.Bitmaps {
			picture(b.Target)
		}
		actions("      ", i.ActionList.Target)
	}
	device := func(d *pcf.Device) {
		line("device%s size %s hidden %t database %s", label(d.Name.Target),
			strings.Join(strings.Fields(text(d.Element, "Dimension")), "x"), d.Hidden.Value, database(d.Settings.Target))
		actions("  ", d.ActionList.Target)
		for _, r := range d.Keys {
			k := r.Target
			line("  %s %d%s%s%s", k.Kind, k.KeyID.Value, value(k.Element, "UDP_FunctionID", "function"), label(k.Label.Target), value(k.Element, "GID", "system"))
			actions("    ", k.ActionList.Target)
		}
		for p := d.FirstPage.Target; p != nil; p = p.Next.Target {
			line("  page%s hidden %t", label(p.Name.Target), p.Hidden.Value)
			for _, r := range p.Items {
				item(r.Target)
			}
		}
	}
	for _, start := range []*pcf.Device{f.Home.Target, f.FirstDevice.Target, f.TemplateDevice.Target, f.SystemDevice.Target} {
		for d := start; d != nil; d = d.Next.Target {
			device(d)
		}
	}
	for _, r := range f.Timers {
		line("timer%s %s %s to %s end %s %s %s %s", label(r.Label.Target), r.StartDate.Value, r.StartTime.Value, r.StopTime.Value,
			r.EndDate.Value, r.EndDateUsed.Value, r.RepeatRate.Value, r.Active.Value)
		actions("  ", r.Start.Target)
		actions("  ", r.Stop.Target)
	}
	line("records strings %d lists %d actions %d bitmaps %d items %d keys %d pages %d databases %d",
		len(f.Strings), len(f.ActionLists), len(f.Actions), len(f.Bitmaps), len(f.Items), len(f.Keys), len(f.Pages), len(f.Settings))
	return out.String()
}
