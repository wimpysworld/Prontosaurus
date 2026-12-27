package desktop

import (
	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
)

// navigation is the area on the left.
type navigation struct {
	guigui.DefaultWidget
	heading, note bw.Text
}

func (v *navigation) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.heading)
	a.AddWidget(&v.note)
	setText(&v.heading, "Devices", theme.ink, 1, true)
	setNote(&v.note, "Open a configuration to see its devices.")
	return nil
}

func (v *navigation) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	layoutArea(c, b.Bounds(), l, &v.heading, &v.note)
}
