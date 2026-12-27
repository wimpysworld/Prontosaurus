package ccf

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Save writes the configuration to path. It replaces an existing file only
// after it has read back and checked a complete copy in the same directory.
func (f *File) Save(path string) (err error) {
	data, err := f.Encode()
	if err != nil {
		return err
	}
	// The umask of the person limits a new file. A copy of an existing file is
	// private until it gets the mode of that file.
	existing, err := os.Stat(path)
	mode := fs.FileMode(0o600)
	if errors.Is(err, fs.ErrNotExist) {
		mode = 0o666
	} else if err != nil {
		return err
	}

	name := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+"."+rand.Text())
	temp, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode) //nolint:gosec // The person chose the path.
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = temp.Close()
			_ = os.Remove(temp.Name())
		}
	}()
	if _, err := temp.Write(data); err != nil {
		return err
	}
	if err := temp.Sync(); err != nil {
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := checkCopy(temp.Name(), data); err != nil {
		return fmt.Errorf("the saved copy is not valid, so %s is unchanged: %w", path, err)
	}
	if existing != nil {
		if err := os.Chmod(temp.Name(), existing.Mode().Perm()); err != nil {
			return err
		}
	}
	return os.Rename(temp.Name(), path)
}

func checkCopy(path string, want []byte) error {
	got, err := os.ReadFile(path) //nolint:gosec // Save created this file.
	if err != nil {
		return err
	}
	if !bytes.Equal(got, want) {
		return errors.New("the disk returned different data")
	}
	saved, err := Decode(got)
	if err != nil {
		return err
	}
	_, err = saved.Encode()
	return err
}
