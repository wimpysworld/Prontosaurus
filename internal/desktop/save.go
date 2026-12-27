package desktop

import (
	"fmt"
	"image"
	"path/filepath"
	"strings"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

// saveFile saves the document, as another file when the person asks for one.
// A new file has no path, so its first save asks for one.
// It runs then only when the file is safe on the disk.
func (w *window) saveFile(another bool, then func()) {
	if w.doc.File().IsZero() || w.busy() {
		return
	}
	name := w.doc.FileName()
	if at, problem := w.commitEntries(); at != nil {
		w.failure = fmt.Sprintf("Cannot save %s. %s", name, problem)
		w.focus = at
		return
	}
	// The person can edit the document during the save, so the save gets a copy.
	data, err := w.doc.Encode()
	if err != nil {
		row, problem := w.doc.ShowFault(err)
		if row >= 0 {
			w.navigation.bringIntoView(row)
		}
		w.failure = fmt.Sprintf("Cannot save %s. %s", name, problem)
		return
	}
	edits, path := w.doc.Edits, w.doc.Path
	find := func() (string, error) { return path, nil }
	if path == "" {
		find = choose(configurations("Save the configuration").SetStartFile(name).Save)
	} else if another {
		chooser := configurations("Save a copy of the configuration").SetStartFile(name)
		if dir, err := filepath.Abs(filepath.Dir(path)); err == nil {
			chooser.SetStartDir(dir)
		}
		find = choose(chooser.Save)
	}
	w.load("save", find, func(path string) (func(), error) {
		if err := document.Save(data, path); err != nil {
			return nil, fmt.Errorf("%w. The changes are still open here, but they are not saved", err)
		}
		return func() {
			w.doc.Saved(path, edits)
			then()
		}, nil
	})
}

// leave runs discard when the document has nothing to lose. If not, it asks.
// After a save, it runs again, because the person can edit during the save.
func (w *window) leave(discard, again func()) {
	if w.question.remove != nil {
		w.answer() // A file came while the person chose what to delete.
	}
	if at, _ := w.commitEntries(); at == nil && !w.doc.Changed {
		discard()
		return
	}
	w.question.removing, w.question.name = false, w.doc.FileName()
	w.question.discarded, w.question.again = discard, again
}

func (w *window) close() { w.leave(func() { w.quit = true }, w.close) }

// answer closes the question and returns what can follow.
func (w *window) answer() (discard, again func()) {
	q := &w.question
	discard, again = q.discarded, q.again
	q.discarded, q.again, q.remove = nil, nil, nil
	w.focus = w.back
	return discard, again
}

func (w *window) answerSave() {
	_, again := w.answer()
	w.saveFile(false, again)
}

// question asks what to do with the changes before the document goes away, or
// whether to delete a part that actions use.
type question struct {
	guigui.DefaultWidget
	popup                 bw.Popup
	title, detail         bw.Text
	save, discard, cancel control
	name                  string
	discarded, again      func() // Nil when no such question waits for an answer.

	remove    func() // Deletes the part. Nil when no such question waits.
	removing  bool   // The last question was about a part. It stays while the question fades.
	effect    string // What goes with the part.
	uses      string // One line for each action.
	delete    control
	list      bw.Text
	usesPanel bw.Panel
}

// waits reports whether a question waits for an answer.
func (q *question) waits() bool { return q.again != nil || q.remove != nil }

// askRemove asks whether to delete a part. The uses name the actions that go
// with it.
func (q *question) askRemove(kind, name string, uses []string, remove func()) {
	q.removing, q.remove = true, remove
	q.name = "this " + kind
	if name != "" {
		q.name = fmt.Sprintf("the %s %q", kind, strings.ReplaceAll(name, "\n", " "))
	}
	q.effect = "1 action uses it. It is removed too. Undo brings everything back."
	if len(uses) > 1 {
		q.effect = fmt.Sprintf("%d actions use it. They are removed too. Undo brings everything back.", len(uses))
	}
	const shown = 100
	if more := len(uses) - shown; more > 0 {
		uses = append(uses[:shown:shown], fmt.Sprintf("And %d more.", more))
	}
	q.uses = strings.Join(uses, "\n")
	q.usesPanel.ForceSetScrollOffset(0, 0)
}

func (w *window) buildQuestion(a *guigui.ChildAdder) {
	q := &w.question
	if !q.popup.IsOpen() {
		return
	}
	a.AddWidget(&q.popup)
	q.popup.SetContent(q)
	q.popup.SetBackgroundDark(true)
	q.popup.SetTintColor(theme.chrome)
	// The question takes input until it fades away, so a second key can come
	// after the answer.
	once := func(act func()) func() {
		return func() {
			if q.waits() {
				act()
			}
		}
	}
	q.save.text, q.discard.text, q.cancel.text = "Save", "Discard", "Cancel"
	q.save.act = once(w.answerSave)
	q.discard.act = once(func() {
		discard, _ := w.answer()
		discard()
	})
	q.delete.text = "Delete"
	q.delete.act = once(func() {
		remove := q.remove
		w.answer()
		remove()
	})
	q.cancel.act = once(func() { w.answer() })
}

func (w *window) layoutQuestion(c *guigui.Context, l *guigui.ChildLayouter) {
	if q := &w.question; q.popup.IsOpen() {
		app := c.AppBounds()
		size := q.Measure(c, guigui.Constraints{})
		at := app.Min.Add(app.Size().Sub(size).Div(2))
		l.LayoutWidget(&q.popup, image.Rectangle{Min: at, Max: at.Add(size)})
	}
}

func (q *question) controls() []*control {
	if q.removing {
		return []*control{&q.delete, &q.cancel}
	}
	return []*control{&q.save, &q.discard, &q.cancel}
}

func (q *question) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	c.SetButtonInputReceptive(q, true)
	a.AddWidget(&q.title)
	a.AddWidget(&q.detail)
	if q.removing {
		setNote(&q.title, "Delete "+q.name+"?")
		setNote(&q.detail, q.effect)
		setNote(&q.list, q.uses)
		setText(&q.list, q.uses, theme.ink, 1, false)
		a.AddWidget(&q.usesPanel)
		q.usesPanel.SetContent(&q.list)
		q.usesPanel.SetContentConstraints(bw.PanelContentConstraintsFixedWidth)
	} else {
		setNote(&q.title, "Save the changes to "+q.name+"?")
		setNote(&q.detail, "If you discard the changes, they are lost.")
	}
	setText(&q.title, q.title.Value(), theme.ink, 1.25, true)
	setText(&q.detail, q.detail.Value(), theme.ink, 1, false)
	for _, v := range q.controls() {
		a.AddWidget(v)
		v.ring = true // Enter works at once, so show where.
	}
	return nil
}

