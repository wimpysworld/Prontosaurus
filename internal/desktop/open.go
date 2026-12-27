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
	"github.com/wimpysworld/Prontosaurus/internal/panel"
)

// An RU940 holds 1404 KiB, so a larger file is not a configuration for it, nor
// an image for its screen.
const maxFile = 4 << 20

// loaded is the result of an attempt to load a file. Both fields are empty
// when the person cancels the file chooser.
type loaded struct {
	use func() // Puts what the file holds in the document.
	err error
}

func (w *window) openFile(find func() (string, error)) {
	w.load(find, func(path string) (func(), error) {
		c, err := load(path)
		return func() { w.doc.open(c) }, err
	})
}

// importImage replaces one image of a button with a file that the person
// chooses.
func (w *window) importImage(b *ccf.Button, pressed bool) {
	file, background := w.doc.file, b.States[panel.State(b, pressed)].Colors.Background()
	w.load(choose("Import an image", "PNG images (*.png)", "png", "PNG"), func(path string) (func(), error) {
		icon, err := readImage(path, background)
		return func() {
			if w.doc.file == file { // Another file can open first.
				w.doc.setImage(b, pressed, icon)
			}
		}, err
	})
}

// load runs find and reads the file that it returns, away from the goroutine
// of the window. Tick collects the result.
func (w *window) load(find func() (string, error), read func(path string) (func(), error)) {
	if w.loading != nil {
		return
	}
	done := make(chan loaded, 1)
	w.loading = done
	go func() {
		path, err := find()
		switch {
		case errors.Is(err, dialog.ErrCancelled):
			done <- loaded{}
		case err != nil:
			done <- loaded{err: fmt.Errorf("cannot open the file chooser: %w", err)}
		default:
			use, err := read(path)
			if err != nil {
				err = fmt.Errorf("cannot open %s: %w", filepath.Base(path), err)
			}
			done <- loaded{use, err}
		}
	}()
}

// choose returns a function that shows the file chooser.
func choose(title, kind string, extensions ...string) func() (string, error) {
	return func() (path string, err error) {
		// The library panics when GTK 3 is missing or has no display.
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("%v", r)
			}
		}()
		return dialog.File().Title(title).Filter(kind, extensions...).Filter("All files", "*").Load()
	}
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
