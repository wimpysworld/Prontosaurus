package desktop

import (
	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

// properties is the area on the right. It shows the selected control above
// the problems in the file.
type properties struct {
	guigui.DefaultWidget
	doc             *document.Document
	shown           document.ID // The control or device that the scroll position belongs to.
	file            document.ID
	heading, detail bw.Text
	checks, list    bw.Text
	details, lists  bw.Panel
	form            form // In the place of detail for a button or a device.
}

// editable reports whether the form is in view.
func (v *properties) editable() bool {
	return !v.doc.Actions().IsZero()
}

func (v *properties) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteUint64(v.doc.Revision)
}

func (v *properties) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.heading)
	a.AddWidget(&v.details)
	setText(&v.heading, "Properties", theme.ink, 1, true)
	v.form.doc, v.form.scroll = v.doc, &v.details
	v.details.SetContent(&v.detail)
	if v.editable() {
		v.details.SetContent(&v.form)
	}
	v.details.SetContentConstraints(bw.PanelContentConstraintsFixedWidth)
	shown := v.doc.Selected()
	if shown.IsZero() {
		shown = v.doc.ShownDevice()
	}
	if v.shown != shown {
		v.shown = shown
		v.details.ForceSetScrollOffset(0, 0)
	}
	switch {
	case v.doc.File().IsZero():
		setNote(&v.detail, "Open a configuration to see the properties of an item.")
		return nil
	case shown.IsZero():
		setNote(&v.detail, v.doc.Traits().SelectHint)
	case !v.editable():
		setNote(&v.detail, "")
		setText(&v.detail, v.doc.Describe(), theme.ink, 1, false)
	}

	a.AddWidget(&v.checks)
	a.AddWidget(&v.lists)
	heading, list := v.doc.Problems()
	setText(&v.checks, heading, theme.ink, 1, true)
	setNote(&v.list, list)
	v.lists.SetContent(&v.list)
	v.lists.SetContentConstraints(bw.PanelContentConstraintsFixedWidth)
	if v.file != v.doc.File() {
		v.file = v.doc.File()
		v.lists.ForceSetScrollOffset(0, 0)
	}
	return nil
}

func (v *properties) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	if v.doc.File().IsZero() {
		layoutArea(c, b.Bounds(), l, &v.heading, &v.details)
		return
	}
	upper, lower := b.Bounds(), b.Bounds()
	upper.Max.Y -= upper.Dy() / 3
	if !v.doc.HasProblems() {
		upper.Max.Y = lower.Max.Y - 3*bw.UnitSize(c)
	}
	lower.Min.Y = upper.Max.Y
	if v.editable() {
		upper = upper.Inset(bw.UnitSize(c))
		heading := upper
		heading.Max.Y = upper.Min.Y + v.heading.Measure(c, guigui.Constraints{}).Y
		l.LayoutWidget(&v.heading, heading)
		upper.Min.Y = heading.Max.Y + bw.UnitSize(c)/2
		// The form keeps room at its sides for the focus rings.
		upper.Min.X -= ringRoom(c)
		upper.Max.X += ringRoom(c)
		l.LayoutWidget(&v.details, upper)
	} else {
		layoutArea(c, upper, l, &v.heading, &v.details)
	}
	layoutArea(c, lower, l, &v.checks, &v.lists)
}
