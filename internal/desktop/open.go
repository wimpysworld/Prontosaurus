package desktop

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/hajimehoshi/dialog"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

// loaded is the result of an attempt to load or save a file. Both fields are empty
// when the person cancels the file chooser.
type loaded struct {
	use func() // Brings the document up to date.
	err error
}

func (w *window) openFile(find func() (string, error)) {
	w.load("open", find, func(path string) (func(), error) {
		c, err := document.Load(path)
		return func() {
			// After a save, read the file again, because it can be the same one.
			w.leave(func() { w.doc.Open(c) }, func() { w.openFile(func() (string, error) { return path, nil }) })
		}, err
	})
}

// newFile opens a starting configuration for a model.
func (w *window) newFile(model int) {
	if w.busy() {
		return
	}
	c, err := document.New(model)
	if err != nil {
		w.failure = "Cannot make a new configuration. " + document.Capital(err.Error()) + "."
		return
	}
	w.failure = ""
	w.leave(func() { w.doc.Open(c) }, func() { w.newFile(model) })
}

// importImage replaces one image of a button with a file that the person
// chooses.
func (w *window) importImage(button document.ID, pressed bool) {
	if !w.settle() {
		return
	}
	images := dialog.File().Title("Import an image").Filter("PNG images (*.png)", "png", "PNG").Filter("All files", "*")
	w.load("open", choose(images.Load), w.doc.ImportImage(button, pressed))
}

// busy reports whether a file is on its way or a question waits for an answer.
// No other request can start until then.
func (w *window) busy() bool { return w.loading != nil || w.question.waits() }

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