// place gives put the bounds of each widget from the corner of the question,
// and returns the height.
func (q *question) place(c *guigui.Context, width int, put func(w guigui.Widget, r image.Rectangle)) int {
	u := bw.UnitSize(c)
	y := u
	for _, t := range []*bw.Text{&q.title, &q.detail} {
		height := t.Measure(c, guigui.FixedWidthConstraints(width-2*u)).Y
		put(t, image.Rect(u, y, width-u, y+height))
		y += height + u/2
	}
	if q.removing {
		const lines = 8
		height := min(q.list.Measure(c, guigui.FixedWidthConstraints(width-2*u)).Y, lines*bw.LineHeight(c))
		put(&q.usesPanel, image.Rect(u, y, width-u, y+height))
		y += height + u/2
	}
	x := u - ringRoom(c)
	size := q.save.Measure(c, guigui.Constraints{})
	for _, v := range q.controls() {
		put(v, image.Rect(x, y, x+size.X, y+size.Y))
		x += size.X
	}
	return y + size.Y + u - ringRoom(c)
}

func (q *question) Measure(c *guigui.Context, _ guigui.Constraints) image.Point {
	width := 16 * bw.UnitSize(c)
	return image.Pt(width, q.place(c, width, func(guigui.Widget, image.Rectangle) {}))
}

func (q *question) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	q.place(c, b.Bounds().Dx(), func(w guigui.Widget, r image.Rectangle) { l.LayoutWidget(w, r.Add(b.Bounds().Min)) })
}

// at returns the index of the control with the focus, or -1.
func (q *question) at(c *guigui.Context) int {
	for i, v := range q.controls() {
		if c.IsFocused(v) {
			return i
		}
	}
	return -1
}

// Tick takes the focus from the widgets behind the question.
func (q *question) Tick(c *guigui.Context, _ *guigui.WidgetBounds) error {
	if q.waits() && q.at(c) < 0 {
		first := &q.save
		if q.removing {
			first = &q.cancel // Enter must not delete at once.
		}
		c.SetFocused(first, true)
	}
	return nil
}

func (q *question) HandleButtonInput(c *guigui.Context, _ *guigui.WidgetBounds) guigui.HandleInputResult {
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape):
		q.cancel.act()
	case inpututil.IsKeyJustPressed(ebiten.KeyTab):
		n, step := len(q.controls()), 1
		if ebiten.IsKeyPressed(ebiten.KeyShift) {
			step = n - 1
		}
		c.SetFocused(q.controls()[(q.at(c)+step)%n], true)
	case q.removing:
		for key, lines := range map[ebiten.Key]int{ebiten.KeyUp: 1, ebiten.KeyDown: -1} {
			if d := inpututil.KeyPressDuration(key); d == 1 || d >= 24 && d%3 == 0 {
				q.usesPanel.ForceSetScrollOffsetByDelta(0, float64(lines*bw.LineHeight(c)))
			}
		}
	}
	// Nothing behind the question can have the other keys.
	return guigui.AbortHandlingInputByWidget(q)
}

// shortcut reports whether the person pressed a key with Ctrl, or with Command on
// macOS. The name is what the key types, and key is its place when no key has
// that name.
func shortcut(c *guigui.Context, name string, key ebiten.Key) bool {
	if !ebiten.IsKeyPressed(c.KeyBindingMode().ShortcutModifierKey()) {
		return false
	}
	// Ebitengine names a key by its position on a United States keyboard.
	for k := ebiten.Key(0); k <= ebiten.KeyMax; k++ {
		if ebiten.KeyName(k) == name {
			key = k
		}
	}
	return inpututil.IsKeyJustPressed(key)
}

// shortcutHistory reports whether the person pressed the keys for undo or redo.
func shortcutHistory(c *guigui.Context) (undo, redo bool) {
	if shortcut(c, "z", ebiten.KeyZ) {
		again := ebiten.IsKeyPressed(ebiten.KeyShift)
		return !again, again
	}
	// With an Emacs keymap, Ctrl+Y pastes in a text input.
	return false, !c.KeyBindingMode().UsesEmacsKeymap() && shortcut(c, "y", ebiten.KeyY)
}
