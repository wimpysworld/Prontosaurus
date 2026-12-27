package desktop

import (
	"image"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// layer shows a widget above the window, outside the bounds of its parent.
// Guigui's Popup draws a frame and a shadow in its own colours. The parent
// adds the layer only while shown() is true, and lays it out at any bounds.
type layer struct {
	guigui.DefaultWidget
	passive bool            // It takes no input: a tooltip.
	raised  bool            // The surface is raised, not paper: a tooltip.
	keep    image.Rectangle // A press here does not close the layer.
	closed  func()          // Runs after a press outside closes the layer.

	top   guigui.LayerWidget[*sheet]
	place image.Rectangle
	open  bool
	front bool // The next Build brings it above the other layers.
}

// show puts the content at place, moved to fit inside the window.
func (v *layer) show(content guigui.Widget, place image.Rectangle) {
	s := v.top.Widget()
	s.of, s.content = v, content
	v.place, v.open, v.front = place, true, true
	guigui.RequestRebuild()
}

func (v *layer) hide() {
	if !v.open {
		return
	}
	v.open = false
	guigui.RequestRebuild()
}

func (v *layer) shown() bool { return v.open }

func (v *layer) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.top)
	c.SetPassthrough(v, v.passive)
	if v.front {
		v.front = false
		v.top.BringToFrontLayer(c)
	}
	return nil
}

func (v *layer) Layout(c *guigui.Context, _ *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	app, r := c.AppBounds(), v.place
	r = r.Add(image.Pt(min(app.Max.X-r.Max.X, 0), min(app.Max.Y-r.Max.Y, 0)))
	r = r.Add(image.Pt(max(app.Min.X-r.Min.X, 0), max(app.Min.Y-r.Min.Y, 0)))
	l.LayoutWidget(&v.top, r)
}

// A sheet is the surface of a layer. Its bounds are those of the content.
type sheet struct {
	guigui.DefaultWidget
	of      *layer
	content guigui.Widget
}

func (v *sheet) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteBool(v.of.raised)
}

func (v *sheet) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(v.content)
	return nil
}

func (v *sheet) Layout(_ *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	l.LayoutWidget(v.content, b.Bounds())
}

// HandlePointingInput gets a press anywhere in the window, and before the
// widgets under the layer.
func (v *sheet) HandlePointingInput(_ *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	pressed := inpututil.IsMouseButtonJustPressed
	if !pressed(ebiten.MouseButtonLeft) && !pressed(ebiten.MouseButtonRight) && !pressed(ebiten.MouseButtonMiddle) {
		return guigui.HandleInputResult{}
	}
	if at := image.Pt(ebiten.CursorPosition()); at.In(b.Bounds()) || at.In(v.of.keep) {
		return guigui.HandleInputResult{}
	}
	v.of.hide()
	if v.of.closed != nil {
		v.of.closed()
	}
	return guigui.AbortHandlingInputByWidget(v)
}

func (v *sheet) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	u := bw.UnitSize(c)
	surface, radius := theme.paper, 2*u/9
	if v.of.raised {
		surface, radius = theme.raised, 4*u/27
	}
	basicwidgetdraw.DrawRoundedRect(c, dst, b.Bounds(), surface, radius)
	border(c, dst, b.Bounds(), theme.edge, radius, 1)
}
