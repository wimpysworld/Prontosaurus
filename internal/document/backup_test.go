package document

import (
	"errors"
	"testing"
)

// Open a raw backup to catch a wrong model, a path that names the
// backup as the file to save, a lost note, and a model with another kind of screen.
func TestOpenBackup(t *testing.T) {
	for name, models := range map[string][2]string{"grey": {"RU960", "RU980"}, "colour": {"RU980", "RU960"}} {
		_, err := Load("../ngdata/testdata/" + name + "-example.bin")
		var b *Backup
		if !errors.As(err, &b) {
			t.Fatalf("%s: got the error %v, want a backup", name, err)
		}
		c, notes, err := b.Open(models[0])
		if err != nil {
			t.Fatal(name, err)
		}
		var d Document
		d.Open(c)
		if d.Model() != models[0] || d.Path != "" || d.FileName() != name+"-example.pcf" || len(notes) != 1 {
			t.Errorf("%s: got the model %q, the path %q, the name %q and the notes %q", name, d.Model(), d.Path, d.FileName(), notes)
		}
		if _, _, err := b.Open(models[1]); err == nil {
			t.Errorf("%s: a %s took the backup", name, models[1])
		}
	}
}
