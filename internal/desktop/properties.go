package desktop

import (
	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
)

// properties is the area on the right.
type properties struct {
	guigui.DefaultWidget
	heading, note bw.Text
}

func (v *properties) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.heading)
	a.AddWidget(&v.note)
	setText(&v.heading, "Properties", theme.ink, 1, true)
	setNote(&v.note, "Open a configuration to see the properties of an item.")
	return nil
}

func (v *properties) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	layoutArea(c, b.Bounds(), l, &v.heading, &v.note)
}
