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
}

func (v *screen) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteUint64(v.doc.revision)
	k.WriteInt(v.zoom)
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
	if !b.IsHitAtCursor() || !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		return guigui.HandleInputResult{}
	}
	v.doc.selectControl(controlAt(v.doc.controls, image.Pt(ebiten.CursorPosition()), v.origin(c, b), v.pixel(c)))
	return guigui.HandleInputByWidget(v)
}

func (v *screen) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	if v.image == nil {
		v.image = ebiten.NewImage(panel.Bounds.Dx(), panel.Bounds.Dy())
	}
	if v.drawn != v.doc.revision {
		v.drawn = v.doc.revision
		pixels := make([]byte, 0, 4*len(v.doc.screen.Pix))
		for _, level := range v.doc.screen.Pix {
			y := panel.Greys[level].(color.Gray).Y
			pixels = append(pixels, y, y, y, 255)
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
	if v.doc.control < 0 {
		return
	}
	// The outline is outside the control, so it hides none of its pixels. Two
	// tones show on every grey.
	r := v.doc.controls[v.doc.control].Visible
	r = image.Rectangle{Min: origin.Add(r.Min.Mul(pixel)), Max: origin.Add(r.Max.Mul(pixel))}
	outline(dst, r.Inset(-line), theme.paper, line)
	outline(dst, r.Inset(-3*line), theme.selection.fill, 2*line)
}

func outline(dst *ebiten.Image, r image.Rectangle, clr color.Color, width int) {
	w := float32(width)
	vector.StrokeRect(dst, float32(r.Min.X)+w/2, float32(r.Min.Y)+w/2, float32(r.Dx())-w, float32(r.Dy())-w, w, clr, false)
}
