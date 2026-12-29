package desktop

import (
	"fmt"
	"strings"
	"testing"

	"github.com/wimpysworld/Prontosaurus/internal/classic"
)

// A write that lost the port after its command has no known result. The window
// must not tell that nothing was written, although the cause is a failure of the
// port, and the person stopped the work.
func TestLostWriteIsNotNothingWritten(t *testing.T) {
	err := &classic.UncertainError{Backup: "backup.ccf", Err: fmt.Errorf("block 3: %w", classic.ErrLost)}
	o := sendOutcome("/dev/ttyUSB0", "backup.ccf", false, err, classic.Sending, true, true)
	if o.level != 1 || !o.restores || o.said != "" {
		t.Errorf("the outcome is %+v, and it must be a warning that offers the backup", o)
	}
	if strings.Contains(o.title+o.text, "Nothing was written") {
		t.Errorf("the outcome tells that nothing was written: %q %q", o.title, o.text)
	}
}
