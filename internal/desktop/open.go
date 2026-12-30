package desktop

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/hajimehoshi/dialog"
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/wimpysworld/Prontosaurus/internal/document"
	"github.com/wimpysworld/Prontosaurus/internal/settings"
)

// loaded is the result of an attempt to load or save a file. It is empty when
// the person cancels the file chooser.
type loaded struct {
	use     func() // Brings the document up to date. Nil after a failure.
	failed  notice
	unsaved bool   // The disk did not take the file.
	missing string // The path of a file to open that is not there, or empty.
}

// noticeError is an error of find that has its own message.
type noticeError struct{ notice }

func (e noticeError) Error() string { return e.title }

// failure makes the message about a file that Prontosaurus cannot use.
func failure(verb, name string, m document.Message) notice {
	return notice{level: 2, title: fmt.Sprintf("Prontosaurus cannot %s %s.", verb, name), text: m.Text, detail: m.Detail}
}

func (w *window) openFile(find func() (string, error)) {
	w.load("open", find, func(path string) (func(), error) {
		c, err := document.Load(path)
		var backup *document.Backup
		if errors.As(err, &backup) {
			return func() { w.askBackup(backup) }, nil
		}
		return func() {
			// After a save, read the file again, because it can be the same one.
			w.leave(func() { w.use(c) }, func() { w.openPath(path) })
		}, err
	})
}

func (w *window) openPath(path string) {
	w.openFile(func() (string, error) { return path, nil })
}

// askBackup shows the models that a raw backup can come from.
func (w *window) askBackup(b *document.Backup) {
	w.canvas.screen.end() // The pointer cannot go on behind a menu.
	if w.question.waits() {
		w.answer() // The file came while a question was open, and that would hide the menu.
	}
	items := []menuItem{{text: "Which remote does this backup come from?", heading: true}}
	for _, name := range b.Models() {
		items = append(items, menuItem{text: name, act: func() { w.openBackup(b, name) }})
	}
	w.menu.show(items, w.tools.boxes[toolOpen])
}

// openBackup opens a converted copy of a raw backup.
func (w *window) openBackup(b *document.Backup, model string) {
	w.load("open", func() (string, error) { return b.Path, nil }, func(path string) (func(), error) {
		c, notes, err := b.Open(model)
		return func() {
			w.leave(func() {
				w.use(c)
				w.notice = notice{
					level: 1, title: "This is a converted copy of " + filepath.Base(path) + ".",
					text: strings.Join(append([]string{"The backup file stays unchanged. Save the copy as a .pcf file."}, notes...), " "),
				}
				w.rememberAs(path)
			}, func() { w.openBackup(b, model) })
		}, err
	})
}

// use replaces the open document.
func (w *window) use(c document.Configuration) {
	w.doc.Open(c)
	if path, err := filepath.Abs(w.doc.Path); err == nil && w.doc.Path != "" {
		w.doc.SetRemote(settings.Load(w.settings).Models[path])
	}
	w.notice, w.refused = notice{}, nil
	if w.doc.HasPassword() {
		w.notice = notice{
			level: 1, title: "This file holds a Wi-Fi password.",
			text: "Anyone who has the file can read the password. Share the file only with people who can know it.",
		}
	}
	w.inScript = w.inScript && w.doc.Traits().Scripts
	w.message, w.heard = "", w.doc.Edits
	w.remember()
}

// closeFile goes back to the start screen.
func (w *window) closeFile() {
	w.leave(func() {
		w.doc.Close()
		w.notice, w.refused = notice{}, nil
		w.inScript, w.inCodes = false, false
		w.message, w.heard = "", w.doc.Edits
		// After a save, the start screen is not there yet. Tick then moves the focus
		// away from the canvas, which is gone.
		w.focus, w.back = w.start.stops()[0], &w.canvas.screen
	}, w.closeFile)
}

// newFile opens a starting configuration for a model.
func (w *window) newFile(model int) {
	w.begin(func() (document.Configuration, error) { return document.New(model) })
}

func (w *window) openExample() { w.begin(document.Example) }

// begin opens a configuration that is not on the disk.
func (w *window) begin(get func() (document.Configuration, error)) {
	if w.busy() {
		return
	}
	c, err := get()
	if err != nil {
		w.notice = failure("make", "a new configuration", document.Explain(err, false))
		return
	}
	w.leave(func() { w.use(c) }, func() { w.begin(get) })
}

// dropped returns the path of the file that a person dropped on the window. A
// disk can be slow, so it runs away from the goroutine of the window.
func dropped(files fs.FS) (string, error) {
	entries, err := fs.ReadDir(files, ".")
	if err != nil { // Ebitengine looks at each path.
		return "", noticeError{failure("open", "the file", document.Explain(err, false))}
	}
	if len(entries) == 1 {
		if entry, ok := entries[0].(ebiten.AbsPather); ok {
			return entry.AbsPath(), nil
		}
	}
	return "", noticeError{notice{level: 2, title: "Prontosaurus opens one file at a time.", text: "Drop one .ccf, .pcf, .ncf, .icf, .xcf, .mcf or .bin file."}}
}

