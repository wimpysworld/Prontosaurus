// Package desktop holds the window of the editor.
package desktop

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

const appName = "Prontosaurus"

// Run opens the window and returns when it closes. It opens the configuration
// at path, unless path is empty.
func Run(path string) error {
	w := &window{}
	if path != "" {
		w.openFile(func() (string, error) { return path, nil })
	}
	ebiten.SetWindowClosingHandled(true)
	return guigui.Run(w, &guigui.RunOptions{
		Title:          appName,
		RunGameOptions: &ebiten.RunGameOptions{X11ClassName: "prontosaurus", X11InstanceName: "prontosaurus"},
		WindowSize:     image.Pt(1150, 760), WindowMinSize: image.Pt(1020, 560), AppScale: 1.125,
	})
}

type window struct {
	guigui.DefaultWidget
	doc              document.Document
	loading          <-chan loaded // Nil when no file is on its way.
	failure          string
	name, file       bw.Text
	create           picker // The models that a new file can be for.
	open, save, copy control
	undo, redo       control
	mocha, latte     control
	navigation       navigation
	canvas           canvas
	properties       properties
	question         question
	quit             bool
	back             guigui.Widget // The last stop with the focus. The question gives it back.
	focus            guigui.Widget // Gets the focus at the next tick, unless it is nil.
	// The focus ring appears with the first Tab, so a person who uses the
	// pointer never sees it.
	ring bool
}

func (w *window) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteBool(w.ring)
	k.WriteUint64(w.doc.Revision)
	k.WriteBool(w.doc.Changed)
	k.WriteString(w.failure)
}

func (w *window) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	usePalette(c.ColorMode())
	c.SetButtonInputReceptive(w, true) // For Tab before anything has the focus.

	a.AddWidget(&w.name)
	setText(&w.name, appName, theme.ink, 1.25, true)
	w.name.SetVerticalAlign(bw.VerticalAlignMiddle)

	a.AddWidget(&w.file)
	if !w.doc.File().IsZero() {
		// The mark comes first, because a narrow window cuts a long name.
		if name := w.doc.FileName(); w.doc.ReadOnly() != "" {
			setText(&w.file, "Read-only: "+name, theme.subtle, 1, false)
		} else if w.doc.Changed {
			setText(&w.file, "Changed: "+name, theme.ink, 1, true)
		} else {
			setText(&w.file, name, theme.subtle, 1, false)
		}
		w.file.SetEllipsisString("…")
		w.file.SetVerticalAlign(bw.VerticalAlignMiddle)
	}

	a.AddWidget(&w.create)
	w.create.prompt, w.create.ring = "New", w.ring
	w.create.set("", document.Models(), -1, w.newFile)
	w.open.text = "Open"
	w.open.act = func() { w.openFile(choose(configurations("Open a configuration").Load)) }
	w.save.text, w.copy.text = "Save", "Save As"
	w.save.act = func() { w.saveFile(false, func() {}) }
	w.copy.act = func() { w.saveFile(true, func() {}) }
	w.undo.text, w.redo.text = "Undo", "Redo"
	w.undo.off, w.redo.off = !w.doc.CanUndo(), !w.doc.CanRedo()
	w.undo.act, w.redo.act = func() { w.turn(false) }, func() { w.turn(true) }
	// Until the person chooses, Guigui follows the colour mode of the system.
	w.mocha.text, w.latte.text = "Mocha", "Latte"
	w.mocha.selected, w.latte.selected = theme == &mocha, theme == &latte
	w.mocha.act = func() { c.SetPreferredColorMode(ebiten.ColorModeDark) }
	w.latte.act = func() { c.SetPreferredColorMode(ebiten.ColorModeLight) }
	for _, v := range w.controls() {
		a.AddWidget(v)
	}

	a.AddWidget(&w.navigation)
	a.AddWidget(&w.canvas)
	a.AddWidget(&w.properties)
	w.navigation.doc, w.canvas.doc, w.properties.doc = &w.doc, &w.doc, &w.doc
	w.canvas.failure = w.failure
	w.properties.form.choose, w.properties.form.turn = w.importImage, w.turn
	w.properties.form.change, w.properties.form.remove = w.change, w.remove
	w.navigation.ring, w.canvas.screen.ring, w.properties.form.ring = w.ring, w.ring, w.ring
	for _, v := range slices.Concat(w.controls(), w.canvas.controls()) {
		v.ring = w.ring
	}
	w.buildQuestion(a)
	return nil
}

