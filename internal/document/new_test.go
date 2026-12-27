package document

import (
	"path/filepath"
	"testing"
)

// Save and reopen a new file of each model, to catch a missing record that makes
// the file unreadable, and an archive form that makes it read-only.
func TestNewSaveReopen(t *testing.T) {
	for i, model := range Models() {
		t.Run(model, func(t *testing.T) {
			var d Document
			check := func(c Configuration, err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
				d.Open(c)
				if d.HasProblems() || d.ReadOnly() != "" || d.Panel.IsZero() || d.Name(d.Panel) != "Home" {
					t.Fatalf("read-only %q, panel %q, problems %v", d.ReadOnly(), d.Name(d.Panel), d.Problems())
				}
			}
			check(New(i))
			if d.Path != "" {
				t.Errorf("the path is %q", d.Path)
			}
			data, err := d.Encode()
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), d.FileName())
			if err := Save(data, path, nil); err != nil {
				t.Fatal(err)
			}
			check(Load(path))
		})
	}
}
