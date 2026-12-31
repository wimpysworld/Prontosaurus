package desktop

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"time"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/classic"
	"github.com/wimpysworld/Prontosaurus/internal/settings"
)

// backupFolder returns the folder for the files that Write makes, or an empty
// path when the person has no home folder.
func backupFolder() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	if info, err := os.Stat(filepath.Join(home, "Documents")); err == nil && info.IsDir() {
		home = filepath.Join(home, "Documents")
	}
	return filepath.Join(home, "Prontosaurus Backups")
}

// newFile makes the folder, and returns a path in it that no file has. The end is
// the extension of the file.
func newFile(folder, kind string, model classic.Model, end string) (string, error) {
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return "", err
	}
	name := kind + "-" + string(model) + "-" + time.Now().Format("2006-01-02-150405") + "." + end
	return ccf.FreeName(filepath.Join(folder, name)), nil
}

// copyAt returns the record of a file with the configuration that the remote
// holds, or false when the status or the file does not permit one.
func copyAt(path string, s classic.Status) (settings.Copy, bool) {
	sum, err := checksum(path)
	return settings.Copy{Path: path, Sum: sum, Size: s.Size, Date: s.Date, Time: s.Time}, err == nil && s.Size > 0 && !s.Dirty
}

// keepBackup keeps the record of a backup that Back Up made. Without the identity
// of the remote, no older record can count, because the read cleared the flag that
// tells of a change.
func (w *window) keepBackup(path string, id *classic.Identity) {
	var c settings.Copy
	ok := false
	if id != nil {
		c, ok = copyAt(path, id.Status)
	}
	w.link.results <- func() {
		w.keepCopies(func(s *settings.Settings) {
			if ok {
				s.SetCopy(id.Possible, c)
			} else {
				s.Copies = nil
			}
		})
	}
}

// keepCopies changes the records of the copies. When that fails, the disk still
// has the old records, so none counts until the application ends.
func (w *window) keepCopies(change func(s *settings.Settings)) {
	if !w.keep(change) {
		w.link.stale = true
	}
}

// keepSent saves what the person sent, because they can change the open file
// after the write. It returns the path of the new file.
func keepSent(folder string, model classic.Model, data []byte) (string, error) {
	path, err := newFile(folder, "written", model, "ccf")
	if err != nil {
		return "", err
	}
	return path, ccf.WriteNew(path, data, func([]byte) error { return nil })
}

// knownCopy returns the path of the copy when it matches what the remote reports
// and its file is still the same. Otherwise it returns an empty path.
func knownCopy(c settings.Copy, s classic.Status) string {
	if s.Dirty || s.Size != c.Size || s.Date != c.Date || s.Time != c.Time {
		return ""
	}
	if sum, err := checksum(c.Path); err != nil || sum != c.Sum {
		return ""
	}
	return c.Path
}

func checksum(path string) (string, error) {
	data, err := ccf.ReadRegular(path, ccf.TSU6000Memory+1)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}
