package pcf

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image/color"
	"os"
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
	power := `20 device "TV" > page "Main" > frame 21 > button "Power"`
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
