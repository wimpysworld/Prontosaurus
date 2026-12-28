package document

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Merge devices with a macro that uses a device that is not chosen. It catches a
// link to a record of the other file, whose id or address has another meaning in
// the open one.
func TestMergeWithoutTarget(t *testing.T) {
	for _, c := range []struct {
		path        string
		chosen      []string
		links, left int
	}{
		{"../ccf/testdata/ru940-example.ccf", []string{"TV", "Macros"}, 1, 2},
		// Two actions stay behind, and a button and a key share their list.
		{"../pcf/testdata/ng-example.pcf", []string{"TV"}, 1, 4},
		// The action that stays behind has a link that the model does not know.
		{"../pcf/testdata/neo-example.ncf", []string{"Hi-fi"}, 2, 1},
	} {
		t.Run(filepath.Base(c.path), func(t *testing.T) {
			original, err := os.ReadFile(c.path)
			if err != nil {
				t.Fatal(err)
			}
			load := func(path string) Configuration {
				t.Helper()
				file, err := Load(path)
				if err != nil {
					t.Fatal(err)
				}
				return file
			}
			var d Document
			d.Open(load(c.path))
			same := func(when string) {
				t.Helper()
				if data, err := d.Encode(); err != nil || !bytes.Equal(data, original) {
					t.Errorf("%s, the file is not the original: %v", when, err)
				}
			}
			source, err := d.CanMerge(load(c.path))
			if err != nil {
				t.Fatal(err)
			}
			var chosen []ID
			for _, device := range source.Devices() {
				if slices.Contains(c.chosen, device.Name) {
					chosen = append(chosen, device.ID)
				}
			}
			summary, err := d.PreviewMerge(source, chosen)
			if err != nil {
				t.Fatal(err)
			}
			if summary.Links != c.links || len(summary.Left) != c.left {
				t.Errorf("the summary is %+v, want %d links and %d entries", summary, c.links, c.left)
			}
			same("after the preview")

			if err := d.MergeDevices(source, chosen); err != nil {
				t.Fatal(err)
			}
			data, err := d.Encode()
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "merged")
			if err := Save(data, path, nil); err != nil {
				t.Fatal(err)
			}
			var saved Document
			saved.Open(load(path))
			copies := map[ID]bool{}
			for _, name := range c.chosen {
				var last ID
				for _, r := range saved.Rows {
					if r.Panel.IsZero() && r.Text == name {
						last = r.Device
					}
				}
				copies[last] = true
			}
			links := 0
			for device := range copies {
				lists := []ID{saved.format.list(device, 0)}
				for _, k := range saved.format.hardKeys(device) {
					lists = append(lists, saved.format.list(device, k.List))
				}
				panels, _ := saved.Panels(device)
				for _, p := range panels {
					buttons, _ := saved.Buttons(p)
					for _, b := range buttons {
						lists = append(lists, saved.format.list(b, 0))
					}
				}
				for _, list := range lists {
					for _, s := range saved.Steps(list) {
						if s.Device.IsZero() {
							continue
						}
						if links++; !copies[s.Device] {
							t.Errorf("an action of a copy uses %q of the open file", saved.Name(s.Device))
						}
					}
				}
			}
			if links == 0 {
				t.Error("the copies have no link")
			}
			d.Undo()
			same("after the undo")
		})
	}
}
