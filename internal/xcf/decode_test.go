package xcf

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
)

func readExample(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/xcf-example.xcf")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestExample catches a record or a script that Decode reads wrongly. The
// expected text comes from build.py.
func TestExample(t *testing.T) {
	want, err := os.ReadFile("testdata/xcf-example.expected.txt")
	if err != nil {
		t.Fatal(err)
	}
	f, err := Decode(readExample(t))
	if err != nil {
		t.Fatal(err)
	}
	if diagnostics := f.Validate(); len(diagnostics) != 0 {
		t.Errorf("the example has diagnostics: %v", diagnostics)
	}
	if got := dump(f); got != string(want) {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// TestMissingLibrary catches silent acceptance of an archive without a library
// that an activity includes.
func TestMissingLibrary(t *testing.T) {
	f, err := Decode(change(t, readExample(t), func(name string, data []byte) []byte {
		if name == "Libraries/example.js" {
			return nil
		}
		return data
	}))
	if err != nil {
		t.Fatal(err)
	}
	got := f.Validate()
	if len(got) != 1 || !strings.Contains(got[0].Message, `"example.js" is not in the archive`) {
		t.Fatalf("got %v", got)
	}
	if l, ok := got[0].Object.(*Library); !ok || l.Member != nil {
		t.Errorf("got object %#v", got[0].Object)
	}
}

// TestPasswordNotInError catches a Wi-Fi password in an error message. The XML
// parser of Go quotes the text after a "&" that starts no entity.
func TestPasswordNotInError(t *testing.T) {
	const password = "example-password"
	_, err := Decode(change(t, readExample(t), func(name string, data []byte) []byte {
		if name != "ConfigEdit.xml" {
			return data
		}
		if !bytes.Contains(data, []byte(password)) {
			t.Fatal("the example has no password")
		}
		return bytes.Replace(data, []byte(password), []byte("&"+password), 1)
	}))
	if err == nil {
		t.Fatal("Decode accepted XML with a bad entity")
	}
	if strings.Contains(err.Error(), "example") {
		t.Errorf("the error quotes the password: %v", err)
	}
}

// change returns the archive with the result of edit for each member. It leaves
// out a member with the result nil.
func change(t *testing.T, archive []byte, edit func(name string, data []byte) []byte) []byte {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, f := range r.File {
		stored, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(stored)
		if err != nil {
			t.Fatal(err)
		}
		if data = edit(f.Name, data); data == nil {
			continue
		}
		member, err := w.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := member.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.SetComment(r.Comment); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// dump writes the records in the form of build.py.
func dump(f *File) string {
	var out strings.Builder
	line := func(depth int, parts ...string) {
		out.WriteString(strings.Repeat("  ", depth))
		first := true
		for _, p := range parts {
			if p == "" {
				continue
			}
			if !first {
				out.WriteByte(' ')
			}
			out.WriteString(p)
			first = false
		}
		out.WriteByte('\n')
	}
	quote := func(s string) string { return fmt.Sprintf("%+q", s) }
	when := func(is bool, format string, args ...any) string {
		if !is {
			return ""
		}
		return fmt.Sprintf(format, args...)
	}
	script := func(depth int, s Script) {
		if s.Name.Value != "" || s.Body.Value != "" {
			line(depth, "script", quote(s.Name.Value), quote(s.Body.Value))
		}
	}
	function := func(d Ref[Device], a *Action) string {
		return quote(d.Target.Model.Value) + " " + quote(a.Function.Target.Name.Value)
	}
	actions := func(depth int, list []*Action) {
		for _, a := range list {
			switch a.Kind {
			case ActionFunction:
				line(depth, a.Kind, function(a.Device, a))
			case ActionDelay:
				line(depth, a.Kind, fmt.Sprint(a.Delay.Value))
			case ActionJump:
				activity, page := "", ""
				if a.Activity.Target != nil {
					activity = quote(a.Activity.Target.Name.Value)
				}
				if a.Page.Target != nil {
					page = quote(a.Page.Target.Name.Value)
				}
				line(depth, a.Kind, a.Jump, activity, page)
			case ActionChannelMacro:
				line(depth, a.Kind, fmt.Sprint(a.Channel.Value), quote(a.Device.Target.Model.Value), "delay", fmt.Sprint(a.Delay.Value),
					"start", function(a.Start.Device, a.Start), "end", function(a.End.Device, a.End))
			}
		}
	}
	color := func(c Value[Color]) string {
		return when(c.Span != Span{}, "%d,%d,%d", c.Value.R, c.Value.G, c.Value.B)
	}
	look := func(l Look) []string {
		b := l.Label
		parts := []string{
			quote(b.Text.Value), when(b.UsesSymbol.Value, "symbol %+q", b.Symbol.Value),
			"font", b.FontName.Value, fmt.Sprint(b.FontSize.Value), b.FontStyle.Value, b.Alignment.Value,
			fmt.Sprintf("at %d,%d size %dx%d", l.Position.Value.X, l.Position.Value.Y, l.Size.Value.Width, l.Size.Value.Height),
			"colours", color(l.Background), color(l.BackgroundPressed), color(b.Color), when(len(l.Images) > 0, "images"),
		}
		for _, i := range l.Images {
			parts = append(parts, i.Target.ID)
		}
		return append(parts, l.Pressed.ID, when(l.Transparent, "transparent"))
	}
	var items func(depth int, list []*Item)
	items = func(depth int, list []*Item) {
		for _, i := range list {
			parts := []string{"item", i.ID, i.Kind, i.Status.Value}
			if i.Kind != ItemGroup {
				parts = append(parts, look(i.Look)...)
			}
			line(depth, append(parts, when(i.DefaultImage.Target != nil, "default %s", i.DefaultImage.ID),
				when(i.Linked.Value, "linked %s", i.LinkedKey.Value))...)
			script(depth+1, i.Script)
			actions(depth+1, i.Actions)
			items(depth+1, i.Items)
		}
	}

	line(0, "comment", quote(f.Comment))
	line(0, "type", f.Type, "version", f.Version)
	for _, i := range f.Images {
		line(0, "image", i.ID, quote(i.FileName.Value), fmt.Sprintf("member %d bytes", len(i.Member.Data)))
	}
	for _, x := range f.Extenders {
		line(0, "extender", x.ID, quote(x.Model.Value), fmt.Sprint(x.ExtenderID.Value), quote(x.Name.Value))
	}
	for _, d := range f.Devices {
		extender := ""
		if d.Extender.Target != nil {
			extender = "extender " + quote(d.Extender.Target.Name.Value)
		}
		line(0, "device", d.ID, d.ControlType.Value, quote(d.Brand.Value), quote(d.DeviceType.Value), quote(d.Model.Value), extender)
		for _, u := range d.Functions {
			line(1, "function", u.ID, quote(u.Name.Value), when(u.Code.Span != Span{}, "code %+q", u.Code.Value), when(u.Protected, "protected"),
				when(u.Command.Span != Span{}, "serial %s %+q", u.CommandType.Value, u.Command.Value))
		}
	}
	for _, a := range f.Activities {
		line(0, "activity", a.ID, a.Kind, quote(a.Name.Value), a.ProntoType.Value)
		for _, l := range a.Libraries {
			line(1, "library", quote(l.FileName.Value), fmt.Sprintf("member %d bytes", len(l.Member.Data)))
		}
		actions(1, a.Actions)
		for _, p := range a.Pages {
			line(1, "page", p.ID, p.Kind, quote(p.Name.Value), when(p.Hidden, "hidden"),
				when(p.RepeatInterval.Value != 0, "repeat %d", p.RepeatInterval.Value))
			script(2, p.Script)
			items(2, p.Items)
		}
		for _, k := range a.Keys {
			parts := []string{"key", k.ID, k.Kind, fmt.Sprint(k.KeyID.Value), when(k.NoPunchThrough, "own")}
			if k.Kind == KeyFirm {
				parts = append(parts, look(k.Look)...)
			}
			line(1, parts...)
			script(2, k.Script)
			actions(2, k.Actions)
		}
		script(1, a.Script)
	}
	return out.String()
}

// xmlArchive returns an archive with only a ConfigEdit.xml.
func xmlArchive(t *testing.T, comment string, text []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	if err := w.SetComment(comment); err != nil {
		t.Skip(err)
	}
	member, err := w.CreateHeader(&zip.FileHeader{Name: "ConfigEdit.xml"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := member.Write(text); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// FuzzDecode catches a crash on a damaged file, and a save that changes a file
// without an edit. The data is an archive, or with a comment the ConfigEdit.xml of
// one, because almost every change of an archive only damages its compression.
func FuzzDecode(f *testing.F) {
	data, err := os.ReadFile("testdata/xcf-example.xcf")
	if err != nil {
		f.Fatal(err)
	}
	example, err := Decode(data)
	if err != nil {
		f.Fatal(err)
	}
	f.Add("", data)
	f.Add(example.Comment, example.XML)
	f.Fuzz(func(t *testing.T, comment string, data []byte) {
		if comment != "" {
			data = xmlArchive(t, comment, data)
		}
		file, err := Decode(data)
		if err != nil {
			return
		}
		file.Validate()
		saved, err := file.Encode()
		if err != nil || !bytes.Equal(saved, data) {
			t.Errorf("a save without an edit changed the file: %v", err)
		}
	})
}

// TestTooManyRecords catches a small file that expands to more than a gigabyte of
// records.
func TestTooManyRecords(t *testing.T) {
	text := `<ConfigurationFile><Activities><Activity Id="1"><ActionList>` + strings.Repeat("<a/>", maxRecords) +
		"</ActionList></Activity></Activities></ConfigurationFile>"
	if _, err := Decode(xmlArchive(t, "Type:9600\nVersion:6.1\n", []byte(text))); err == nil {
		t.Errorf("Decode accepted more than %d records", maxRecords)
	}
}
