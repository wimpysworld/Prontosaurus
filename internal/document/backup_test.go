package document

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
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

// Save over a raw backup to catch the loss of the backup. The second one has no
// read permission, so nobody can tell what it is.
func TestSaveKeepsBackup(t *testing.T) {
	backup, err := os.ReadFile("../ngdata/testdata/grey-example.bin")
	if err != nil {
		t.Fatal(err)
	}
	c, err := New(0)
	if err != nil {
		t.Fatal(err)
	}
	var d Document
	d.Open(c)
	data, err := d.Encode()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []os.FileMode{0o600, 0o200} {
		path := filepath.Join(t.TempDir(), "backup.bin")
		//nolint:gosec // The path is in a temporary folder.
		if err := errors.Join(os.WriteFile(path, backup, 0o600), os.Chmod(path, mode)); err != nil {
			t.Fatal(err)
		}
		failed := Save(data, path, nil)
		if err := os.Chmod(path, 0o600); err != nil { //nolint:gosec // The test reads it again.
			t.Fatal(err)
		}
		if got, err := os.ReadFile(path); failed == nil || err != nil || !bytes.Equal(got, backup) {
			t.Errorf("mode %o: the save replaced the backup, or gave no error: %v", mode, failed)
		}
	}
}
