package desktop

import (
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"runtime"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// saveFile saves the document, as another file when the person asks for one.
// It runs then only when the file is safe on the disk.
func (w *window) saveFile(another bool, then func()) {
	if w.doc.source() == nil || w.busy() {
		return
	}
	name := filepath.Base(w.doc.path)
	if at, problem := w.commitEntries(); at != nil {
		w.failure = fmt.Sprintf("Cannot save %s. %s", name, problem)
		w.focus = at
		return
	}
	// The person can edit the document during the save, so the save gets a copy.
	data, err := w.doc.encode()
	if err != nil {
		w.failure = fmt.Sprintf("Cannot save %s. %s", name, w.showFault(err))
		return
	}
	edits, path := w.doc.edits, w.doc.path
	find := func() (string, error) { return path, nil }
	if another {
		chooser := configurations("Save a copy of the configuration").SetStartFile(name)
		if dir, err := filepath.Abs(filepath.Dir(path)); err == nil {
			chooser.SetStartDir(dir)
		}
		find = choose(chooser.Save)
	}
	w.load("save", find, func(path string) (func(), error) {
		if err := save(data, path); err != nil {
			return nil, fmt.Errorf("%w. The changes are still open here, but they are not saved", reason(err))
		}
		return func() {
			w.doc.saved(path, edits)
			then()
		}, nil
	})
}

func (d *document) encode() ([]byte, error) {
	if d.ng != nil {
		return d.ng.Encode()
	}
	return d.file.Encode()
}

func save(data []byte, path string) error {
	if isNG(data) {
		file, err := pcf.Decode(data)
		if err != nil {
			return err
		}
		return file.Save(path)
	}
	file, err := ccf.Decode(data)
	if err != nil {
		return err
	}
	return file.Save(path)
}

// showFault selects the control with the first fault and returns the message.
func (w *window) showFault(err error) string {
	var invalid *ccf.ValidationError
	if !errors.As(err, &invalid) {
		return capital(err.Error())
	}
	fault := invalid.Faults[0]
	if fault.Object == nil {
		return capital(fault.Message)
	}
	if i := w.doc.reveal(fault.Object); i >= 0 {
		w.navigation.bringIntoView(i)
	}
	return "Correct this first: " + fault.String()
}

// leave runs discard when the document has nothing to lose. If not, it asks.
// After a save, it runs again, because the person can edit during the save.
func (w *window) leave(discard, again func()) {
	if at, _ := w.commitEntries(); at == nil && !w.doc.changed {
		discard()
		return
	}
	w.question.name = filepath.Base(w.doc.path)
	w.question.discarded, w.question.again = discard, again
}

func (w *window) close() { w.leave(func() { w.quit = true }, w.close) }

// answer closes the question and returns what can follow.
func (w *window) answer() (discard, again func()) {
	q := &w.question
	discard, again = q.discarded, q.again
	q.discarded, q.again = nil, nil
	w.focus = w.back
	return discard, again
}

func (w *window) answerSave() {
	_, again := w.answer()
	w.saveFile(false, again)
}

// question asks what to do with the changes before the document goes away.
type question struct {
	guigui.DefaultWidget
	popup                 bw.Popup
	title, detail         bw.Text
	save, discard, cancel control
	name                  string
	discarded, again      func() // Nil when no question waits for an answer.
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
			if q.again != nil {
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

func (q *question) controls() []*control { return []*control{&q.save, &q.discard, &q.cancel} }

func (q *question) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	c.SetButtonInputReceptive(q, true)
	a.AddWidget(&q.title)
	a.AddWidget(&q.detail)
	setNote(&q.title, "Save the changes to "+q.name+"?")
	setText(&q.title, q.title.Value(), theme.ink, 1.25, true)
	setNote(&q.detail, "If you discard the changes, they are lost.")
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
	if q.again != nil && q.at(c) < 0 {
		c.SetFocused(&q.save, true)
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
	}
	// Nothing behind the question can have the other keys.
	return guigui.AbortHandlingInputByWidget(q)
}

// shortcutSave reports whether the person pressed Ctrl+S, or Command+S on
// macOS.
func shortcutSave() bool {
	modifier := ebiten.KeyControl
	if runtime.GOOS == "darwin" {
		modifier = ebiten.KeyMeta
	}
	if !ebiten.IsKeyPressed(modifier) {
		return false
	}
	// Ebitengine names a key by its position on a United States keyboard.
	key := ebiten.KeyS
	for k := ebiten.Key(0); k <= ebiten.KeyMax; k++ {
		if ebiten.KeyName(k) == "s" {
			key = k
		}
	}
	return inpututil.IsKeyJustPressed(key)
}
