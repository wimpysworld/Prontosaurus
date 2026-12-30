package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wimpysworld/Prontosaurus/internal/classic"
)

// A write that lost the port after its command has no known result. The window
// must not tell that nothing was written, although the cause is a failure of the
// port, and the person stopped the work.
func TestLostWriteIsNotNothingWritten(t *testing.T) {
	err := &classic.UncertainError{Backup: "backup.ccf", Err: fmt.Errorf("block 3: %w", classic.ErrLost)}
	o := sendOutcome("/dev/ttyUSB0", "backup.ccf", sendFile, err, true)
	if o.level != 1 || !o.rescues || o.said != "" {
		t.Errorf("the outcome is %+v, and it must be a warning that offers the backup", o)
	}
	if strings.Contains(o.title+o.text, "Nothing was written") {
		t.Errorf("the outcome tells that nothing was written: %q %q", o.title, o.text)
	}
}

// Without a backup, a write destroys what no file holds. So a copy must not count
// when the remote has a change, or when the file of the copy is gone or changed.
func TestKnownCopy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "backup.ccf")
	if err := os.WriteFile(path, []byte("a configuration"), 0o600); err != nil {
		t.Fatal(err)
	}
	status := classic.Status{Size: 15, Date: "20001206", Time: "231247"}
	c, ok := copyAt(path, status)
	if got := knownCopy(c, status); !ok || got != path {
		t.Errorf("an unchanged remote gives %q, want %q", got, path)
	}
	changed := status
	changed.Dirty = true
	if got := knownCopy(c, changed); got != "" {
		t.Errorf("a remote with a change gives %q", got)
	}
	if err := os.WriteFile(path, []byte("another content"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := knownCopy(c, status); got != "" {
		t.Errorf("a changed file gives %q", got)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if got := knownCopy(c, status); got != "" {
		t.Errorf("a missing file gives %q", got)
	}
}
