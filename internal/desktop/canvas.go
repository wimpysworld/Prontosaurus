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

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
)

const maxZoom = 8

// canvas is the area in the middle.
type canvas struct {
	guigui.DefaultWidget
	doc             *document
	failure         string // Why the last file did not open.
	note, level     bw.Text
	message         bw.Text
	out, in         control
	normal, pressed control
	scroll          bw.Panel
	screen          screen
}

func (v *canvas) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteUint64(v.doc.revision)
	k.WriteString(v.failure)
	k.WriteInt(v.screen.zoom)
}

func (v *canvas) controls() []*control {
	return []*control{&v.out, &v.in, &v.normal, &v.pressed}
}

func (v *canvas) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	if v.failure != "" {
		a.AddWidget(&v.message)
		setNote(&v.message, v.failure)
		setText(&v.message, v.failure, theme.failure.text, 1, true)
	}
	if v.doc.panel == nil {
		a.AddWidget(&v.note)
		setNote(&v.note, "Open a configuration to see its panels.")
		if v.doc.file != nil {
			setNote(&v.note, "This configuration has no panels.")
		}
		if v.doc.device != nil {
			setNote(&v.note, "Select a panel to see its controls.")
		}
		v.note.SetHorizontalAlign(bw.HorizontalAlignCenter)
		v.note.SetVerticalAlign(bw.VerticalAlignMiddle)
		return nil
	}

	zoom := &v.screen.zoom
	if *zoom == 0 {
		*zoom = 2
	}
	v.out.text, v.in.text = "-", "+"
	v.out.act = func() { *zoom = max(1, *zoom-1) }
	v.in.act = func() { *zoom = min(maxZoom, *zoom+1) }
	v.normal.text, v.pressed.text = "Normal", "Pressed"
	v.normal.selected, v.pressed.selected = !v.doc.pressed, v.doc.pressed
	v.normal.act = func() { v.doc.setPressed(false) }
	v.pressed.act = func() { v.doc.setPressed(true) }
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
	if v.failure != "" {
		m := r
		m.Max.Y = r.Min.Y + v.message.Measure(c, guigui.FixedWidthConstraints(r.Dx())).Y
		l.LayoutWidget(&v.message, m)
		r.Min.Y = m.Max.Y + u/2
	}
	if v.doc.panel == nil {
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
	doc   *document
	zoom  int
	image *ebiten.Image
	drawn uint64 // The revision in image.
	ring  bool

	held  *ccf.Child  // The button that the pointer holds, or nil.
	from  image.Point // The device pixel where the hold started.
	grip  image.Point // The native pixel of the pointer, from the position of held.
	moves bool        // The pointer went far enough for a drag.
}

func (v *screen) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteUint64(v.doc.revision)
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
	return panel.Bounds.Size().Mul(v.pixel(c)).Add(image.Pt(m, m))
}

func (v *screen) origin(c *guigui.Context, b *guigui.WidgetBounds) image.Point {
	return b.Bounds().Min.Add(image.Pt(margin(c), margin(c)))
}

// controlAt returns the index of the control at a position on the canvas, or
// -1. The panel starts at origin, and pixel is the side of a native pixel.
func controlAt(controls []panel.Control, position, origin image.Point, pixel int) int {
	p := position.Sub(origin)
	if !p.In(image.Rectangle{Max: panel.Bounds.Size().Mul(pixel)}) {
		return -1
	}
	return panel.At(controls, p.Div(pixel))
}