// importImage replaces one image of a control with a file that the person
// chooses.
func (w *window) importImage(control document.ID, pressed bool) {
	if !w.settle() {
		return
	}
	images := dialog.File().Title("Import an image").Filter("PNG and BMP images (*.png, *.bmp)", "png", "PNG", "bmp", "BMP")
	read := w.doc.ImportImage(control, pressed)
	w.load("import", choose(images.Load), func(path string) (func(), error) {
		put, err := read(path)
		return func() {
			w.notice = notice{}
			before := w.doc.Edits
			w.doc.Message = ""
			put()
			if w.doc.Edits == before { // The file refused the image, or has it.
				w.message = w.doc.Message
			}
			if pressed && w.doc.Edits != before {
				w.doc.SetPressed(true) // The canvas shows the result.
			}
		}, err
	})
}

// exportImage writes one image of a control to a file that the person chooses.
func (w *window) exportImage(control document.ID, pressed bool) {
	write, err := w.doc.ExportImage(control, pressed)
	if err != nil {
		w.notice = failure("export", "the image", document.Explain(err, false))
		return
	}
	images := dialog.File().Title("Export the image").Filter("PNG images (*.png)", "png", "PNG").SetStartFile(fileName(w.doc.Name(control), "image") + ".png")
	w.exportFile(images, write, func(file string) string { return "Exported " + file })
}

// fileName returns the name of a control or a device for a file, or other when
// nothing is left of it.
func fileName(name, other string) string {
	// A label can have a character that a file name cannot have.
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`/\:*?"<>|`, r) {
			return ' '
		}
		return r
	}, name)
	return cmp.Or(strings.Join(strings.Fields(name), " "), other)
}

// exportFile runs write with the path that the person chooses. done returns the
// message for the name of the file.
func (w *window) exportFile(chooser *dialog.FileBuilder, write func(path string) error, done func(file string) string) {
	w.load("export", choose(chooser.Save), func(path string) (func(), error) {
		err := write(path)
		return func() {
			file := filepath.Base(path)
			w.message = ""
			if err != nil {
				w.notice = failure("export", file, document.Message{Text: "The disk did not take the file. Choose another folder or another name.", Detail: err.Error()})
				return
			}
			w.notice, w.message = notice{}, done(file)
		}, nil
	})
}

// busy reports whether a file is on its way or a dialog waits for an answer.
// No other request can start until then.
func (w *window) busy() bool { return w.loading != nil || w.waits() }

// waits reports whether a dialog is open.
func (w *window) waits() bool { return w.question.waits() || w.merge.waits() || w.link.waits() }

// load runs find and then use with the path that it returns, away from the
// goroutine of the window. Tick collects the result. The verb is "open",
// "import", "merge", "export", "read", "write" or "save", for messages.
func (w *window) load(verb string, find func() (string, error), use func(path string) (func(), error)) {
	if w.busy() {
		return
	}
	done := make(chan loaded, 1)
	w.loading = done
	go func() {
		path, err := find()
		if err != nil {
			done <- loaded{failed: notFound(verb, err)}
			return
		}
		then, err := use(path)
		if err == nil {
			done <- loaded{use: then}
			return
		}
		o := loaded{unsaved: verb == "save"}
		o.failed = failure(verb, filepath.Base(path), document.Explain(err, o.unsaved))
		if verb == "open" && errors.Is(err, fs.ErrNotExist) {
			o.missing = path
		}
		done <- o
	}()
}

// notFound returns the message about an error of find.
func notFound(verb string, err error) notice {
	var own noticeError
	switch {
	case errors.Is(err, dialog.ErrCancelled):
		return notice{}
	case errors.As(err, &own):
		return own.notice
	}
	n := notice{level: 2, title: "Prontosaurus cannot open the file chooser.", detail: err.Error()}
	switch verb {
	case "open":
		n.text = "Drop a configuration file on this window instead."
	case "import", "merge":
		n.text = "The configuration does not change."
	case "export":
		n.text = "Nothing is exported."
	case "read", "write":
		n.text = "The gallery did not change."
	default:
		n.text = "Your changes are still open here, but they are not saved."
	}
	return n
}

// finish takes the result of load.
func (w *window) finish(o loaded) {
	w.loading = nil
	switch {
	case o.use != nil:
		o.use()
	case o.failed.title != "":
		w.notice = o.failed
		if o.unsaved {
			if w.doc.Changed {
				w.notice.text += " Your changes are still open here."
			}
			w.notice.button, w.notice.act = "Save As…", func() { w.saveFile(true, func() {}) }
		}
		if o.missing != "" {
			w.offerForget(o.missing)
		}
	}
}

// configurations makes a file chooser. Only Open gives the extension of a backup.
func configurations(title string, more ...string) *dialog.FileBuilder {
	kinds := append([]string{"ccf", "pcf", "ncf", "icf", "xcf", "mcf"}, more...)
	label := "Pronto configurations (*." + strings.Join(kinds, ", *.") + ")"
	for _, kind := range kinds {
		kinds = append(kinds, strings.ToUpper(kind))
	}
	return dialog.File().Title(title).Filter(label, kinds...).Filter("All files", "*")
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
