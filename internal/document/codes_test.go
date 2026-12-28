package document

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Import a list with a damaged third line to catch a partial import.
func TestRefuseDamagedCodeList(t *testing.T) {
	d := openExample(t)
	original, err := d.Encode()
	if err != nil {
		t.Fatal(err)
	}
	const good = "0000 006D 0001 0000 0010 0020\n"
	path := filepath.Join(t.TempDir(), "codes.csv")
	if err := os.WriteFile(path, []byte("One,"+good+"Two,"+good+"Three,0000 006D 0001 0000 0010\nFour,"+good), 0o600); err != nil {
		t.Fatal(err)
	}

	devices, _ := d.Devices()
	use, err := d.ImportCodes(devices[1])(path)
	if err == nil {
		_, err = use()
	}
	if err == nil || !strings.HasPrefix(err.Error(), "line 3: ") {
		t.Errorf("the error is %v, and it must name line 3", err)
	}
	if after, err := d.Encode(); err != nil || !bytes.Equal(after, original) {
		t.Errorf("the file changed (%v)", err)
	}
	if d.CanUndo() || d.Changed {
		t.Error("the history has a step")
	}
}
