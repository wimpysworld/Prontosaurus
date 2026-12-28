package pcf

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"os"
	"slices"
	"testing"

	"github.com/wimpysworld/Prontosaurus/internal/archive"
)

// Add an image whose file name differs only in letter case from an existing one,
// to catch an overwritten member. Windows and Decode ignore the case.
func TestAddImageWithTakenName(t *testing.T) {
	example, err := os.ReadFile("testdata/ng-example.pcf")
	if err != nil {
		t.Fatal(err)
	}
	// The last image record has the id 5.
	const taken = "/Bitmaps/BITMAP_ID6.PNG"
	old := []byte("the old bytes")
	before := openArchive(t, example)
	var source bytes.Buffer
	w := zip.NewWriter(&source)
	for _, m := range before.File {
		if err := w.Copy(m); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.WriteMember(w, zip.FileHeader{Name: taken}, old); err != nil {
		t.Fatal(err)
	}
	if err := w.SetComment(before.Comment); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	f, err := Decode(source.Bytes())
	if err != nil {
		t.Fatal(err)
	}

	picture := image.NewNRGBA(image.Rect(0, 0, 7, 4))
	want := color.NRGBA{10, 20, 30, 40}
	picture.SetNRGBA(6, 3, want)
	b, err := NewBitmap(picture, false)
	if err != nil {
		t.Fatal(err)
	}
	item := func(f *File) *Item {
		return f.Items[slices.IndexFunc(f.Items, func(i *Item) bool { return i.ID == 24 })]
	}
	f.SetImage(item(f), false, b)
	saved, err := f.Encode()
	if err != nil {
		t.Fatal(err)
	}
	f, err = Decode(saved)
	if err != nil {
		t.Fatal(err)
	}
	if got := f.members[archive.Key(taken[1:])]; got == nil || !bytes.Equal(got.Data, old) {
		t.Errorf("the old member is %+v, want its old bytes", got)
	}
	shown := item(f).BitmapNormal.Target
	if name := shown.FileName.Value; name != `.\Bitmaps\Bitmap_id7.png` {
		t.Errorf("the name of the new image is %q", name)
	}
	img, err := shown.Image()
	if err != nil {
		t.Fatal(err)
	}
	if got := color.NRGBAModel.Convert(img.At(6, 3)); got != want {
		t.Errorf("the control shows %v, want %v", got, want)
	}
}
