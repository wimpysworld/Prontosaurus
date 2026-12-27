package ccf

import (
	"bytes"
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
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	temp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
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
	if err := temp.Chmod(mode); err != nil {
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
