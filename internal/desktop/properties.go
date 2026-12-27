package desktop

import (
	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// properties is the area on the right. It shows the selected control above
// the problems in the file.
type properties struct {
	guigui.DefaultWidget
	doc             *document
	revision        uint64 // The revision that the scroll position belongs to.
	file            *ccf.File
	heading, detail bw.Text
	checks, list    bw.Text
	details, lists  bw.Panel
}

func (v *properties) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteUint64(v.doc.revision)
}

func (v *properties) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.heading)
	a.AddWidget(&v.details)
	setText(&v.heading, "Properties", theme.ink, 1, true)
	v.details.SetContent(&v.detail)
	v.details.SetContentConstraints(bw.PanelContentConstraintsFixedWidth)
	if v.revision != v.doc.revision {
		v.revision = v.doc.revision
		v.details.ForceSetScrollOffset(0, 0)
	}
	switch {
	case v.doc.file == nil:
		setNote(&v.detail, "Open a configuration to see the properties of an item.")
		return nil
	case v.doc.control < 0:
		setNote(&v.detail, "Select a frame or a button on the panel to see its properties.")
	default:
		setNote(&v.detail, "")
		setText(&v.detail, v.doc.describe(), theme.ink, 1, false)
	}

	a.AddWidget(&v.checks)
	a.AddWidget(&v.lists)
	heading, list := v.doc.problems()
	setText(&v.checks, heading, theme.ink, 1, true)
	setNote(&v.list, list)
	v.lists.SetContent(&v.list)
	v.lists.SetContentConstraints(bw.PanelContentConstraintsFixedWidth)
	if v.file != v.doc.file {
		v.file = v.doc.file
		v.lists.ForceSetScrollOffset(0, 0)
	}
	return nil
}

func (v *properties) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	if v.doc.file == nil {
		layoutArea(c, b.Bounds(), l, &v.heading, &v.details)
		return
	}
	upper, lower := b.Bounds(), b.Bounds()
	upper.Max.Y -= upper.Dy() / 3
	if len(v.doc.diagnostics) == 0 {
		upper.Max.Y = lower.Max.Y - 3*bw.UnitSize(c)
	}
	lower.Min.Y = upper.Max.Y
	layoutArea(c, upper, l, &v.heading, &v.details)
	layoutArea(c, lower, l, &v.checks, &v.lists)
}
