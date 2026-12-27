package desktop

import (
	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
)

// canvas is the area in the middle.
type canvas struct {
	guigui.DefaultWidget
	note bw.Text
}

func (v *canvas) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.note)
	setNote(&v.note, "Open a configuration to see its panels.")
	v.note.SetHorizontalAlign(bw.HorizontalAlignCenter)
	v.note.SetVerticalAlign(bw.VerticalAlignMiddle)
	return nil
}

func (v *canvas) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	l.LayoutWidget(&v.note, b.Bounds().Inset(bw.UnitSize(c)))
}
