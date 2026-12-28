package desktop

import (
	"cmp"
	"fmt"
	"image"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/hajimehoshi/dialog"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

// libraries has the controls for the script libraries of an activity.
type libraries struct {
	list                         lines
	add, replace, export, remove control
}

// hasActivities is false for a file of version 4.1. It has scripts, but only the
// later versions have activities, which hold the libraries.
func hasActivities(d *document.Document) bool { return d.Traits().OwnerWord != "" }

// buildScript shows the facts of the script, and the libraries.
func (v *form) buildScript() {
	d := v.doc
	if s, ok := d.Script(); ok {
		v.group("Script", "", func() {
			v.fact("Runs", s.Runs, true)
			if s.LineEnds != "" {
				v.fact("Line ends", s.LineEnds, false)
				v.note("Prontosaurus keeps the line ends and the tabs of the file.", theme.subtle)
			}
			if s.Reason != "" {
				v.remark("lock", s.Reason, theme.subtle, theme.subtle)
				v.remark("info", "Prontosaurus does not run or check a script.", theme.subtle, theme.subtle)
				return
			}
			v.remark("info", "Prontosaurus saves the text exactly as you type it. It does not run or check a script.", theme.subtle, theme.subtle)
		})
	}
	switch {
	case !hasActivities(d):
		v.group("Libraries", "", func() {
			v.remark("info", "A file of version 4.1 holds no libraries.", theme.subtle, theme.subtle)
		})
	case d.DeviceWord() == "activity" && len(d.Others) == 0:
		all := d.Libraries()
		v.group("Libraries", strconv.Itoa(len(all)), func() { v.buildLibraries(all) })
	}
}

func (v *form) buildLibraries(all []document.Library) {
	d, w := v.doc, &v.libraries
	chosen, ok := v.script.chosen()
	w.list.rows, w.list.at, w.list.tall, w.list.ring = nil, -1, true, v.ring
	for i, l := range all {
		row := line{icon: "book", text: l.Title, note: l.NoText}
		if l.NoText != "" {
			row.icon = "lock"
		} else {
			var words []string
			if l.Author != "" {
				words = append(words, l.Author)
			}
			if l.Version != "" {
				words = append(words, "version "+l.Version)
			}
			row.note = cmp.Or(strings.Join(words, " · "), l.FileName)
		}
		w.list.rows = append(w.list.rows, row)
		if ok && l.ID == chosen.ID {
			w.list.at = i
		}
	}
	w.list.pick = func(i int) { v.script.choose(all[i].ID) }
	if len(all) > 0 {
		v.list(&w.list)
	}

	w.add.text, w.replace.text, w.export.text = "Add…", "Replace…", "Export…"
	w.remove.icon, w.remove.flat = "trash", true
	w.add.act = func() { v.importLibrary(document.ID{}) }
	w.replace.act = func() { v.importLibrary(chosen.ID) }
	w.export.act = func() { v.exportLibrary(chosen) }
	w.remove.act = func() {
		v.change(func() error { return d.RemoveLibrary(chosen.ID) })
		v.aim(v.stops[0]) // The row goes away.
	}
	none, locked := "", ""
	if !ok {
		none = "Select a library first."
	}
	if d.ReadOnly() != "" {
		locked = "This file is read-only."
	}
	w.add.hint = locked
	w.replace.hint = cmp.Or(locked, none, chosen.Reason)
	w.export.hint = cmp.Or(none, chosen.NoText)
	w.remove.hint = w.replace.hint
	controls := []*control{&w.add, &w.replace, &w.export, &w.remove}
	for _, b := range controls {
		v.a.AddWidget(b)
		v.stops = append(v.stops, b)
		b.ring, b.off = v.ring, b.hint != ""
	}
	if !w.remove.off {
		w.remove.hint = "Remove the library from this activity"
	}
	v.place(func(p *column) {
		room, u, x := ringRoom(p.c), p.px(27), p.left
		top := p.take(u)
		for _, b := range controls[:3] {
			_, _, _, width := b.place(p.c, image.Rectangle{})
			p.put(b, image.Rect(x, top, x+width, top+u).Inset(-room))
			x += width + p.px(6)
		}
		p.put(&w.remove, image.Rect(p.right-u, top, p.right, top+u).Inset(-room))
	})
	note := "Select a library to read its text in the editor."
	switch {
	case len(all) == 0:
		note = "This activity uses no libraries."
	case ok && chosen.Activities > 1 && !w.replace.off:
		note = fmt.Sprintf("%d activities use this library. Replace changes it for each of them.", chosen.Activities)
	}
	t := v.text(note, theme.subtle, smallText, true)
	v.place(func(p *column) {
		height := p.height(t, p.right-p.left)
		top := p.take(height)
		p.put(t, image.Rect(p.left, top, p.right, top+height))
	})
}

// inLibraries reports whether the list of libraries has the focus, also while a
// menu is open.
func (w *window) inLibraries() bool {
	return w.inScript && w.back == &w.properties.form.libraries.list && slices.Contains(w.stops(), w.back)
}

func libraryFiles(title string) *dialog.FileBuilder {
	return dialog.File().Title(title).Filter("Script libraries (*.js)", "js", "JS").Filter("All files", "*")
}

// importLibrary adds a library to the activity of the selection, or replaces the
// one with the ID.
func (w *window) importLibrary(library document.ID) {
	if !w.settle() {
		return
	}
	title := "Add a library"
	if !library.IsZero() {
		title = "Replace the library"
	}
	read := w.doc.ImportLibrary(library)
	w.load("import", choose(libraryFiles(title).Load), func(path string) (func(), error) {
		put, err := read(path)
		return func() {
			w.edit(func() {
				w.notice = notice{}
				if err := put(); err != nil {
					w.notice = failure("import", filepath.Base(path), document.Explain(err, false))
				}
			})
		}, err
	})
}

// exportLibrary writes a library to a file that the person chooses.
func (w *window) exportLibrary(l document.Library) {
	write, err := w.doc.ExportLibrary(l.ID)
	if err != nil {
		w.notice = failure("export", "the library", document.Explain(err, false))
		return
	}
	chooser := libraryFiles("Export the library").SetStartFile(fileName(l.FileName, "library.js"))
	w.exportFile(chooser, write, func(file string) string { return "Exported " + file })
}
