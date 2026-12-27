// Package desktop holds the window of the editor.
package desktop

import (
	"image"
	"image/color"
	"path/filepath"
	"slices"
	"strings"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const appName = "Prontosaurus"

// Run opens the window and returns when it closes. It opens the configuration
// at path, unless path is empty.
func Run(path string) error {
	w := &window{}
	if path != "" {
		w.openFile(func() (string, error) { return path, nil })
	}
	return guigui.Run(w, &guigui.RunOptions{
		Title:          appName,
		RunGameOptions: &ebiten.RunGameOptions{X11ClassName: "prontosaurus", X11InstanceName: "prontosaurus"},
		WindowSize:     image.Pt(1150, 760), WindowMinSize: image.Pt(940, 560), AppScale: 1.125,
	})
}

type window struct {
	guigui.DefaultWidget
	doc                document
	loading            <-chan loaded // Nil when no file is on its way.
	failure            string
	name, file         bw.Text
	open, mocha, latte control
	navigation         navigation
	canvas             canvas
	properties         properties
	// The focus ring appears with the first Tab, so a person who uses the
	// pointer never sees it.
	ring bool
}

func (w *window) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteBool(w.ring)
	k.WriteUint64(w.doc.revision)
	k.WriteBool(w.doc.changed)
	k.WriteString(w.failure)
}

func (w *window) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	usePalette(c.ColorMode())
	c.SetButtonInputReceptive(w, true) // For Tab before anything has the focus.

	a.AddWidget(&w.name)
	setText(&w.name, appName, theme.ink, 1.25, true)
	w.name.SetVerticalAlign(bw.VerticalAlignMiddle)

	a.AddWidget(&w.file)
	if w.doc.file != nil {
		// The mark comes first, because a narrow window cuts a long name.
		if name := filepath.Base(w.doc.path); w.doc.changed {
			setText(&w.file, "Changed: "+name, theme.ink, 1, true)
		} else {
			setText(&w.file, name, theme.subtle, 1, false)
		}
		w.file.SetEllipsisString("…")
		w.file.SetVerticalAlign(bw.VerticalAlignMiddle)
	}

	w.open.text = "Open"
	w.open.act = func() { w.openFile(choose("Open a configuration", "Pronto configurations (*.ccf)", "ccf", "CCF")) }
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
	w.properties.form.choose = w.importImage
	w.navigation.ring, w.canvas.screen.ring, w.properties.form.ring = w.ring, w.ring, w.ring
	for _, v := range slices.Concat(w.controls(), w.canvas.controls()) {
		v.ring = w.ring
	}
	return nil
}

// controls returns the controls of the top bar.
func (w *window) controls() []*control { return []*control{&w.open, &w.mocha, &w.latte} }

// stops returns the widgets in the order that Tab visits them.
func (w *window) stops() []guigui.Widget {
	stops := []guigui.Widget{&w.open, &w.mocha, &w.latte}
	if w.doc.device != nil || w.doc.panel != nil {
		stops = append(stops, &w.navigation)
	}
	if w.doc.panel != nil {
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

// commitEntries puts an unfinished entry in the document, which a save must do
// first. It reports whether every entry is valid.
//
//nolint:unused // No command saves a file yet.
func (w *window) commitEntries() bool {
	valid := true
	if w.properties.editable() {
		for _, f := range w.properties.form.fields() {
			f.input.CommitWithCurrentInputValue()
			valid = valid && f.failure == ""
		}
		valid = valid && w.properties.form.steps.missing() == ""
	}
	return valid
}

func (w *window) HandleButtonInput(c *guigui.Context, _ *guigui.WidgetBounds) guigui.HandleInputResult {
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

func (w *window) Tick(*guigui.Context, *guigui.WidgetBounds) error {
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		w.ring = false
	}
	select {
	case o := <-w.loading:
		w.loading = nil
		if o.err != nil {
			w.failure = capital(o.err.Error())
		} else if o.use != nil {
			w.failure = ""
			o.use()
		}
	default:
	}
	return nil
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

	u := bw.UnitSize(c)
	at := image.Pt(bar.Max.X-u+ringRoom(c), 0)
	stops := w.controls()
	for i := len(stops) - 1; i >= 0; i-- {
		size := stops[i].Measure(c, guigui.Constraints{})
		at.X -= size.X
		at.Y = bar.Min.Y + (bar.Dy()-size.Y)/2
		l.LayoutWidget(stops[i], image.Rectangle{Min: at, Max: at.Add(size)})
	}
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

func capital(s string) string { return strings.ToUpper(s[:1]) + s[1:] }