// controls returns the controls of the top bar, after the list of models.
func (w *window) controls() []*control {
	if w.doc.File().IsZero() {
		return []*control{&w.open, &w.mocha, &w.latte}
	}
	return []*control{&w.open, &w.save, &w.copy, &w.undo, &w.redo, &w.mocha, &w.latte}
}

// stops returns the widgets in the order that Tab visits them.
func (w *window) stops() []guigui.Widget {
	stops := []guigui.Widget{&w.create}
	for _, v := range w.controls() {
		stops = append(stops, v)
	}
	if !w.doc.Device.IsZero() || !w.doc.Panel.IsZero() {
		stops = append(stops, &w.navigation)
	}
	if !w.doc.Panel.IsZero() {
		for _, v := range w.canvas.controls() {
			stops = append(stops, v)
		}
		stops = append(stops, &w.canvas.screen)
	}
	if w.properties.editable() {
		stops = append(stops, w.properties.form.stops()...)
	}
	return stops
}

// commitEntries puts an unfinished entry in the document. When one is not
// valid, it returns the first widget to correct and what to do there.
func (w *window) commitEntries() (guigui.Widget, string) {
	form := &w.properties.form
	if !w.doc.Editable() || form.doc == nil { // Nil before the first build.
		return nil, ""
	}
	for _, f := range form.fields() {
		f.input.CommitWithCurrentInputValue()
	}
	for _, f := range form.fields() {
		if f.failure != "" {
			return &f.input, fmt.Sprintf("Correct the entry %q first. %s", f.label.Value(), f.failure)
		}
	}
	at, missing := form.steps.unfinished()
	return at, missing + " to finish the action first."
}

// turn undoes the last edit, or does it again.
func (w *window) turn(again bool) {
	act, can := w.doc.Undo, w.doc.CanUndo()
	if again {
		act, can = w.doc.Redo, w.doc.CanRedo()
	}
	if !can {
		return
	}
	w.edit(act)
}

// edit runs what can change the selection and the rows of the navigation.
func (w *window) edit(act func()) {
	w.canvas.screen.held = document.ID{} // A drag must not repeat the move.
	act()
	w.properties.form.steps.at = stepPosition{} // Load the draft again.
	w.navigation.bringIntoView(w.navigation.shown())
}

// change runs an edit of the structure and shows its result.
func (w *window) change(act func() error) {
	w.edit(func() {
		w.failure = ""
		if err := act(); err != nil {
			w.failure = "Cannot change the configuration. " + document.Capital(strings.TrimSuffix(err.Error(), ".")) + "."
		}
	})
}

// remove deletes the selection. It asks first when an action needs it.
func (w *window) remove() {
	part := w.doc.Part()
	act := func() {
		w.change(func() error { return w.doc.DeletePart(part) })
		w.focus = &w.navigation // The control for this can go away.
	}
	uses := w.doc.Uses(part)
	if len(uses) == 0 {
		act()
		return
	}
	kind := "device"
	switch {
	case !w.doc.Button().IsZero():
		kind = "button"
	case !part.Control.IsZero():
		kind = "frame"
	case !part.Panel.IsZero():
		kind = w.doc.Traits().PanelWord
	}
	w.question.askRemove(kind, w.doc.Name(part.Record()), uses, act)
}

func (w *window) HandleButtonInput(c *guigui.Context, _ *guigui.WidgetBounds) guigui.HandleInputResult {
	if shortcut(c, "s", ebiten.KeyS) {
		w.saveFile(ebiten.IsKeyPressed(ebiten.KeyShift), func() {})
		return guigui.HandleInputByWidget(w)
	}
	if undo, redo := shortcutHistory(c); undo || redo {
		w.turn(redo)
		return guigui.HandleInputByWidget(w)
	}
	if !inpututil.IsKeyJustPressed(ebiten.KeyTab) {
		return guigui.HandleInputResult{}
	}
	stops := w.stops()
	next, step := 0, 1
	if ebiten.IsKeyPressed(ebiten.KeyShift) {
		next, step = len(stops)-1, -1
	}
	for i, v := range stops {
		if c.IsFocusedOrHasFocusedDescendant(v) {
			next = (i + step + len(stops)) % len(stops)
		}
	}
	c.SetFocused(stops[next], true)
	if input, ok := stops[next].(*bw.TextInput); ok {
		input.SelectAll()
	}
	w.ring = true
	return guigui.HandleInputByWidget(w)
}

