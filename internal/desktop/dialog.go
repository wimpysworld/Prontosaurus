package desktop

import (
	"image"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/ebiten/v2"
)

// modal shows a dialog above the window and stops all pointer input behind it.
// The content stops the keys, because it has the focus.
type modal struct {
	guigui.DefaultWidget
	top   guigui.LayerWidget[*backdrop]
	open  bool
	front bool // The next Build brings it above the other layers.
}

// set gives the dialog its content, and opens or closes it. The window calls
// it in Build.
func (v *modal) set(content guigui.Widget, open bool) {
	v.top.Widget().content = content
	v.front = v.front || open && !v.open
	v.open = open
}

func (v *modal) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	if !v.open {
		return nil
	}
	a.AddWidget(&v.top)
	if v.front {
		v.front = false
		v.top.BringToFrontLayer(c)
	}
	return nil
}

func (v *modal) Layout(c *guigui.Context, _ *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	l.LayoutWidget(&v.top, c.AppBounds())
}

// A backdrop covers the window and holds the content of a modal.
type backdrop struct {
	guigui.DefaultWidget
	content guigui.Widget
}

func (v *backdrop) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteWidget(v.content)
}

func (v *backdrop) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(v.content)
	return nil
}

// box centres the content in the window. Content that is too large gets less
// than it asks for, and must scroll.
func (v *backdrop) box(c *guigui.Context) image.Rectangle {
	app := c.AppBounds()
	size, room := v.content.Measure(c, guigui.Constraints{}), 2*(20*bw.UnitSize(c)/27)
	size.X, size.Y = min(size.X, app.Dx()-room), min(size.Y, app.Dy()-room)
	at := app.Min.Add(app.Size().Sub(size).Div(2))
	return image.Rectangle{Min: at, Max: at.Add(size)}
}

func (v *backdrop) Layout(c *guigui.Context, _ *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	l.LayoutWidget(v.content, v.box(c))
}

// HandlePointingInput gets what the content leaves.
func (v *backdrop) HandlePointingInput(*guigui.Context, *guigui.WidgetBounds) guigui.HandleInputResult {
	return guigui.AbortHandlingInputByWidget(v)
}

func (v *backdrop) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	fillRect(dst, b.Bounds(), theme.scrim)
	r, radius := v.box(c), bw.UnitSize(c)/3
	basicwidgetdraw.DrawRoundedRect(c, dst, r, theme.chrome, radius)
	border(c, dst, r, theme.edge, radius, 1)
}