func (v *screen) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	at, origin, pixel := image.Pt(ebiten.CursorPosition()), v.origin(c, b), v.pixel(c)
	if b.IsHitAtCursor() && inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		c.SetFocused(v, true) // This commits an entry, so it comes before the selection.
		v.doc.selectControl(controlAt(v.doc.controls, at, origin, pixel))
		v.held = nil
		if child := v.doc.selected(); child != nil && child.Button != nil {
			v.held, v.from, v.moves = child, at, false
			v.grip = nativePixel(at, origin, pixel).Sub(image.Pt(int(child.X), int(child.Y)))
		}
		return guigui.HandleInputByWidget(v)
	}
	if v.held == nil {
		return guigui.HandleInputResult{}
	}
	if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) || v.held != v.doc.selected() {
		v.held = nil
		return guigui.HandleInputResult{}
	}
	// A click that is not quite still must not move the button.
	slack := margin(c)
	if far := at.Sub(v.from); max(far.X, -far.X, far.Y, -far.Y) >= slack {
		v.moves = true
	}
	if v.moves {
		v.doc.moveTo(v.held, nativePixel(at, origin, pixel).Sub(v.grip))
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
	if n := len(v.doc.controls); n > 0 {
		switch {
		case repeats(ebiten.KeyPageDown):
			v.doc.selectControl((v.doc.control + 1) % n)
			return guigui.HandleInputByWidget(v)
		case repeats(ebiten.KeyPageUp):
			v.doc.selectControl((max(v.doc.control, 0) + n - 1) % n)
			return guigui.HandleInputByWidget(v)
		}
	}
	child := v.doc.selected()
	if child == nil || child.Button == nil {
		return guigui.HandleInputResult{}
	}
	for key, by := range map[ebiten.Key]image.Point{
		ebiten.KeyLeft: {X: -1}, ebiten.KeyRight: {X: 1}, ebiten.KeyUp: {Y: -1}, ebiten.KeyDown: {Y: 1},
	} {
		if repeats(key) {
			v.doc.moveTo(child, image.Pt(int(child.X), int(child.Y)).Add(by))
			return guigui.HandleInputByWidget(v)
		}
	}
	return guigui.HandleInputResult{}
}

func (v *screen) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	if v.image == nil {
		v.image = ebiten.NewImage(panel.Bounds.Dx(), panel.Bounds.Dy())
	}
	if v.drawn != v.doc.revision {
		v.drawn = v.doc.revision
		pixels := make([]byte, 0, 4*len(v.doc.screen.Pix))
		for _, i := range v.doc.screen.Pix {
			r, g, b, _ := v.doc.screen.Palette[i].RGBA()
			pixels = append(pixels, byte(r>>8), byte(g>>8), byte(b>>8), 255) //nolint:gosec // Each has 16 bits.
		}
		v.image.WritePixels(pixels)
	}
	origin, pixel := v.origin(c, b), v.pixel(c)
	var op ebiten.DrawImageOptions
	op.GeoM.Scale(float64(pixel), float64(pixel))
	op.GeoM.Translate(float64(origin.X), float64(origin.Y))
	dst.DrawImage(v.image, &op)

	line := margin(c) / 4
	whole := image.Rectangle{Min: origin, Max: origin.Add(panel.Bounds.Size().Mul(pixel))}
	outline(dst, whole.Inset(-line), theme.line, line) // White on Latte has no edge.
	if v.ring && c.IsFocused(v) {
		outline(dst, whole.Inset(-3*line), theme.selection.fill, 2*line)
	}
	if v.doc.selected() == nil || v.doc.controls[v.doc.control].Visible.Empty() {
		return
	}
	// The outline is outside the control, so it hides none of its pixels. Two
	// tones show on every colour.
	r := v.doc.controls[v.doc.control].Visible
	r = image.Rectangle{Min: origin.Add(r.Min.Mul(pixel)), Max: origin.Add(r.Max.Mul(pixel))}
	outline(dst, r.Inset(-line), theme.paper, line)
	outline(dst, r.Inset(-3*line), theme.selection.fill, 2*line)
}

func outline(dst *ebiten.Image, r image.Rectangle, clr color.Color, width int) {
	w := float32(width)
	vector.StrokeRect(dst, float32(r.Min.X)+w/2, float32(r.Min.Y)+w/2, float32(r.Dx())-w, float32(r.Dy())-w, w, clr, false)
}
