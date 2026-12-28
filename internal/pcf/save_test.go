package pcf

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// TestSaveRenamedControl catches the loss of the archive comment, without which
// the vendor editors refuse the file, and any change other than the new label.
func TestSaveRenamedControl(t *testing.T) {
	source, err := os.ReadFile("testdata/ng-example.pcf")
	if err != nil {
		t.Fatal(err)
	}
	f, err := Decode(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range f.Items {
		if i.ID == 20 {
			f.SetText(&i.Label, []byte("Lamp & TV"))
		}
	}
	path := filepath.Join(t.TempDir(), "copy.pcf")
	if err := f.Save(path, nil); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	before, after := openArchive(t, source), openArchive(t, saved)
	if want := "Type:007\nVersion:003.001\n"; after.Comment != want {
		t.Errorf("the archive comment is %q, want %q", after.Comment, want)
	}
	if len(after.File) != len(before.File) {
		t.Fatalf("got %d members, want %d", len(after.File), len(before.File))
	}
	for n, old := range before.File {
		now := after.File[n]
		if now.Name == "/ConfigEdit.xml" && old.Name == now.Name {
			want := strings.Replace(content(t, old), "<Value>Power</Value>", `<Value>Lamp \x26 TV</Value>`, 1)
			if got := content(t, now); got != want {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
			continue
		}
		if !reflect.DeepEqual(now.FileHeader, old.FileHeader) || raw(t, now) != raw(t, old) {
			t.Errorf("member %d changed from %+v to %+v", n, old.FileHeader, now.FileHeader)
		}
	}
}

// TestSaveWindowsComment catches the refusal of a file whose archive comment has
// the line ends of Windows, and a change of that comment on saving.
func TestSaveWindowsComment(t *testing.T) {
	example, err := os.ReadFile("testdata/ng-example.pcf")
	if err != nil {
		t.Fatal(err)
	}
	// The comment and its length, in two bytes, are the end of the archive.
	end := len(example) - len(openArchive(t, example).Comment) - 2
	for _, comment := range []string{"Type:013\r\nVersion:003.000\r\n", "Type:013\r\nVersion:003.001"} {
		source := slices.Concat(example[:end], []byte{byte(len(comment) & 0xff), 0}, []byte(comment))
		f, err := Decode(source)
		if err != nil {
			t.Errorf("%q: %v", comment, err)
			continue
		}
		f.SetText(&f.Items[0].Label, []byte("Lamp"))
		saved, err := f.Encode()
		if err != nil {
			t.Fatal(err)
		}
		if got := openArchive(t, saved).Comment; got != comment || bytes.Equal(saved, source) {
			t.Errorf("the archive comment of the edited file is %q, want %q", got, comment)
		}
	}
}

// TestSaveUnknownTimerRecord catches the loss of a record with an unknown
// meaning in a file without a timer.
func TestSaveUnknownTimerRecord(t *testing.T) {
	const unknown = "<UserTimers>\n<FOO id=\"1\">keep me</FOO>\n</UserTimers>\n"
	f := decoded(t, withXML(t, "testdata/ng-example.pcf", func(xml string) string {
		return strings.Replace(xml, "<Roots>", unknown+"<Roots>", 1)
	}))
	f.SetText(&f.Items[0].Label, []byte("Lamp"))
	if saved := decoded(t, encoded(t, f)); !strings.Contains(string(saved.XML), unknown) {
		t.Errorf("the saved file does not have %q", unknown)
	}
}

// withXML returns an archive with another ConfigEdit.xml.
func withXML(t *testing.T, path string, change func(string) string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	r := openArchive(t, data)
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, f := range r.File {
		if f.Name != "/ConfigEdit.xml" {
			if err := w.Copy(f); err != nil {
				t.Fatal(err)
			}
			continue
		}
		member, err := w.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(member, change(content(t, f))); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(w.SetComment(r.Comment), w.Close()); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func openArchive(t *testing.T, data []byte) *zip.Reader {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		t.Fatal(err)
	}
	return r
}

func content(t *testing.T, f *zip.File) string {
	t.Helper()
	r, err := f.Open()
	if err != nil {
		t.Fatal(err)
	}
	return readAll(t, r)
}

func raw(t *testing.T, f *zip.File) string {
	t.Helper()
	r, err := f.OpenRaw()
	if err != nil {
		t.Fatal(err)
	}
	return readAll(t, r)
}

func readAll(t *testing.T, r io.Reader) string {
	t.Helper()
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
