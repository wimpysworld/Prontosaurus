package desktop

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wimpysworld/Prontosaurus/internal/document"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
)

const maxZoom = 8

// canvas is the area in the middle.
type canvas struct {
	guigui.DefaultWidget
	doc             *document.Document
	failure         string // Why the last file did not open.
	note, level     bw.Text
	message         bw.Text
	out, in         control
	normal, pressed control
	scroll          bw.Panel
	screen          screen
}

func (v *canvas) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteUint64(v.doc.Revision)
	k.WriteString(v.failure)
	k.WriteInt(v.screen.zoom)
}

func (v *canvas) controls() []*control {
	return []*control{&v.out, &v.in, &v.normal, &v.pressed}
}

func (v *canvas) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	text, clr := v.failure, theme.failure.text
	if locked := v.doc.ReadOnly(); text == "" && locked != "" {
		text, clr = "You cannot edit this file, because "+locked+".", theme.warning.text
	}
	setNote(&v.message, text)
	if text != "" {
		a.AddWidget(&v.message)
		setText(&v.message, text, clr, 1, true)
	}
	if v.doc.Panel.IsZero() {
		a.AddWidget(&v.note)
		setNote(&v.note, "Open a configuration to see its panels.")
		if !v.doc.File().IsZero() {
			setNote(&v.note, "This configuration has no "+v.doc.Traits().PanelWord+"s.")
		}
		if !v.doc.Device.IsZero() {
			setNote(&v.note, "Select a "+v.doc.Traits().PanelWord+" to see its controls.")
		}
		v.note.SetHorizontalAlign(bw.HorizontalAlignCenter)
		v.note.SetVerticalAlign(bw.VerticalAlignMiddle)
		return nil
	}

	zoom := &v.screen.zoom
	v.out.text, v.in.text = "-", "+"
	v.out.act = func() { *zoom = max(1, *zoom-1) }
	v.in.act = func() { *zoom = min(maxZoom, *zoom+1) }
	v.normal.text, v.pressed.text = "Normal", "Pressed"
	v.normal.selected, v.pressed.selected = !v.doc.Pressed, v.doc.Pressed
	v.normal.act = func() { v.doc.SetPressed(false) }
	v.pressed.act = func() { v.doc.SetPressed(true) }
	for _, w := range v.controls() {
		a.AddWidget(w)
	}
	a.AddWidget(&v.level)
	setText(&v.level, fmt.Sprintf("%dx", *zoom), theme.ink, 1, false)
	v.level.SetHorizontalAlign(bw.HorizontalAlignCenter)
	v.level.SetVerticalAlign(bw.VerticalAlignMiddle)

	a.AddWidget(&v.scroll)
	v.screen.doc = v.doc
	v.scroll.SetContent(&v.screen)
	return nil
}

func (v *canvas) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u := bw.UnitSize(c)
	r := b.Bounds().Inset(u / 2)
	if v.message.Value() != "" {
		m := r
		m.Max.Y = r.Min.Y + v.message.Measure(c, guigui.FixedWidthConstraints(r.Dx())).Y
		l.LayoutWidget(&v.message, m)
		r.Min.Y = m.Max.Y + u/2
	}
	if v.doc.Panel.IsZero() {
		l.LayoutWidget(&v.note, r)
		return
	}
	size := v.normal.Measure(c, guigui.Constraints{})
	x := r.Min.X
	place := func(w guigui.Widget, width int) {
		l.LayoutWidget(w, image.Rect(x, r.Min.Y, x+width, r.Min.Y+size.Y))
		x += width
	}
	place(&v.out, size.Y)
	place(&v.level, size.Y)
	place(&v.in, size.Y)
	x = r.Max.X - 2*size.X
	place(&v.normal, size.X)
	place(&v.pressed, size.X)

	// Centre the screen until it is larger than the space. Then it scrolls.
	r.Min.Y += size.Y + u/2
	want := v.screen.Measure(c, guigui.Constraints{})
	want = image.Pt(min(want.X, r.Dx()), min(want.Y, r.Dy()))
	at := r.Min.Add(r.Size().Sub(want).Div(2))
	l.LayoutWidget(&v.scroll, image.Rectangle{Min: at, Max: at.Add(want)})
}

// screen shows the panel with whole device pixels for each native pixel.
type screen struct {
	guigui.DefaultWidget
	doc   *document.Document
	zoom  int
	image *ebiten.Image
	drawn uint64 // The revision in image.
	ring  bool

	held  document.ID // The button that the pointer holds, or zero.
	from  image.Point // The device pixel where the hold started.
	grip  image.Point // The native pixel of the pointer, from the position of held.
	moves bool        // The pointer went far enough for a drag.

	picked func() // Runs after a selection here.
}

func (v *screen) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteUint64(v.doc.Revision)
	k.WriteInt(v.zoom)
	k.WriteBool(v.ring)
}

// pixel returns the side of a native pixel in device pixels.
func (v *screen) pixel(c *guigui.Context) int {
	return v.zoom * max(1, int(math.Round(c.DeviceScale())))
}

// margin keeps room for the outline of a control at the edge of the panel.
func margin(c *guigui.Context) int { return int(math.Ceil(4 * c.DeviceScale())) }

func (v *screen) Measure(c *guigui.Context, _ guigui.Constraints) image.Point {
	m := 2 * margin(c)
	return v.doc.Screen.Rect.Size().Mul(v.pixel(c)).Add(image.Pt(m, m))
}

func (v *screen) origin(c *guigui.Context, b *guigui.WidgetBounds) image.Point {
	return b.Bounds().Min.Add(image.Pt(margin(c), margin(c)))
}

