package desktop

import (
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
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
func (w *window) saveFile(another bool, then func()) { w.save(another, w.doc.Disk(), then) }

// save asks first when the file no longer has the known content. With nil, it
// replaces any content.
func (w *window) save(another bool, known []byte, then func()) {
	if w.doc.File().IsZero() || w.busy() {
		return
	}
	name := w.doc.FileName()
	if at, problem := w.commitEntries(); at != nil {
		w.refuse(at, fmt.Sprintf("Prontosaurus cannot save %s.", name), problem)
		return
	}
	// The person can edit the document during the save, so the save gets a copy.
	data, err := w.doc.Encode()
	if err != nil {
		w.notice = failure("save", name, w.doc.ShowFault(err))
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
	w.load("save", find, func(to string) (func(), error) {
		if to != path && !sameFile(to, path) {
			known = nil // The file chooser asked before it returned the name of another file.
		}
		if isXCF(name) && !isXCF(to) {
			return nil, document.ErrName
		}
		err := document.Save(data, to, known)
		if errors.Is(err, document.ErrChanged) {
			return func() { w.askReplace(then) }, nil
		}
		return func() {
			w.notice = notice{}
			w.doc.Saved(to, edits, data)
			if to != path {
				w.remember()
			}
			then()
		}, err
	})
}

func isXCF(path string) bool { return strings.EqualFold(filepath.Ext(path), ".xcf") }

func sameFile(a, b string) bool {
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	y, err := os.Stat(b)
	return err == nil && os.SameFile(x, y)
}

// askReplace asks what to do when another program changed the file. Then runs
// after the save that the person chooses.
func (w *window) askReplace(then func()) {
	w.canvas.screen.end()
	if w.question.waits() {
		w.answer() // The save ended while another question was open.
	}
	w.question.mode, w.question.name = asksReplace, w.doc.FileName()
	w.question.discarded = func() { w.save(false, nil, then) }
	w.question.again = func() { w.saveFile(true, then) }
}

// leave runs discard when the document has nothing to lose. If not, it asks.
// After a save, it runs again, because the person can edit during the save.
func (w *window) leave(discard, again func()) {
	w.canvas.screen.end() // The pointer cannot go on behind a question.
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
	replaces := w.question.mode == asksReplace
	_, again := w.answer()
	if replaces {
		again()
		return
	}
	w.saveFile(false, again)
}

// questionMode is what the last question is about.
type questionMode int

const (
	asksSave questionMode = iota
	asksDelete
	asksReplace
	tellsKeys
	tellsAbout
)

// question asks what to do with the changes before the document goes away, or
// whether to delete a part that actions use. It also shows the texts of the
// Help menu.
type question struct {
	guigui.DefaultWidget
	title                 bw.Text
	body                  questionBody
	save, discard, cancel control
	mode                  questionMode
	name                  string
	version               string // Of the application.
	discarded, again      func() // Nil when no such question waits for an answer.

	remove    func() // Deletes the part. Nil when no such question waits.
	effect    string // What goes with the part.
	uses      string // One line for each action.
	delete    control
	usesPanel scroller // It holds body.

	tells bool // A text of the Help menu waits until the person closes it.
}

// waits reports whether a question waits for an answer.
func (q *question) waits() bool { return q.again != nil || q.remove != nil || q.tells }

func (q *question) tell(mode questionMode) {
	q.mode, q.tells = mode, true
	q.usesPanel.reset()
}

// askRemove asks whether to delete a part, or a number of controls when that is
// more than 1. The uses name the actions and the timers that go with it.
func (q *question) askRemove(number int, kind, name string, uses []string, remove func()) {
	q.mode, q.remove = asksDelete, remove
	q.name = "this " + kind
	if name != "" {
		q.name = fmt.Sprintf("the %s “%s”", kind, strings.ReplaceAll(name, "\n", " "))
	}
	them := "it"
	if number > 1 {
		q.name, them = fmt.Sprintf("these %d controls", number), "them"
	}
	timers := 0
	for _, use := range uses {
		if strings.HasSuffix(use, document.TimerGoes) {
			timers++
		}
	}
	q.effect = ""
	switch actions := len(uses) - timers; {
	case actions == 1:
		q.effect = "1 action needs " + them + ", so that action is removed too. "
	case actions > 1:
		q.effect = fmt.Sprintf("%d actions need %s, so those actions are removed too. ", actions, them)
	}
	switch {
	case timers == 1:
		q.effect += "1 timer is removed too, because nothing else uses it. "
	case timers > 1:
		q.effect += fmt.Sprintf("%d timers are removed too, because nothing else uses them. ", timers)
	}
	q.effect += "Undo brings everything back."
	const shown = 100
	if more := len(uses) - shown; more > 0 {
		uses = append(uses[:shown:shown], fmt.Sprintf("And %d more.", more))
	}
	q.uses = strings.Join(uses, "\n")
	q.usesPanel.reset()
}

func (w *window) buildQuestion() {
	q := &w.question
	q.body.table.traits = w.doc.Traits()
	// A press and a key can come in the same tick, so an answer can come twice.
	once := func(act func()) func() {
		return func() {
			if q.waits() {
				act()
			}
		}
	}
	q.save.text, q.discard.text, q.cancel.text = "Save", "Do not save", "Cancel"
	if q.mode >= tellsKeys {
		q.cancel.text = "Close"
	}
	if q.mode == asksReplace {
		q.save.text, q.discard.text = "Save As…", "Replace"
	}
	q.save.primary = true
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

// controls returns the buttons from the left.
func (q *question) controls() []*control {
	switch q.mode {
	case asksDelete:
		return []*control{&q.cancel, &q.delete}
	case tellsKeys, tellsAbout:
		return []*control{&q.cancel}
	}
	return []*control{&q.discard, &q.cancel, &q.save}
}

func (q *question) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	c.SetButtonInputReceptive(q, true)
	a.AddWidget(&q.title)
	q.usesPanel.content = &q.body
	a.AddWidget(&q.usesPanel)
	title, body := "Save the changes to "+q.name+"?", &q.body
	body.detail, body.list, body.keys = "If you do not save, your changes are lost.", "", q.mode == tellsKeys
	switch q.mode {
	case asksDelete:
		title, body.detail, body.list = "Delete "+q.name+"?", q.effect, q.uses
	case asksReplace:
		title, body.detail = "Replace "+q.name+"?", "Another program changed this file after you opened or saved it. Replace loses that change. Save As keeps both files."
	case tellsKeys:
		title, body.detail = "Keyboard shortcuts", "Most of these commands are in the menus too."
	case tellsAbout:
		title, body.detail = appName+" "+q.version, "Edit Philips Pronto remote control configurations. "+appName+" sends no infrared or radio signals."
	}
	title = breakable(title)
	setNote(&q.title, title)
	setText(&q.title, title, theme.ink, 1.25, true)
	for _, v := range q.controls() {
		a.AddWidget(v)
		v.ring = true // Enter works at once, so show where.
	}
	return nil
}

// split returns the places of the title, the body and the row of buttons. The
// body scrolls when the question does not get its height.
func (q *question) split(c *guigui.Context, r image.Rectangle) (title, body, foot image.Rectangle) {
	u := bw.UnitSize(c)
	side := 20 * u / 27
	title, body, foot = r, r, r
	title.Min = title.Min.Add(image.Pt(side, u/2))
	title.Max.X -= side
	title.Max.Y = title.Min.Y + q.title.Measure(c, guigui.FixedWidthConstraints(title.Dx())).Y
	foot.Min.Y = r.Max.Y - 2*(u/2) - u - lineWidth(c)
	body.Min.Y = title.Max.Y + u/3
	body.Max.Y = max(body.Min.Y, foot.Min.Y)
	return title, body, foot
}

func (q *question) Measure(c *guigui.Context, _ guigui.Constraints) image.Point {
	u := bw.UnitSize(c)
	width := 15 * u
	if q.mode == tellsKeys {
		width = 18 * u
	}
	_, body, foot := q.split(c, image.Rect(0, 0, width, 0))
	return image.Pt(width, body.Min.Y+q.body.Measure(c, guigui.FixedWidthConstraints(width)).Y-foot.Min.Y)
}

func (q *question) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	title, body, foot := q.split(c, b.Bounds())
	l.LayoutWidget(&q.title, title)
	l.LayoutWidget(&q.usesPanel, body)

	u, room := bw.UnitSize(c), ringRoom(c)
	y := foot.Min.Y + lineWidth(c) + u/2 - room
	put := func(v *control, x int) int { // The x of its right edge. It returns that of the left one.
		_, _, _, width := v.place(c, image.Rectangle{})
		l.LayoutWidget(v, image.Rect(x-width-room, y, x+room, y+u+2*room))
		return x - width
	}
	x := foot.Max.X - 20*u/27
	for _, v := range slices.Backward(q.controls()) {
		if v == &q.discard { // Away from the others, because it loses work.
			_, _, _, width := v.place(c, image.Rectangle{})
			x = foot.Min.X + 20*u/27 + width
		}
		x = put(v, x) - u/3
	}
}

func (q *question) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	_, _, line := q.split(c, b.Bounds())
	line.Max.Y = line.Min.Y + lineWidth(c)
	fillRect(dst, line, theme.line)
}

