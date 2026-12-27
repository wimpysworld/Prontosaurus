package mcf

import (
	"bytes"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// TestOtherSchema catches a crash, or an empty project, for a SQLite database
// that is not a project.
func TestOtherSchema(t *testing.T) {
	data, err := os.ReadFile("testdata/other-schema.db")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decode(data); !errors.Is(err, ccf.ErrOtherFile) {
		t.Errorf("got the error %v, want ccf.ErrOtherFile", err)
	}
}

// TestExample catches lost rows in a table of several pages, and a value that
// loses its overflow pages. The script build.py wrote the expected text.
func TestExample(t *testing.T) {
	example, err := os.ReadFile("testdata/mcf-example.mcf")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/mcf-example.expected.txt")
	if err != nil {
		t.Fatal(err)
	}
	p, err := Decode(example)
	if err != nil {
		t.Fatal(err)
	}
	if diagnostics := p.Validate(); len(diagnostics) != 0 {
		t.Errorf("the example has diagnostics: %v", diagnostics)
	}
	if got := dump(t, p); got != string(want) {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// TestTableDefinition catches rows with wrong ids or moved values, without an
// error, for other forms of a CREATE TABLE text.
func TestTableDefinition(t *testing.T) {
	want, err := os.ReadFile("testdata/mcf-example.expected.txt")
	if err != nil {
		t.Fatal(err)
	}
	p, err := Decode(changed(t, "BrandID INTEGER NOT NULL PRIMARY KEY, BrandName VARCHAR(50))",
		"BrandID INTEGER, BrandName VARCHAR(5), PRIMARY KEY(BrandID))"))
	if err != nil {
		t.Fatal(err)
	}
	if got := dump(t, p); got != string(want) {
		t.Errorf("with a key of the table, got:\n%s", got)
	}
	_, err = Decode(changed(t, "PRIMARY KEY, BrandName VARCHAR(50)", "PRIMARY KEY, /* a, b */ BrandName "))
	if !errors.Is(err, ccf.ErrUnsupported) {
		t.Errorf("with a comment, got the error %v, want ccf.ErrUnsupported", err)
	}
}

// TestBadLink catches a link that is not a number and gives the record with the
// id 0.
func TestBadLink(t *testing.T) {
	const row = "\x05\x00\x01\x09\x21\x03Function 1" // The id is before it.
	data := changed(t, "\x10\x01"+row, "\x10\x00"+row)
	data = bytes.Replace(data, []byte("201IR"), []byte("x01IR"), 1)
	p, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range p.Macros {
		for _, a := range m.Actions {
			if a.Value == "x01" && a.Target != nil {
				t.Errorf("the action has the target %v", a.Target)
			}
		}
	}
	if !slices.ContainsFunc(p.Validate(), func(d ccf.Diagnostic) bool { return strings.Contains(d.Message, `"x01"`) }) {
		t.Error("no diagnostic reports the link")
	}
}

// changed returns the example with other bytes of the same length.
func changed(t *testing.T, from, to string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/mcf-example.mcf")
	if err != nil {
		t.Fatal(err)
	}
	if len(from) != len(to) || bytes.Count(data, []byte(from)) != 1 {
		t.Fatalf("the example cannot have %q for %q", to, from)
	}
	return bytes.Replace(data, []byte(from), []byte(to), 1)
}

// dump writes the project in the form of build.py.
func dump(t *testing.T, p *Project) string {
	t.Helper()
	var out strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&out, format+"\n", args...) }
	picture := func(i Image) string {
		if i == "" {
			return ""
		}
		img, err := i.Decode()
		if err != nil {
			t.Fatal(err)
		}
		size := img.Bounds().Size()
		return fmt.Sprintf(" image %dx%d %08x", size.X, size.Y, crc32.ChecksumIEEE([]byte(i)))
	}
	function := func(f *Function) string {
		if f == nil {
			return "-"
		}
		return fmt.Sprintf("%q %q", f.Device.Model, f.Name)
	}
	target := func(a *Action) string {
		switch v := a.Target.(type) {
		case *Function:
			return function(v)
		case *Macro:
			return fmt.Sprintf("macro %d", v.ID)
		case *Activity:
			return fmt.Sprintf("%q", v.Name)
		case *Key:
			return fmt.Sprintf("%q", v.Name)
		case *Favorite:
			return fmt.Sprintf("%q", v.Name)
		}
		return "-"
	}
	for _, s := range p.Info {
		line("info %q %q", s.Name, s.Value)
	}
	for _, s := range p.Panel {
		line("panel %q %q", s.Name, s.Value)
	}
	for _, a := range p.Activities {
		line("activity %d %q media %s%s", a.ID, a.Name, a.Media, picture(a.Icon))
		for _, d := range a.Devices {
			line("  device %q", d.Model)
		}
		for _, k := range a.Keys {
			favorite := ""
			if k.Favorite != nil {
				favorite = fmt.Sprintf(" favorite %q", k.Favorite.Name)
			}
			line("  key %d %q%s", k.Number, k.Name, favorite)
			if k.Macro == nil {
				continue
			}
			for _, action := range k.Macro.Actions {
				line("    %s %q %s", action.Type, action.Value, target(action))
			}
		}
		for _, f := range a.Favorites {
			line("  favorite %q channel %s delay %s start %s stop %s%s", f.Name, f.Channel, f.Delay,
				function(f.Start), function(f.Stop), picture(f.Image))
		}
	}
	for _, d := range p.Devices {
		line("device %d %q %q %q port %q extender %s %s %s", d.ID, d.Brand, d.Type, d.Model, d.Port, d.Extender, d.IRPort, d.Channel)
		for _, f := range d.Functions {
			kinds := ""
			for _, kind := range []struct {
				name string
				set  bool
			}{{"ir", f.IR}, {"serial", f.Serial}, {"ethernet", f.Ethernet}, {"protected", f.Protected}} {
				if kind.set {
					kinds += " " + kind.name
				}
			}
			line("  function %d %q%s", f.ID, f.Name, kinds)
		}
	}
	return out.String()
}

// FuzzDecode catches a crash on a damaged project.
func FuzzDecode(f *testing.F) {
	for _, name := range []string{"mcf-example.mcf", "other-schema.db"} {
		data, err := os.ReadFile("testdata/" + name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Fuzz(func(_ *testing.T, data []byte) {
		p, err := Decode(data)
		if err != nil {
			return
		}
		p.Validate()
		for _, a := range p.Activities {
			_, _ = a.Icon.Decode()
		}
		for _, v := range p.Favorites {
			_, _ = v.Image.Decode()
		}
	})
}
