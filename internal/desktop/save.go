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
		w.refuse(at, fmt.Sprintf("Cannot save %s. %s", name, problem))
		return
	}
	// The person can edit the document during the save, so the save gets a copy.
	data, err := w.doc.Encode()
	if err != nil {
		w.failure = fmt.Sprintf("Cannot save %s. %s", name, w.doc.ShowFault(err))
		w.structure.tree.reveal()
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
	if w.question.waits() {
		w.answer() // A file came while another question was open.
	}
	if at, _ := w.commitEntries(); at == nil && !w.doc.Changed {
		discard()
		return
	}
	w.question.mode, w.question.name = asksSave, w.doc.FileName()
	w.question.discarded, w.question.again = discard, again
}

func (w *window) close() { w.leave(func() { w.quit = true }, w.close) }

// answer closes the question and returns what can follow.
func (w *window) answer() (discard, again func()) {
	q := &w.question
	discard, again = q.discarded, q.again
	q.discarded, q.again, q.remove, q.tells = nil, nil, nil, false
	w.focus = w.back
	return discard, again
}

func (w *window) answerSave() {
	_, again := w.answer()
	w.saveFile(false, again)
}

// questionMode is what the last question is about. It stays while the question
// fades.
type questionMode int

const (
	asksSave questionMode = iota
	asksDelete
	tellsKeys
	tellsAbout
)

// question asks what to do with the changes before the document goes away, or
// whether to delete a part that actions use. It also shows the texts of the
// Help menu.
type question struct {
	guigui.DefaultWidget
	popup                 bw.Popup
	title, detail         bw.Text
	save, discard, cancel control
	mode                  questionMode
	name                  string
	version               string // Of the application.
	discarded, again      func() // Nil when no such question waits for an answer.

	remove    func() // Deletes the part. Nil when no such question waits.
	effect    string // What goes with the part.
	uses      string // One line for each action.
	delete    control
	list      bw.Text
	usesPanel bw.Panel

	tells bool // A text of the Help menu waits until the person closes it.
	keys  keyTable
}

// waits reports whether a question waits for an answer.
func (q *question) waits() bool { return q.again != nil || q.remove != nil || q.tells }

func (q *question) tell(mode questionMode) {
	q.mode, q.tells = mode, true
	q.usesPanel.ForceSetScrollOffset(0, 0)
}

