package ccf

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// After each of these errors, WriteChecked has changed nothing.
var (
	// ErrCopy tells that the disk did not keep a correct copy.
	ErrCopy = errors.New("the saved copy is not valid")
	// ErrChanged tells that the file does not have the known content.
	ErrChanged  = errors.New("another program changed the file")
	ErrReadOnly = errors.New("the file is read-only")
	// ErrNotRegular tells that the path names a pipe or a device, for example.
	ErrNotRegular = errors.New("it is not an ordinary file")
)

// Save writes the configuration to path. It replaces an existing file only
// after it has read back and checked a complete copy in the same directory.
// When known is not nil, the existing file must still have that content.
func (f *File) Save(path string, known []byte) error {
	data, err := f.Encode()
	if err != nil {
		return err
	}
	return WriteChecked(path, data, known, func(data []byte) error {
		saved, err := Decode(data)
		if err != nil {
			return err
		}
		_, err = saved.Encode()
		return err
	})
}

// WriteChecked is the part of Save that every file format shares. The check
// gets the data of the copy before the copy replaces the file.
func WriteChecked(path string, data, known []byte, check func([]byte) error) (err error) {
	// A rename over a symbolic link replaces the link and not its target.
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	// The umask of the person limits a new file. A copy of an existing file is
	// private until it gets the mode of that file.
	existing, err := os.Stat(path)
	mode := fs.FileMode(0o600)
	if errors.Is(err, fs.ErrNotExist) {
		mode = 0o666
	} else if err != nil {
		return err
	} else if err := replaceable(path, existing.Mode()); err != nil {
		return err
	}

	// Without the name of the file, because that can have the largest length.
	name := filepath.Join(filepath.Dir(path), "."+rand.Text())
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
	if err := checkCopy(temp.Name(), data, check); err != nil {
		return fmt.Errorf("%w, so %s is unchanged: %w", ErrCopy, path, err)
	}
	if known != nil { // As late as possible, because the write takes time.
		now, err := ReadRegular(path, int64(len(known))+1)
		if err == nil && !bytes.Equal(now, known) {
			err = ErrChanged
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if existing != nil {
		if err := os.Chmod(temp.Name(), existing.Mode().Perm()); err != nil {
			return err
		}
	}
	return os.Rename(temp.Name(), path)
}

// WriteNew is WriteChecked for a file that must not exist. It takes the name
// first, so that it replaces no file that another program makes at this time.
func WriteNew(path string, data []byte, check func([]byte) error) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666) //nolint:gosec // The umask limits it, as in WriteChecked.
	if err != nil {
		return err
	}
	if err = f.Close(); err == nil {
		err = WriteChecked(path, data, []byte{}, check) // The file must still be empty.
	}
	if err != nil {
		if info, statErr := os.Lstat(path); statErr == nil && info.Size() == 0 {
			_ = os.Remove(path)
		}
	}
	return err
}

// FreeName returns path, or a name with a number when that file exists.
func FreeName(path string) string {
	ext := filepath.Ext(path)
	free := path
	for n := 2; ; n++ {
		if _, err := os.Lstat(free); err != nil {
			return free
		}
		free = fmt.Sprintf("%s %d%s", strings.TrimSuffix(path, ext), n, ext)
	}
}

// replaceable refuses a file that the person cannot write. A rename needs only
// the permission to write in the directory.
func replaceable(path string, mode fs.FileMode) error {
	if !mode.IsRegular() {
		return fmt.Errorf("%w: its mode is %v", ErrNotRegular, mode)
	}
	f, err := os.OpenFile(path, os.O_WRONLY, 0) //nolint:gosec // The person chose the path.
	if err == nil {
		err = f.Close()
	}
	if errors.Is(err, fs.ErrPermission) || mode&0o222 == 0 { // An administrator can write any file.
		return fmt.Errorf("%w: its mode is %v", ErrReadOnly, mode)
	}
	return err
}

// ReadRegular reads at most limit bytes of a file. A pipe or a device is an
// error, because a read of it can wait for ever.
func ReadRegular(path string, limit int64) ([]byte, error) {
	info, err := os.Stat(path)
	switch {
	case err != nil:
		return nil, err
	case info.IsDir():
		return nil, syscall.EISDIR
	case !info.Mode().IsRegular():
		return nil, fmt.Errorf("%w: its mode is %v", ErrNotRegular, info.Mode())
	}
	f, err := os.Open(path) //nolint:gosec // The person chose the path.
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, limit))
}

func checkCopy(path string, want []byte, check func([]byte) error) error {
	got, err := os.ReadFile(path) //nolint:gosec // WriteChecked created this file.
	if err != nil {
		return err
	}
	if !bytes.Equal(got, want) {
		return errors.New("the disk returned different data")
	}
	return check(got)
}