// questionBody is the text between the title and the buttons of a question.
type questionBody struct {
	guigui.DefaultWidget
	detail, list string
	keys         bool // Show the table of keys.

	texts [2]bw.Text
	table keyTable
}

func (v *questionBody) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	for i, text := range []string{v.detail, v.list} {
		t := &v.texts[i]
		text = breakable(text)
		setNote(t, text)
		setText(t, text, theme.ink, 1, false)
	}
	for _, w := range v.parts() {
		a.AddWidget(w)
	}
	return nil
}

func (v *questionBody) parts() []guigui.Widget {
	parts := []guigui.Widget{&v.texts[0]}
	if v.list != "" {
		parts = append(parts, &v.texts[1])
	}
	if v.keys {
		parts = append(parts, &v.table)
	}
	return parts
}

// place gives put the bounds of each part from the corner, and returns the
// height.
func (v *questionBody) place(c *guigui.Context, width int, put func(w guigui.Widget, r image.Rectangle)) int {
	u := bw.UnitSize(c)
	side, y := 20*u/27, 4*u/27
	for i, w := range v.parts() {
		if i > 0 {
			y += u / 3
		}
		height := w.Measure(c, guigui.FixedWidthConstraints(width-2*side)).Y
		put(w, image.Rect(side, y, width-side, y+height))
		y += height
	}
	return y + u/2
}

