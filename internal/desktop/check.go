package desktop

import (
	"image"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// check is a check box with its text. Its bounds include the room for the
// focus ring at the left of the box.
type check struct {
	guigui.DefaultWidget
	text          string
	on, off, ring bool // off: there is nothing to do now.
	act           func()

	label bw.Text
}

func (v *check) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteBool(v.on)
	k.WriteBool(v.off)
	k.WriteBool(v.ring)
}

func (v *check) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.label)
	c.SetPassthrough(&v.label, true)
	ink := theme.ink
	if v.off {
		ink = theme.faint
	}
	setText(&v.label, v.text, ink, 1, false)
	v.label.SetVerticalAlign(bw.VerticalAlignMiddle)
	return nil
}

// box returns the place of the box in the bounds of the widget.
func (v *check) box(c *guigui.Context, r image.Rectangle) image.Rectangle {
	size := 2 * bw.UnitSize(c) / 3
	at := r.Min.Add(image.Pt(ringRoom(c), (r.Dy()-size)/2))
	return image.Rectangle{Min: at, Max: at.Add(image.Pt(size, size))}
}

func (v *check) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	r := b.Bounds()
	r.Min.X = v.box(c, r).Max.X + 8*bw.UnitSize(c)/27
	l.LayoutWidget(&v.label, r)
}

func (v *check) Measure(c *guigui.Context, _ guigui.Constraints) image.Point {
	u := bw.UnitSize(c)
	return image.Pt(ringRoom(c)+2*u/3+8*u/27+v.label.Measure(c, guigui.Constraints{}).X, u)
}

func (v *check) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	if !b.IsHitAtCursor() || !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		return guigui.HandleInputResult{}
	}
	c.SetFocused(v, true)
	if !v.off {
		v.act()
	}
	return guigui.HandleInputByWidget(v)
}

func (v *check) HandleButtonInput(*guigui.Context, *guigui.WidgetBounds) guigui.HandleInputResult {
	if !activates() {
		return guigui.HandleInputResult{}
	}
	if !v.off {
		v.act()
	}
	return guigui.HandleInputByWidget(v)
}

func (v *check) CursorShape(*guigui.Context, *guigui.WidgetBounds) (ebiten.CursorShapeType, bool) {
	return ebiten.CursorShapePointer, !v.off
}

func (v *check) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	r, radius := v.box(c, b.Bounds()), 4*bw.UnitSize(c)/27
	surface, edge := theme.paper, theme.edge
	switch {
	case v.on && v.off:
		surface, edge = theme.faint, theme.faint
	case v.on:
		surface, edge = theme.selection.fill, theme.selection.fill
	case v.off:
		surface, edge = theme.chrome, theme.line
	}
	basicwidgetdraw.DrawRoundedRect(c, dst, r, surface, radius)
	border(c, dst, r, edge, radius, 1.5)
	if v.on {
		drawIconIn(c, dst, "check", r.Inset(2*bw.UnitSize(c)/27), theme.onTone)
	}
	if v.ring && c.IsFocused(v) {
		border(c, dst, r.Inset(-ringRoom(c)), theme.selection.fill, radius+ringRoom(c), 2)
	}
}
