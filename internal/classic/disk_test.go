//go:build unix

package classic

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// TestBackupFullDisk catches a write error that damages the older backup, and a
// write to the remote without a backup. A limit on the size of a file stops the
// write in the middle, as a full disk does.
func TestBackupFullDisk(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		file := newFile(t, ccf.CapabilityGrey, 300*1024)
		dir := t.TempDir()
		path := filepath.Join(dir, "backup.ccf")
		old := []byte("the older backup")
		if err := os.WriteFile(path, old, 0o600); err != nil {
			t.Fatal(err)
		}
		var limit syscall.Rlimit
		if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
			t.Fatal(err)
		}
		small := limit
		small.Cur = 200 * 1024 // Above the files that the testing package writes.
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &small); err != nil {
			t.Fatal(err)
		}
		log := &Log{}
		s := newSim(file, ccf.CapabilityGrey)
		r := &Remote{port: s, log: log}
		err := r.Backup(t.Context(), path, nil)
		_, writeErr := r.Write(t.Context(), example(t, "ru940-example.ccf"), RU940, noStage, backUpTo(filepath.Join(dir, "new.ccf")))
		if restoreErr := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit); restoreErr != nil {
			t.Fatal(restoreErr)
		}
		if !errors.Is(err, syscall.EFBIG) || !strings.Contains(log.String(), `cannot save "backup.ccf": write`) {
			t.Errorf("the error is %v, and the log is:\n%s", err, log)
		}
		if !errors.Is(writeErr, syscall.EFBIG) || s.downloads != 0 {
			t.Errorf("the write gives %v after %d commands", writeErr, s.downloads)
		}
		if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, old) {
			t.Errorf("the older backup is now %q (%v)", got, err)
		}
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
			t.Errorf("got %d files, want 1 (%v)", len(entries), err)
		}
		checkLog(t, log.String(), dir, file)
	})
}
