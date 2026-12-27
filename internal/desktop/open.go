package desktop

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/hajimehoshi/dialog"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// A TSU6000 holds the most of a CCF file, 5952 KiB. So a larger file is not one,
// nor an image for its screen. A Pronto NG file can be larger, and package pcf
// limits what it expands to.
const (
	maxFile = 8 << 20
	maxNG   = 64 << 20
)

// loaded is the result of an attempt to load or save a file. Both fields are empty
// when the person cancels the file chooser.
type loaded struct {
	use func() // Brings the document up to date.
	err error
}

func (w *window) openFile(find func() (string, error)) {
	w.load("open", find, func(path string) (func(), error) {
		c, err := load(path)
		return func() {
			// After a save, read the file again, because it can be the same one.
			w.leave(func() { w.doc.open(c) }, func() { w.openFile(func() (string, error) { return path, nil }) })
		}, err
	})
}

// importImage replaces one image of a button with a file that the person
// chooses.
func (w *window) importImage(b *ccf.Button, pressed bool) {
	file, background := w.doc.file, b.States[panel.State(b, pressed)].Colors.Background()
	images := dialog.File().Title("Import an image").Filter("PNG images (*.png)", "png", "PNG").Filter("All files", "*")
	w.load("open", choose(images.Load), func(path string) (func(), error) {
		icon, err := readImage(path, background, file.HasColor())
		return func() {
			if w.doc.file == file { // Another file can open first.
				w.doc.setImage(b, pressed, icon)
			}
		}, err
	})
}

// busy reports whether a file is on its way or a question waits for an answer.
// No other request can start until then.
func (w *window) busy() bool { return w.loading != nil || w.question.again != nil }

// load runs find and then use with the path that it returns, away from the
// goroutine of the window. Tick collects the result. The verb is for messages.
func (w *window) load(verb string, find func() (string, error), use func(path string) (func(), error)) {
	if w.busy() {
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
			then, err := use(path)
			if err != nil {
				err = fmt.Errorf("cannot %s %s: %w", verb, filepath.Base(path), err)
			}
			done <- loaded{then, err}
		}
	}()
}

func configurations(title string) *dialog.FileBuilder {
	return dialog.File().Title(title).Filter("Pronto configurations (*.ccf, *.pcf)", "ccf", "CCF", "pcf", "PCF").Filter("All files", "*")
}

// choose returns a function that runs show, which shows the file chooser.
func choose(show func() (string, error)) func() (string, error) {
	return func() (path string, err error) {
		// The library panics when GTK 3 is missing or has no display.
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("%v", r)
			}
		}()
		return show()
	}
}

func load(path string) (configuration, error) {
	data, err := read(path)
	if err != nil {
		return configuration{}, err
	}
	if isNG(data) {
		file, err := pcf.Decode(data)
		if err != nil {
			return configuration{}, err
		}
		return configuration{ng: file, locked: file.ReadOnly(), path: path, diagnostics: file.Validate()}, nil
	}
	file, err := ccf.Decode(data)
	if err != nil {
		return configuration{}, err
	}
	found, err := survey(file)
	if err != nil {
		return configuration{}, err
	}
	return configuration{file: file, path: path, diagnostics: file.Validate(), uses: found}, nil
}

// isNG reports whether the data is a ZIP archive, as a Pronto NG file is.
func isNG(data []byte) bool { return bytes.HasPrefix(data, []byte("PK\x03\x04")) }

func read(path string) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // The person chose the path.
	if err != nil {
		return nil, reason(err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxNG+1))
	if err != nil {
		return nil, reason(err)
	}
	limit := maxFile
	if isNG(data) {
		limit = maxNG
	}
	if len(data) > limit {
		return nil, fmt.Errorf("it is larger than %d MiB", limit>>20)
	}
	return data, nil
}

// reason drops the path, which the message already names.
func reason(err error) error {
	var p *fs.PathError
	if errors.As(err, &p) {
		return p.Err
	}
	var l *os.LinkError
	if errors.As(err, &l) {
		return l.Err
	}
	return err
}
