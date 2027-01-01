package document

import (
	"archive/zip"
	"bytes"
	"image"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/wimpysworld/Prontosaurus/internal/gallery"
)

// The start of each image is good, so only the limit can refuse the large one. A
// damaged layout must not stop the import of the rest.
func TestImportZIPRefusesBadEntries(t *testing.T) {
	small, err := encodePNG(image.NewGray(image.Rect(0, 0, 2, 2)))
	if err != nil {
		t.Fatal(err)
	}
	layout, err := os.ReadFile("../ccf/testdata/ru940-example.ccf")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for name, data := range map[string][]byte{
		"set/good.png": small, "set/layout.ccf": layout, "set/damaged.ccf": layout[:len(layout)/2], "set/large.png": append(bytes.Clone(small), make([]byte, maxFile)...),
	} {
		f, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "set.zip")
	if err := os.WriteFile(file, out.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := ImportItems(file, gallery.Colour)
	var categories []string
	for _, i := range r.Items {
		categories = append(categories, i.Category)
	}
	slices.Sort(categories)
	if err != nil || !slices.Equal(categories, []string{"layout", "set"}) || r.images != 1 || r.layouts != 1 {
		t.Errorf("got items of %q, %q, %v", categories, r.RefusedText(), err)
	}
}

// A button of another person must not bring an action into the file.
func TestImportLayoutWithoutActions(t *testing.T) {
	for _, file := range []string{
		"../ccf/testdata/ru940-example.ccf", "../ccf/testdata/ru970-example.ccf", "../pcf/testdata/ng-example.pcf",
	} {
		r, err := ImportItems(file, "")
		if err != nil {
			t.Fatal(file, err)
		}
		c, err := Load(file)
		if err != nil {
			t.Fatal(err)
		}
		var d Document
		d.Open(c)
		if !slices.ContainsFunc(r.Items, func(i gallery.Item) bool { return i.Button }) {
			t.Errorf("%s gives no button", file)
		}
		for _, i := range r.Items {
			if err := d.InsertItem(i, nil); err != nil {
				t.Fatal(file, err)
			}
			if steps := d.Steps(d.ShownActions()); i.Button && len(steps) > 0 {
				t.Errorf("%s: %s has %d actions", file, i.Name, len(steps))
			}
		}
	}
}
