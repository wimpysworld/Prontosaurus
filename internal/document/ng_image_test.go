package document

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/wimpysworld/Prontosaurus/internal/ngdata"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// TestSharedTransparency catches a canvas that shows an imported image as opaque when
// the data for a colour remote makes a part of it transparent.
func TestSharedTransparency(t *testing.T) {
	c, err := Load("../pcf/testdata/ng-example.pcf")
	if err != nil {
		t.Fatal(err)
	}
	var d Document
	d.Open(c)
	if err := d.AddPart(PartButton); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 20, 20))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	img.Set(10, 10, color.Black) // The white of the first pixel becomes transparent.
	path := filepath.Join(t.TempDir(), "image.png")
	if err := writeImage(path, img); err != nil {
		t.Fatal(err)
	}
	button := d.Button()
	for _, pressed := range []bool{false, true} {
		use, err := d.ImportImage(button, pressed)(path)
		if err != nil {
			t.Fatal(err)
		}
		use()
	}
	button.record.(*pcf.Item).BitmapPressed.Target.Transparency = "UpperLeftTransparency"
	d.Show(d.Device, d.Shown)

	saved, err := d.Encode()
	if err != nil {
		t.Fatal(err)
	}
	data, _, err := ngdata.Encode(saved, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	back, _, err := ngdata.Convert(data, "007")
	if err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(t.TempDir(), "back.pcf")
	if err := os.WriteFile(path, back, 0o600); err != nil {
		t.Fatal(err)
	}
	if c, err = Load(path); err != nil {
		t.Fatal(err)
	}
	var remote Document
	remote.Open(c)
	for _, r := range remote.Rows {
		if r.Text == d.Name(d.Shown) && !r.Panel.IsZero() {
			remote.Show(r.Device, r.Panel)
		}
	}
	if !bytes.Equal(remote.Screen.Pix, d.Screen.Pix) {
		t.Error("the canvas differs from the data for the remote")
	}
}