func (w *window) Tick(c *guigui.Context, _ *guigui.WidgetBounds) error {
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		w.ring = false
	}
	if !w.question.waits() {
		for _, v := range w.stops() {
			if c.IsFocusedOrHasFocusedDescendant(v) {
				w.back = v
			}
		}
	}
	select {
	case o := <-w.loading:
		w.finish(o)
	default:
	}
	if ebiten.IsWindowBeingClosed() && !w.busy() {
		w.close()
	}
	if w.quit {
		return ebiten.Termination
	}
	if w.focus != nil {
		c.SetFocused(w.focus, true)
		w.focus = nil
	}
	w.question.popup.SetOpen(w.question.waits())
	return nil
}

// finish takes the result of load.
func (w *window) finish(o loaded) {
	w.loading = nil
	if o.err != nil {
		w.failure = document.Capital(strings.TrimSuffix(o.err.Error(), ".")) + "."
	} else if o.use != nil {
		w.failure = ""
		o.use()
	}
}

// areas divides the window. The side areas grow with the window, and the
// canvas takes the rest.
func areas(c *guigui.Context, r image.Rectangle) (bar, left, middle, right image.Rectangle) {
	u := bw.UnitSize(c)
	side := max(8*u, r.Dx()/5)
	bar, middle = r, r
	bar.Max.Y = r.Min.Y + 9*u/4
	middle.Min.Y = bar.Max.Y
	left, right = middle, middle
	left.Max.X = r.Min.X + side
	right.Min.X = r.Max.X - side
	middle.Min.X, middle.Max.X = left.Max.X, right.Min.X
	return bar, left, middle, right
}

func (w *window) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	bar, left, middle, right := areas(c, b.Bounds())
	l.LayoutWidget(&w.navigation, left)
	l.LayoutWidget(&w.canvas, middle)
	l.LayoutWidget(&w.properties, right)

	w.layoutQuestion(c, l)

	u := bw.UnitSize(c)
	at := image.Pt(bar.Max.X-u+ringRoom(c), 0)
	stops := w.controls()
	for i := len(stops) - 1; i >= 0; i-- {
		size := stops[i].Measure(c, guigui.Constraints{})
		size.X = 3 * u // At the minimum width, the file name needs the rest.
		at.X -= size.X
		at.Y = bar.Min.Y + (bar.Dy()-size.Y)/2
		l.LayoutWidget(stops[i], image.Rectangle{Min: at, Max: at.Add(size)})
	}
	size := image.Pt(3*u, w.open.Measure(c, guigui.Constraints{}).Y)
	at.X -= size.X
	l.LayoutWidget(&w.create, image.Rectangle{Min: at, Max: at.Add(size)}) // Its label gets no height.
	name := image.Rect(bar.Min.X+u, bar.Min.Y, bar.Min.X+u+w.name.Measure(c, guigui.Constraints{}).X, bar.Max.Y)
	l.LayoutWidget(&w.name, name)
	l.LayoutWidget(&w.file, image.Rect(name.Max.X+u, bar.Min.Y, at.X-u/2, bar.Max.Y))
}

func (w *window) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	bar, left, middle, right := areas(c, b.Bounds())
	fill := func(r image.Rectangle, clr color.Color) {
		vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), clr, false)
	}
	line := max(1, int(c.Scale()))
	fill(b.Bounds(), theme.chrome)
	fill(middle, theme.paper)
	fill(image.Rect(bar.Min.X, bar.Max.Y-line, bar.Max.X, bar.Max.Y), theme.line)
	fill(image.Rect(left.Max.X-line, left.Min.Y, left.Max.X, left.Max.Y), theme.line)
	fill(image.Rect(right.Min.X, right.Min.Y, right.Min.X+line, right.Max.Y), theme.line)
}
