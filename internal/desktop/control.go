package desktop

import (
	"image"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// A control is a button that works with the keyboard and takes its colours
// from the palette. Guigui's own button does neither. Its bounds include
// the room for the focus ring.
type control struct {
	guigui.DefaultWidget
	label    bw.Text
	text     string
	act      func()
	selected bool
	off      bool // There is nothing to do now.
	ring     bool // Show the focus.
	over     bool
}

func (v *control) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteString(v.text)
	k.WriteBool(v.selected)
	k.WriteBool(v.off)
	k.WriteBool(v.ring)
}

func (v *control) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.label)
	c.SetPassthrough(&v.label, true)
	ink := theme.ink
	if v.off {
		ink = theme.subtle
	}
	setText(&v.label, v.text, ink, 1, v.selected)
	v.label.SetHorizontalAlign(bw.HorizontalAlignCenter)
	v.label.SetVerticalAlign(bw.VerticalAlignMiddle)
	return nil
}

func (v *control) Layout(_ *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	l.LayoutWidget(&v.label, b.Bounds())
}

func (v *control) Measure(c *guigui.Context, _ guigui.Constraints) image.Point {
	u := bw.UnitSize(c)
	return image.Pt(4*u, 5*u/4+2*ringRoom(c))
}

func ringRoom(c *guigui.Context) int { return bw.UnitSize(c) / 5 }

func (v *control) Tick(_ *guigui.Context, b *guigui.WidgetBounds) error {
	if over := b.IsHitAtCursor(); over != v.over {
		v.over = over
		guigui.RequestRedraw(v)
	}
	return nil
}

func (v *control) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	if !b.IsHitAtCursor() || !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		return guigui.HandleInputResult{}
	}
	c.SetFocused(v, true)
	if !v.off { // The focus can commit an entry, and act must not undo it.
		v.act()
	}
	return guigui.HandleInputByWidget(v)
}

func (v *control) HandleButtonInput(*guigui.Context, *guigui.WidgetBounds) guigui.HandleInputResult {
	if !inpututil.IsKeyJustPressed(ebiten.KeyEnter) && !inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter) && !inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		return guigui.HandleInputResult{}
	}
	v.act()
	return guigui.HandleInputByWidget(v)
}

func (v *control) CursorShape(*guigui.Context, *guigui.WidgetBounds) (ebiten.CursorShapeType, bool) {
	return ebiten.CursorShapePointer, !v.off
}

func (v *control) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	room, radius := ringRoom(c), 2*bw.UnitSize(c)/5
	surface, edge := theme.raised, theme.line
	switch {
	case v.selected:
		surface, edge = theme.selection.wash, theme.selection.fill
	case v.over && !v.off:
		surface = blend(surface, theme.ink, 0.08) // More takes Latte's ink below 4.5:1.
	}
	r := b.Bounds().Inset(room)
	basicwidgetdraw.DrawRoundedRect(c, dst, r, surface, radius)
	border(c, dst, r, edge, radius, 1)
	if v.ring && c.IsFocused(v) {
		border(c, dst, b.Bounds(), theme.selection.fill, radius+room, 2)
	}
}
