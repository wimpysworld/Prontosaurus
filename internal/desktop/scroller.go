package desktop

import (
	"image"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/ebiten/v2"
)

// scroller shows one widget that can be higher than its room. The owner sets
// content before the first Build.
type scroller struct {
	guigui.DefaultWidget
	content guigui.Widget

	thumb        thumb
	y            float64 // How far the content is scrolled.
	room, height int     // Of the view and of the content, at the last layout.
	head         int     // A place in the content that can come to the top, with free space under a short content.
}

func (v *scroller) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) { k.WriteFloat64(v.y) }

func (v *scroller) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(v.content)
	a.AddWidget(&v.thumb)
	c.SetClipChildren(v, true)
	c.SetPassthrough(&v.thumb, true)
	return nil
}

// reset goes back to the top.
func (v *scroller) reset() { v.y = 0 }

// show scrolls so that r is in view, with some space around it. r is from the
// corner of the content. When r is higher than the room, its top is in view.
func (v *scroller) show(r image.Rectangle, space int) {
	if y := int(v.y); r.Min.Y >= y && r.Max.Y <= y+v.room {
		return
	}
	r = r.Inset(-space)
	v.y = min(max(v.y, float64(r.Max.Y-v.room)), float64(r.Min.Y))
}

// most returns how far the content can scroll.
func (v *scroller) most() int {
	if v.height <= v.room {
		return 0
	}
	return max(v.height-v.room, v.head)
}

// limit keeps the content in the view.
func (v *scroller) limit() { v.y = max(min(v.y, float64(v.most())), 0) }

func (v *scroller) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u, r := bw.UnitSize(c), b.Bounds()
	v.room, v.height = r.Dy(), v.content.Measure(c, guigui.FixedWidthConstraints(r.Dx())).Y
	v.limit() // The content can be shorter now.
	at := r.Min.Sub(image.Pt(0, int(v.y)))
	l.LayoutWidget(v.content, image.Rectangle{Min: at, Max: at.Add(image.Pt(r.Dx(), v.height))})
	var bar image.Rectangle
	if most := v.most(); most > 0 {
		size := max(v.room*v.room/(v.room+most), u)
		y := r.Min.Y + (v.room-size)*int(v.y)/most
		x := r.Max.X - 2*u/27
		bar = image.Rect(x-5*u/27, y, x, y+size)
	}
	l.LayoutWidget(&v.thumb, bar)
}

func (v *scroller) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	_, dy := ebiten.ScrollDelta()
	if dy == 0 || !b.IsHitAtCursor() {
		return guigui.HandleInputResult{}
	}
	y := v.y
	v.y -= dy * c.DeviceScale()
	v.limit()
	if v.y == y {
		return guigui.HandleInputResult{}
	}
	return guigui.HandleInputByWidget(v)
}

// thumb shows the position. It is a widget, so that it is above the content.
type thumb struct{ guigui.DefaultWidget }

func (v *thumb) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	if r := b.Bounds(); !r.Empty() {
		basicwidgetdraw.DrawRoundedRect(c, dst, r, theme.edge, min(r.Dx(), r.Dy())/2)
	}
}