func (v *questionBody) Measure(c *guigui.Context, constraints guigui.Constraints) image.Point {
	width, _ := constraints.FixedWidth()
	return image.Pt(width, v.place(c, width, func(guigui.Widget, image.Rectangle) {}))
}

func (v *questionBody) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	v.place(c, b.Bounds().Dx(), func(w guigui.Widget, r image.Rectangle) { l.LayoutWidget(w, r.Add(b.Bounds().Min)) })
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
		if q.mode != asksSave && q.mode != asksReplace {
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
		for key, lines := range map[ebiten.Key]int{ebiten.KeyUp: -1, ebiten.KeyDown: 1} {
			if repeats(key) {
				q.usesPanel.y += float64(lines * bw.LineHeight(c))
				q.usesPanel.limit()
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
	names, keys guigui.WidgetSlice[*bw.Text] // One of each for a row.
	traits      document.Traits              // They hold the words of the open file.
}

func (v *keyTable) Build(c *guigui.Context, a *guigui.ChildAdder) error {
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
				add(menuTitles[i]+" › "+strings.TrimSuffix(e.id.textFor(v.traits), "…"), texts...)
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
		{"Leave the text of a script", "F6 or Shift+Tab"},
		{"Next, previous page of a script", "Page Down, Page Up"},
		{"One more, one less in a number field", "Up, Down"},
		{"Move an action", "Drag its row"},
		{"Insert the selected gallery item", "Enter"},
	} {
		add(k[0], keySigns(c, k[1]))
	}
	v.names.SetLen(len(names))
	v.keys.SetLen(len(keys))
	for i := range names {
		for t, text := range map[*bw.Text]string{v.names.At(i): names[i], v.keys.At(i): keys[i]} {
			a.AddWidget(t)
			setNote(t, text)
			setText(t, text, theme.ink, 1, false)
		}
	}
	return nil
}

// place gives put the bounds of each text from the corner, and returns the
// height. Each text can have more than one line.
func (v *keyTable) place(c *guigui.Context, width int, put func(t *bw.Text, r image.Rectangle)) int {
	middle, gap, y := width-2*width/5, bw.UnitSize(c)/3, 0
	for i, name := range v.names.All() {
		keys := v.keys.At(i)
		high := max(name.Measure(c, guigui.FixedWidthConstraints(middle-gap)).Y, keys.Measure(c, guigui.FixedWidthConstraints(width-middle)).Y)
		put(name, image.Rect(0, y, middle-gap, y+high))
		put(keys, image.Rect(middle, y, width, y+high))
		y += high
	}
	return y
}

func (v *keyTable) Measure(c *guigui.Context, constraints guigui.Constraints) image.Point {
	width, _ := constraints.FixedWidth()
	return image.Pt(width, v.place(c, width, func(*bw.Text, image.Rectangle) {}))
}

func (v *keyTable) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	v.place(c, b.Bounds().Dx(), func(t *bw.Text, r image.Rectangle) { l.LayoutWidget(t, r.Add(b.Bounds().Min)) })
}
