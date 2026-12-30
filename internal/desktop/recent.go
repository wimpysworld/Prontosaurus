package desktop

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/wimpysworld/Prontosaurus/internal/document"
	"github.com/wimpysworld/Prontosaurus/internal/settings"
)

// keep changes the settings file. It reads the file again first, so that two
// open windows keep the changes of both. It reports whether the file has the
// change.
func (w *window) keep(change func(s *settings.Settings)) bool {
	err := w.noSettings
	if err == nil {
		s := settings.Load(w.settings)
		change(&s)
		w.showRecent(s.Recent)
		err = settings.Save(w.settings, s)
	}
	if err != nil {
		reason, _, _ := strings.Cut(document.Explain(err, true).Text, ". ")
		w.message = "Prontosaurus cannot keep the theme, the remote or the recent files. " + reason + "."
	}
	return err == nil
}

// remember puts the open file first in the recent files, and keeps its remote. A
// new file has no path.
func (w *window) remember() { w.rememberAs(w.doc.Path) }

// rememberAs is remember with the path of the file that the document comes from.
func (w *window) rememberAs(path string) {
	if path == "" {
		return
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return
	}
	file := settings.File{Path: path, Model: w.doc.Model(), Opened: time.Now()}
	w.keep(func(s *settings.Settings) {
		s.Remember(file)
		s.SetModel(path, w.doc.Remote())
	})
}

func (w *window) forget(path string) {
	w.keep(func(s *settings.Settings) {
		s.Forget(path)
		s.SetModel(path, "")
	})
}

// offerForget lets the person remove a file that is not there from the recent
// files.
func (w *window) offerForget(path string) {
	path, err := filepath.Abs(path)
	if err != nil || !slices.ContainsFunc(w.recent, func(f recentFile) bool { return f.Path == path }) {
		return
	}
	w.notice.button, w.notice.act = "Remove from the list", func() {
		w.notice = notice{}
		w.forget(path)
	}
	files := make([]settings.File, len(w.recent))
	for i, f := range w.recent {
		files[i] = f.File
	}
	w.showRecent(files)
}

// showRecent shows the recent files, and starts to look which ones are missing.
// A network disk can be slow, so that runs away from the goroutine of the window.
func (w *window) showRecent(files []settings.File) {
	shown := make([]recentFile, len(files))
	for i, f := range files {
		shown[i] = recentFile{File: f}
		for _, old := range w.recent {
			shown[i].missing = shown[i].missing || old.missing && old.Path == f.Path
		}
	}
	w.recent = shown
	done := make(chan []recentFile, 1)
	w.checked = done
	go func() {
		found := make([]recentFile, len(files))
		for i, f := range files {
			_, err := os.Stat(f.Path)
			found[i] = recentFile{f, errors.Is(err, fs.ErrNotExist)}
		}
		done <- found
	}()
}

// recentItems returns the lines of the File menu.
func (w *window) recentItems() []menuItem {
	items := make([]menuItem, len(w.recent))
	for i, f := range w.recent {
		items[i] = menuItem{text: filepath.Base(f.Path), act: func() { w.openPath(f.Path) }}
	}
	return items
}
