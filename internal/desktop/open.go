package desktop

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/hajimehoshi/dialog"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// An RU940 holds 1404 KiB, so a larger file is not a configuration for it.
const maxFile = 4 << 20

// opened is the result of an attempt to open a file. Both fields are empty
// when the person cancels the file chooser.
type opened struct {
	configuration
	err error
}

// openFile runs find and loads the file that it returns, away from the
// goroutine of the window. Tick collects the result.
func (w *window) openFile(find func() (string, error)) {
	if w.opening != nil {
		return
	}
	done := make(chan opened, 1)
	w.opening = done
	go func() {
		path, err := find()
		switch {
		case errors.Is(err, dialog.ErrCancelled):
			done <- opened{}
		case err != nil:
			done <- opened{err: fmt.Errorf("cannot open the file chooser: %w", err)}
		default:
			c, err := load(path)
			if err != nil {
				err = fmt.Errorf("cannot open %s: %w", filepath.Base(path), err)
			}
			done <- opened{c, err}
		}
	}()
}

func choose() (path string, err error) {
	// The library panics when GTK 3 is missing or has no display.
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	return dialog.File().Title("Open a configuration").
		Filter("Pronto configurations (*.ccf)", "ccf", "CCF").Filter("All files", "*").Load()
}

func load(path string) (configuration, error) {
	data, err := read(path)
	if err != nil {
		return configuration{}, err
	}
	file, err := ccf.Decode(data)
	if err != nil {
		return configuration{}, err
	}
	users, err := countIconUsers(file)
	if err != nil {
		return configuration{}, err
	}
	return configuration{file, path, file.Validate(), users}, nil
}

func read(path string) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // The person chose the path.
	if err != nil {
		return nil, reason(err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil {
		return nil, reason(err)
	}
	if len(data) > maxFile {
		return nil, fmt.Errorf("it is larger than %d MiB", maxFile>>20)
	}
	return data, nil
}

// reason drops the path, which the message already names.
func reason(err error) error {
	var p *fs.PathError
	if errors.As(err, &p) {
		return p.Err
	}
	return err
}
