package pcf

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"image/color"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// TestMissingBitmap catches silent acceptance of an archive without one of its
// images. The complete example first resolves to the content that build.py
// wrote, so the missing image is the only difference.
func TestMissingBitmap(t *testing.T) {
	example, err := os.ReadFile("testdata/ng-example.pcf")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/ng-example.expected.txt")
	if err != nil {
		t.Fatal(err)
	}
	f, err := Decode(example)
	if err != nil {
		t.Fatal(err)
	}
	if diagnostics := f.Validate(); len(diagnostics) != 0 {
		t.Fatalf("the complete example has diagnostics: %v", diagnostics)
	}
	if got := dump(t, f); got != string(want) {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}

	f, err = Decode(withoutMember(t, example, "/Bitmaps/Bitmap_id2.png"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range f.Validate() {
		item, ok := d.Object.(*Item)
		if !ok || d.Severity != ccf.Fault || !strings.Contains(d.Message, `Bitmap_id2.png" is not in the archive`) {
			t.Errorf("got %#v", d)
			continue
		}
		got = append(got, fmt.Sprint(item.ID, " ", d.Path))
	}
	power := `20 device "TV" > page "Main" > button "Power"`
	watch := `22 device "TV" > page "Main" > button "Watch\r\nDVD"`
	// Power uses the image for both of its states.
	if want := []string{power, power, watch}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func withoutMember(t *testing.T, archive []byte, name string) []byte {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, f := range r.File {
		if f.Name == name {
			continue
		}
		if err := w.Copy(f); err != nil {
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

// dump writes the layout in the form of build.py.
func dump(t *testing.T, f *File) string {
	t.Helper()
	var out strings.Builder
	line := func(depth int, format string, args ...any) {
		fmt.Fprintf(&out, strings.Repeat("  ", depth)+format+"\n", args...)
	}
	actions := func(depth int, l *ActionList) {
		if l == nil {
			return
		}
		for _, r := range l.Actions {
			switch a := r.Target; a.Kind {
			case ActionIRCode:
				line(depth, "%s %q %s", a.Kind, a.Name.Target.Text(), a.Code.Value)
			case ActionDelay:
				line(depth, "%s %d", a.Kind, a.Delay.Value)
			case ActionButtonAlias:
				line(depth, "%s %q %q", a.Kind, a.Device.Target.Name.Target.Text(), a.Button.Target.Label.Target.Text())
			case ActionJump:
				line(depth, "%s %q %q", a.Kind, a.Device.Target.Name.Target.Text(), a.Page.Target.Name.Target.Text())
			case ActionKeyAlias:
				line(depth, "%s %q key %d", a.Kind, a.Device.Target.Name.Target.Text(), a.Key().KeyID.Value)
			}
		}
	}
	var items func(depth int, items []Ref[Item])
	items = func(depth int, refs []Ref[Item]) {
		for _, r := range refs {
			i := r.Target
			if i.Kind == ItemFrame {
				line(depth, "%s", i.Kind)
				items(depth+1, i.Items)
				continue
			}
			images := ""
			for _, b := range slices.Concat([]Ref[Bitmap]{i.BitmapNormal, i.BitmapPressed}, i.Bitmaps) {
				if b.Target == nil {
					continue
				}
				img, err := b.Target.Image()
				if err != nil {
					t.Fatal(err)
				}
				size := img.Bounds().Size()
				c := color.NRGBAModel.Convert(img.At(size.X-1, size.Y-1)).(color.NRGBA)
				images += fmt.Sprintf(" bitmap %d %dx%d %02x%02x%02x%02x %s", b.ID, size.X, size.Y, c.R, c.G, c.B, c.A, b.Target.Transparency)
			}
			line(depth, "%s %q at %d,%d size %dx%d%s", i.Kind, i.Label.Target.Text(),
				i.Position.Value.X, i.Position.Value.Y, i.Size.Value.Width, i.Size.Value.Height, images)
			actions(depth+1, i.ActionList.Target)
		}
	}
	for _, d := range f.Devices {
		s := d.Settings.Target
		rf := ""
		if s.Channel.Value != "" {
			rf = fmt.Sprintf(" channel %s extender %s", s.Channel.Value, s.Extender.Value)
		}
		line(0, "device %q database %s %s %s%s", d.Name.Target.Text(), s.DeviceType.Value, s.CodeSet.Value, s.Brand.Value, rf)
		for _, r := range d.Keys {
			k := r.Target
			label := ""
			if k.Label.Target != nil {
				label = fmt.Sprintf(" %q", k.Label.Target.Text())
			}
			line(1, "%s %d%s", k.Kind, k.KeyID.Value, label)
			actions(2, k.ActionList.Target)
		}
		for p := d.FirstPage.Target; p != nil; p = p.Next.Target {
			line(1, "page %q", p.Name.Target.Text())
			items(2, p.Items)
		}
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
	for _, name := range []string{"ng-example.pcf", "neo-example.ncf", "ipronto-example.icf", "pro41-example.xcf"} {
		data, err := os.ReadFile("testdata/" + name)
		if err != nil {
			f.Fatal(err)
		}
		example, err := Decode(data)
		if err != nil {
			f.Fatal(err)
		}
		f.Add("", data)
		f.Add(example.Comment, example.XML)
	}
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
		if invalid := (*ccf.ValidationError)(nil); errors.As(err, &invalid) {
			return
		}
		if err != nil || !bytes.Equal(saved, data) {
			t.Errorf("a save without an edit changed the file: %v", err)
		}
	})
}

// TestDecodeMemory catches a small file that needs gigabytes, because many records
// repeat one long text, or because it has very many problems.
func TestDecodeMemory(t *testing.T) {
	const roots = "<Roots><ROOT><UserCF/></ROOT></Roots>"
	long := strings.Repeat("x", 100_000)
	var items strings.Builder
	for id := range 1000 {
		fmt.Fprintf(&items, `<ITEM id="%d"><BUTTON><Label id="1"/></BUTTON></ITEM>`, id)
	}
	for _, test := range []struct{ name, version, text string }{
		{"key comment", "Type:000\nVersion:001.000\n", `<Items><item id="1"><type>3908</type><!--` + long + `--><a/></item></Items><Modules><module id="1"><type>8004</type>` +
			strings.Repeat(`<key id="1"/>`, 1000) + `</module></Modules><CFRoots><cfroot/></CFRoots>`},
		{"label", "Type:007\nVersion:003.001\n", `<Strings><STRING id="1"><Value>` + long + `</Value></STRING></Strings><Items>` + items.String() + `</Items>` + roots},
		{"problems", "Type:007\nVersion:003.001\n", `<Pages><PAGE id="1">` + strings.Repeat(`<Item id="9"/>`, 5000) + `</PAGE></Pages>` + roots},
	} {
		data := xmlArchive(t, test.version, []byte("<ConfigurationFile>"+test.text+"</ConfigurationFile>"))
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		if f, err := Decode(data); err == nil {
			if n := len(f.Validate()); n > 2*(maxDiagnostics+1) {
				t.Errorf("%s: got %d diagnostics", test.name, n)
			}
		}
		runtime.ReadMemStats(&after)
		if size := (after.TotalAlloc - before.TotalAlloc) >> 20; size > 48 {
			t.Errorf("%s: a file of %d bytes needs %d MiB", test.name, len(data), size)
		}
	}
}