// askRemove asks whether to delete a part, or a number of controls when that is
// more than 1. The uses name the actions that go with it.
func (q *question) askRemove(number int, kind, name string, uses []string, remove func()) {
	q.mode, q.remove = asksDelete, remove
	q.name = "this " + kind
	if name != "" {
		q.name = fmt.Sprintf("the %s %q", kind, strings.ReplaceAll(name, "\n", " "))
	}
	them := "it"
	if number > 1 {
		q.name, them = fmt.Sprintf("these %d controls", number), "them"
	}
	q.effect = "1 action uses " + them + ". That action is removed too. Undo brings everything back."
	if len(uses) > 1 {
		q.effect = fmt.Sprintf("%d actions use %s. Those actions are removed too. Undo brings everything back.", len(uses), them)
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
	if q.mode >= tellsKeys {
		q.cancel.text = "Close"
	}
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
	switch q.mode {
	case asksDelete:
		return []*control{&q.delete, &q.cancel}
	case tellsKeys, tellsAbout:
		return []*control{&q.cancel}
	}
	return []*control{&q.save, &q.discard, &q.cancel}
}

func (q *question) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	c.SetButtonInputReceptive(q, true)
	a.AddWidget(&q.title)
	a.AddWidget(&q.detail)
	switch q.mode {
	case asksDelete:
		setNote(&q.title, "Delete "+q.name+"?")
		setNote(&q.detail, q.effect)
		setNote(&q.list, q.uses)
		setText(&q.list, q.uses, theme.ink, 1, false)
		a.AddWidget(&q.usesPanel)
		q.usesPanel.SetContent(&q.list)
		q.usesPanel.SetContentConstraints(bw.PanelContentConstraintsFixedWidth)
	case tellsKeys:
		setNote(&q.title, "Keyboard shortcuts")
		setNote(&q.detail, "Most of these commands are in the menus too.")
		a.AddWidget(&q.usesPanel)
		q.usesPanel.SetContent(&q.keys)
		q.usesPanel.SetContentConstraints(bw.PanelContentConstraintsFixedWidth)
	case tellsAbout:
		setNote(&q.title, appName+" "+q.version)
		setNote(&q.detail, "Edit Philips Pronto remote control configurations. "+appName+" sends no infrared or radio signals.")
	default:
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
	if q.mode == asksDelete || q.mode == tellsKeys {
		lines, list := 8, guigui.Widget(&q.list)
		if q.mode == tellsKeys {
			lines, list = 14, &q.keys
		}
		height := min(list.Measure(c, guigui.FixedWidthConstraints(width-2*u)).Y, lines*bw.LineHeight(c))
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
		if q.mode != asksSave {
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
	case q.mode != asksSave:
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

// keyTable shows each command beside its keys.
type keyTable struct {
	guigui.DefaultWidget
	names, keys bw.Text
}

func (v *keyTable) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.names)
	a.AddWidget(&v.keys)
	var names, keys []string
	add := func(name string, texts ...string) {
		names, keys = append(names, name), append(keys, strings.Join(texts, ", "))
	}
	for i, entries := range barMenus {
		for _, e := range entries {
			var texts []string
			for _, k := range commands[e.id].chords(c) {
				texts = append(texts, k.text(c))
			}
			if e.heading == "" && len(texts) > 0 {
				add(menuTitles[i]+" › "+strings.TrimSuffix(commands[e.id].text, "…"), texts...)
			}
		}
	}
	bar, wheel, copies, free, resize := "F10", "Ctrl+wheel", "Ctrl+drag", "Alt+drag", "Shift+Alt+arrow keys"
	if c.KeyBindingMode() == guigui.KeyBindingModeCommand {
		bar, wheel, copies, free, resize = "⌃F2", "⌘wheel", "⌥drag", "⌘drag", "⌥⇧arrow keys"
	}
	for _, k := range [][2]string{
		{"Next control", "Tab"},
		{"Previous control", "Shift+Tab"},
		{"Next pane", "F6"},
		{"Previous pane", "Shift+F6"},
		{"Open the menu bar", bar},
		{"Open the menu of the tree or the canvas", "Shift+F10"},
		{"Open, close a branch", "Right, Left"},
		{"Next control or hard key on the canvas", "Page Down"},
		{"Previous control or hard key on the canvas", "Page Up"},
		{"Add the next control to the selection", "Shift+Page Down"},
		{"Add the previous control to the selection", "Shift+Page Up"},
		{"Add or remove a control", "Shift+click"},
		{"Select the controls in a rectangle", "Drag from an empty place"},
		{"Move the selection by 1 pixel", "Arrow keys"},
		{"Move the selection by a step of the grid", "Shift+arrow keys"},
		{"Resize a control by 1 pixel", resize},
		{"Copy the selection", copies},
		{"Move or resize without snapping", free},
		{"Undo a drag before its end", "Esc"},
		{"Zoom", wheel},
		{"Keep an entry", "Enter"},
		{"Put back the old entry", "Esc"},
		{"New line in a label", "Shift+Enter"},
	} {
		add(k[0], k[1])
	}
	for t, lines := range map[*bw.Text][]string{&v.names: names, &v.keys: keys} {
		setNote(t, strings.Join(lines, "\n"))
		setText(t, t.Value(), theme.ink, 1, false)
	}
	return nil
}

func (v *keyTable) Measure(c *guigui.Context, constraints guigui.Constraints) image.Point {
	width, _ := constraints.FixedWidth()
	return image.Pt(width, v.names.Measure(c, guigui.Constraints{}).Y)
}

func (v *keyTable) Layout(_ *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	names, keys := b.Bounds(), b.Bounds()
	names.Max.X -= 2 * names.Dx() / 5
	keys.Min.X = names.Max.X
	l.LayoutWidget(&v.names, names)
	l.LayoutWidget(&v.keys, keys)
}
