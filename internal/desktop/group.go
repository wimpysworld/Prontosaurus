package desktop

import (
	"image"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// group is the header of a part of the inspector. Enter, Space or a click
// folds the part.
type group struct {
	guigui.DefaultWidget
	title, count string
	open, ring   bool
	turn         func()

	name, number bw.Text
}

func (v *group) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteBool(v.open)
	k.WriteBool(v.ring)
}

func (v *group) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	setText(&v.name, v.title, theme.ink, 1, true)
	setText(&v.number, v.count, theme.subtle, 1, false)
	v.number.SetHorizontalAlign(bw.HorizontalAlignEnd)
	for _, t := range []*bw.Text{&v.name, &v.number} {
		a.AddWidget(t)
		c.SetPassthrough(t, true)
		t.SetVerticalAlign(bw.VerticalAlignMiddle)
	}
	return nil
}

func (v *group) Measure(c *guigui.Context, constraints guigui.Constraints) image.Point {
	width, _ := constraints.FixedWidth()
	return image.Pt(width, 11*bw.UnitSize(c)/9)
}

func (v *group) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u, r := bw.UnitSize(c), b.Bounds()
	r.Min.X += u
	r.Max.X -= u / 2
	l.LayoutWidget(&v.name, r)
	l.LayoutWidget(&v.number, r)
}

func (v *group) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	if !b.IsHitAtCursor() || !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		return guigui.HandleInputResult{}
	}
	c.SetFocused(v, true)
	v.turn()
	return guigui.HandleInputByWidget(v)
}

func (v *group) HandleButtonInput(*guigui.Context, *guigui.WidgetBounds) guigui.HandleInputResult {
	if !activates() {
		return guigui.HandleInputResult{}
	}
	v.turn()
	return guigui.HandleInputByWidget(v)
}

// activates reports whether a key that acts on the focused widget goes down.
func activates() bool {
	pressed := inpututil.IsKeyJustPressed
	return pressed(ebiten.KeyEnter) || pressed(ebiten.KeyNumpadEnter) || pressed(ebiten.KeySpace)
}

func (v *group) CursorShape(*guigui.Context, *guigui.WidgetBounds) (ebiten.CursorShapeType, bool) {
	return ebiten.CursorShapePointer, true
}

func (v *group) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	u, r, line := bw.UnitSize(c), b.Bounds(), max(1, int(c.Scale()))
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(line), theme.line, false)
	arrow, size := "chevr", 14*u/27
	if v.open {
		arrow = "chevd"
	}
	drawIcon(c, dst, arrow, r.Min.Add(image.Pt(8*u/27, (r.Dy()-size)/2)), size, theme.subtle)
	if v.ring && c.IsFocused(v) {
		r.Min.Y += line
		border(c, dst, r.Inset(line), theme.selection.fill, 2*u/9, 2)
	}
}
