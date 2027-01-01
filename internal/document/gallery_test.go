package document

import (
	"slices"
	"testing"

	"github.com/wimpysworld/Prontosaurus/internal/gallery"
)

// TestInsertOnEachModel catches an item of the default set that gives a file that
// does not open again.
func TestInsertOnEachModel(t *testing.T) {
	sets := gallery.Sets()
	for n, name := range Models() {
		open := func(c Configuration, err error) *Document {
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			d := new(Document)
			d.Open(c)
			return d
		}
		d := open(New(n))
		set := slices.IndexFunc(sets, func(s gallery.Set) bool { return s.Fits(d.GalleryScreen(), n < 6) })
		if set < 0 {
			t.Errorf("%s has no set", name)
			continue
		}
		item := sets[set].Items()[0] // Its label is a symbol.
		if err := d.InsertItem(item, nil); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		data, err := d.Encode()
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		e := open(loadData(data, d.FileName()))
		e.SelectControl(len(e.Controls) - 1)
		again, err := e.GalleryItem()
		if err != nil || again.Label != item.Label || e.HasProblems() {
			t.Errorf("%s: got the label %q, want %q (%v)", name, again.Label, item.Label, err)
		}
	}
}
