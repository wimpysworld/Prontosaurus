package desktop

import (
	"image"
	"image/color"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// gridColumns is the length of a row in a grid of colours.
const gridColumns = 16

// A grid is the open list of a picker for a colour. As a menuList does, it takes
// the focus, and it covers what is under it.
type grid struct {
	guigui.DefaultWidget
	of      *picker
	palette color.Palette
	at      int // The highlighted colour.
	top     layer
	entered bool        // The next tick takes the focus.
	cursor  image.Point // A pointer that rests does not move the highlight.
}

func (v *grid) show() {
	v.at, v.entered, v.cursor = max(0, v.of.current), true, image.Pt(ebiten.CursorPosition())
	v.top.closed = func() { v.of.menu.left = true }
	v.top.show(v, v.top.place) // The layout of the picker keeps the place.
}

func (v *grid) close(c *guigui.Context) {
	v.top.hide()
	v.of.menu.close(c) // This gives the focus back.
}

func (v *grid) choose(c *guigui.Context, i int) {
	v.close(c)
	if i != v.of.current {
		v.of.pick(i)
	}
}

// cell returns the size of the place of one colour. A full row is about as wide as
// the inspector.
func (v *grid) cell(c *guigui.Context) int {
	if len(v.palette) < gridColumns {
		return bw.UnitSize(c)
	}
	return 20 * bw.UnitSize(c) / 27
}

// place returns the bounds under the anchor, or above it when only that place
// has the room. The layer moves them into the window.
func (v *grid) place(c *guigui.Context, anchor image.Rectangle) image.Rectangle {
	columns, lines := min(len(v.palette), gridColumns), (len(v.palette)+gridColumns-1)/gridColumns
	size := image.Pt(columns, lines).Mul(v.cell(c)).Add(image.Pt(menuPad(c), menuPad(c)).Mul(2))
	at, app := image.Pt(anchor.Min.X, anchor.Max.Y), c.AppBounds()
	if above := anchor.Min.Y - size.Y; at.Y+size.Y > app.Max.Y && above >= app.Min.Y {
		at.Y = above
	}
	return image.Rectangle{Min: at, Max: at.Add(size)}
}

// bounds returns the place of one colour.
func (v *grid) bounds(c *guigui.Context, b *guigui.WidgetBounds, i int) image.Rectangle {
	size := v.cell(c)
	at := b.Bounds().Inset(menuPad(c)).Min.Add(image.Pt(i%gridColumns, i/gridColumns).Mul(size))
	return image.Rectangle{Min: at, Max: at.Add(image.Pt(size, size))}
}

func (v *grid) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteInt(v.at)
	k.WriteInt(v.of.current)
	k.WriteInt(len(v.palette))
}

func (v *grid) Build(c *guigui.Context, _ *guigui.ChildAdder) error {
	c.SetButtonInputReceptive(v, true)
	return nil
}

func (v *grid) Tick(c *guigui.Context, _ *guigui.WidgetBounds) error {
	if v.entered {
		v.entered = false
		c.SetFocused(v, true)
	}
	return nil
}

func (v *grid) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	if !b.IsHitAtCursor() {
		return guigui.HandleInputResult{}
	}
	old, over, cursor := v.at, -1, image.Pt(ebiten.CursorPosition())
	for i := range v.palette {
		if cursor.In(v.bounds(c, b, i)) {
			over = i
		}
	}
	if over >= 0 && cursor != v.cursor {
		v.at = over
	}
	v.cursor = cursor
	if over >= 0 && inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		v.choose(c, over)
		return guigui.HandleInputByWidget(v)
	}
	if v.at != old {
		return guigui.HandleInputByWidget(v)
	}
	return guigui.AbortHandlingInputByWidget(v)
}

func (v *grid) HandleButtonInput(c *guigui.Context, _ *guigui.WidgetBounds) guigui.HandleInputResult {
	pressed, step := inpututil.IsKeyJustPressed, 0
	switch {
	case pressed(ebiten.KeyEnter), pressed(ebiten.KeyNumpadEnter), pressed(ebiten.KeySpace):
		v.choose(c, v.at)
	case pressed(ebiten.KeyEscape):
		v.close(c)
	case repeats(ebiten.KeyArrowLeft):
		step = -1
	case repeats(ebiten.KeyArrowRight):
		step = 1
	case repeats(ebiten.KeyArrowUp):
		step = -gridColumns
	case repeats(ebiten.KeyArrowDown):
		step = gridColumns
	default:
		// Nothing behind the grid can have the other keys, such as Tab.
		return guigui.AbortHandlingInputByWidget(v)
	}
	if at := v.at + step; at >= 0 && at < len(v.palette) {
		v.at = at
	}
	return guigui.HandleInputByWidget(v)
}

func (v *grid) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	u := bw.UnitSize(c)
	for i, clr := range v.palette {
		r := v.bounds(c, b, i)
		drawSquare(c, dst, r.Inset(u/9), clr)
		switch i {
		case v.at:
			border(c, dst, r, theme.selection.fill, 4*u/27, 2)
		case v.of.current:
			border(c, dst, r, theme.ink, 4*u/27, 2)
		}
	}
}

// drawSquare shows a colour of the remote. The edge keeps it visible on a surface
// of the same colour.
func drawSquare(c *guigui.Context, dst *ebiten.Image, r image.Rectangle, clr color.Color) {
	fill := func(r image.Rectangle, clr color.Color) {
		vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), clr, false)
	}
	fill(r, theme.edge)
	fill(r.Inset(lineWidth(c)), clr)
}