// controlAt returns the index of the control at a position on the canvas, or
// -1. The panel starts at origin, and pixel is the side of a native pixel.
func controlAt(controls []panel.Control, position, origin image.Point, pixel int) int {
	// No control is visible outside the panel.
	return panel.At(controls, nativePixel(position, origin, pixel))
}

// pick selects a control, and reports whether the selection could change.
func (v *screen) pick(i int) bool {
	ok := v.doc.SelectControl(i)
	if ok {
		v.picked()
	}
	return ok
}

func (v *screen) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	at, origin, pixel := image.Pt(ebiten.CursorPosition()), v.origin(c, b), v.pixel(c)
	if b.IsHitAtCursor() && inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		c.SetFocused(v, true) // This commits an entry, so it comes before the selection.
		v.held = document.ID{}
		if v.pick(controlAt(v.doc.Controls, at, origin, pixel)) && v.doc.Movable() {
			v.held, v.from, v.moves = v.doc.Selected(), at, false
			stored, _ := v.doc.Bounds(v.held)
			v.grip = nativePixel(at, origin, pixel).Sub(stored)
		}
		return guigui.HandleInputByWidget(v)
	}
	if v.held.IsZero() {
		return guigui.HandleInputResult{}
	}
	if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) || v.held != v.doc.Selected() {
		v.held = document.ID{}
		v.doc.EndDrag()
		return guigui.HandleInputResult{}
	}
	// A click that is not quite still must not move the button.
	slack := margin(c)
	if far := at.Sub(v.from); max(far.X, -far.X, far.Y, -far.Y) >= slack {
		v.moves = true
	}
	if v.moves {
		v.doc.Drag(v.held, nativePixel(at, origin, pixel).Sub(v.grip))
	}
	return guigui.HandleInputByWidget(v)
}

// nativePixel returns the native pixel at a position on the canvas, which can
// be outside the panel.
func nativePixel(position, origin image.Point, pixel int) image.Point {
	floor := func(n int) int { return int(math.Floor(float64(n) / float64(pixel))) }
	p := position.Sub(origin)
	return image.Pt(floor(p.X), floor(p.Y))
}

// HandleButtonInput moves the selected button with the arrow keys. Page Up and
// Page Down select a control, also one that is outside the panel.
func (v *screen) HandleButtonInput(*guigui.Context, *guigui.WidgetBounds) guigui.HandleInputResult {
	repeats := func(key ebiten.Key) bool {
		d := inpututil.KeyPressDuration(key)
		return d == 1 || d >= 24 && d%3 == 0
	}
	if n := len(v.doc.Controls); n > 0 {
		switch {
		case repeats(ebiten.KeyPageDown):
			v.pick((v.doc.Control + 1) % n)
			return guigui.HandleInputByWidget(v)
		case repeats(ebiten.KeyPageUp):
			v.pick((max(v.doc.Control, 0) + n - 1) % n)
			return guigui.HandleInputByWidget(v)
		}
	}
	if !v.doc.Movable() {
		return guigui.HandleInputResult{}
	}
	for key, by := range map[ebiten.Key]image.Point{
		ebiten.KeyLeft: {X: -1}, ebiten.KeyRight: {X: 1}, ebiten.KeyUp: {Y: -1}, ebiten.KeyDown: {Y: 1},
	} {
		if repeats(key) {
			if v.doc.Settled() {
				at, _ := v.doc.Bounds(v.doc.Selected())
				v.doc.Drag(v.doc.Selected(), at.Add(by))
			}
			return guigui.HandleInputByWidget(v)
		}
	}
	return guigui.HandleInputResult{}
}

func (v *screen) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	size := v.doc.Screen.Rect.Size()
	if v.image == nil || v.image.Bounds().Size() != size {
		v.image, v.drawn = ebiten.NewImage(size.X, size.Y), 0
	}
	if v.drawn != v.doc.Revision {
		v.drawn = v.doc.Revision
		v.image.WritePixels(v.doc.Screen.Pix)
	}
	origin, pixel := v.origin(c, b), v.pixel(c)
	var op ebiten.DrawImageOptions
	op.GeoM.Scale(float64(pixel), float64(pixel))
	op.GeoM.Translate(float64(origin.X), float64(origin.Y))
	dst.DrawImage(v.image, &op)

	line := margin(c) / 4
	whole := image.Rectangle{Min: origin, Max: origin.Add(size.Mul(pixel))}
	outline(dst, whole.Inset(-line), theme.line, line) // White on Latte has no edge.
	if v.ring && c.IsFocused(v) {
		outline(dst, whole.Inset(-3*line), theme.selection.fill, 2*line)
	}
	if v.doc.Selected().IsZero() || v.doc.Controls[v.doc.Control].Visible.Empty() {
		return
	}
	// The outline is outside the control, so it hides none of its pixels. Two
	// tones show on every colour.
	r := v.doc.Controls[v.doc.Control].Visible
	r = image.Rectangle{Min: origin.Add(r.Min.Mul(pixel)), Max: origin.Add(r.Max.Mul(pixel))}
	outline(dst, r.Inset(-line), theme.paper, line)
	outline(dst, r.Inset(-3*line), theme.selection.fill, 2*line)
}

func outline(dst *ebiten.Image, r image.Rectangle, clr color.Color, width int) {
	w := float32(width)
	vector.StrokeRect(dst, float32(r.Min.X)+w/2, float32(r.Min.Y)+w/2, float32(r.Dx())-w, float32(r.Dy())-w, w, clr, false)
}
