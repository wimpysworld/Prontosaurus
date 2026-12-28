package xcf

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestSaveRenamedButton catches a save that changes a file without an edit, and a
// rename that changes a script, a line end in a script, a library or any other
// part of the file.
func TestSaveRenamedButton(t *testing.T) {
	source := readExample(t)
	f, err := Decode(source)
	if err != nil {
		t.Fatal(err)
	}
	if same, err := f.Encode(); err != nil || !bytes.Equal(same, source) {
		t.Fatalf("a save without an edit changed the file: %v", err)
	}
	f.Activities[1].Pages[0].Items[1].Items[0].Label.Text.Value = "Lamp & TV\n<1>"
	path := filepath.Join(t.TempDir(), "copy.xcf")
	if err := f.Save(path, nil); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	before, after := openZIP(t, source), openZIP(t, saved)
	if after.Comment != before.Comment || len(after.File) != len(before.File) {
		t.Fatalf("got comment %q and %d members", after.Comment, len(after.File))
	}
	for n, old := range before.File {
		now := after.File[n]
		if now.Name == "ConfigEdit.xml" && old.Name == now.Name {
			want := strings.Replace(read(t, old.Open), "<Text>Power</Text>", "<Text>Lamp &amp; TV\r\n&lt;1&gt;</Text>", 1)
			if read(t, now.Open) != want {
				t.Error("the XML has another change than the new label")
			}
			continue
		}
		if !reflect.DeepEqual(now.FileHeader, old.FileHeader) || read(t, now.Open) != read(t, old.Open) {
			t.Errorf("the member %q changed", old.Name)
		}
	}
}

// TestHasPassword catches a file with a password that opens without the warning.
func TestHasPassword(t *testing.T) {
	source := readExample(t)
	empty := change(t, source, func(_ string, data []byte) []byte {
		return bytes.Replace(data, []byte("<PassPhrase>example-password</PassPhrase>"), []byte("<PassKey /><PassPhrase></PassPhrase>"), 1)
	})
	for _, test := range []struct {
		name string
		data []byte
		want bool
	}{{"example", source, true}, {"empty", empty, false}} {
		f, err := Decode(test.data)
		if err != nil {
			t.Fatal(err)
		}
		if got := f.HasPassword(); got != test.want {
			t.Errorf("%s: got %t", test.name, got)
		}
	}
}

func openZIP(t *testing.T, data []byte) *zip.Reader {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func read(t *testing.T, open func() (io.ReadCloser, error)) string {
	t.Helper()
	r, err := open()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestSavePanelBesideGroup catches a save without an edit that deletes the items of
// a group, because the same record has a panel before it.
func TestSavePanelBesideGroup(t *testing.T) {
	source := change(t, readExample(t), func(_ string, data []byte) []byte {
		return bytes.Replace(data, []byte("<Group>"), []byte("<Panel></Panel><Group>"), 1)
	})
	f, err := Decode(source)
	if err != nil {
		t.Fatal(err)
	}
	if same, err := f.Encode(); err != nil || !bytes.Equal(same, source) {
		t.Errorf("a save without an edit changed the file: %v", err)
	}
}
