package desktop

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

// Fail a save during close to catch loss of the open document. The directory
// of the file goes away, as when a person removes a disk.
func TestFailSaveDuringClose(t *testing.T) {
	original, err := os.ReadFile("../ccf/testdata/ru940-example.ccf")
	if err != nil {
		t.Fatal(err)
	}
	disk := filepath.Join(t.TempDir(), "disk")
	if err := os.Mkdir(disk, 0o750); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(disk, "remote.ccf")
	if err := os.WriteFile(path, original, 0o600); err != nil { //nolint:gosec // The test made the path.
		t.Fatal(err)
	}
	c, err := document.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	var w window
	w.doc.Open(c)
	file := w.doc.File()
	devices, _ := w.doc.Devices()
	panels, _ := w.doc.Panels(devices[1])
	buttons, _ := w.doc.Buttons(panels[0])
	button := buttons[0]
	if err := w.doc.Rename(button, "Edited"); err != nil {
		t.Fatal(err)
	}
	removed := disk + "-removed"
	if err := os.Rename(disk, removed); err != nil {
		t.Fatal(err)
	}

	w.close()
	if w.quit || w.question.again == nil {
		t.Fatal("the window closed without a question")
	}
	w.answerSave()
	if w.loading == nil {
		t.Fatalf("no save started: %s", w.notice.text)
	}
	w.finish(<-w.loading)

	if w.quit {
		t.Error("the window closed after a failed save")
	}
	if w.notice.title == "" {
		t.Error("the window does not show the failure")
	}
	if w.doc.File() != file || w.doc.Path != path || !w.doc.Changed || w.doc.Name(button) != "Edited" {
		t.Error("the open document lost its edit")
	}
	if now, err := os.ReadFile(filepath.Join(removed, "remote.ccf")); err != nil || !bytes.Equal(now, original) {
		t.Errorf("the original file changed: %v", err)
	}
}
