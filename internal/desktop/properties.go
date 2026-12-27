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
	doc            *document.Document
	shown          document.Part // The part that the scroll position belongs to.
	file           document.ID
	header         paneHeader
	detail         bw.Text
	checks, list   bw.Text
	details, lists bw.Panel
	form           form // In the place of detail for what can change.
}

// editable reports whether the form is in view.
func (v *properties) editable() bool { return v.doc.Editable() }

func (v *properties) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteUint64(v.doc.Revision)
}

func (v *properties) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.header)
	a.AddWidget(&v.details)
	v.header.title = "Properties"
	v.form.doc, v.form.steps.doc, v.form.scroll = v.doc, v.doc, &v.details
	v.details.SetContent(&v.detail)
	if v.editable() {
		v.details.SetContent(&v.form)
	}
	v.details.SetContentConstraints(bw.PanelContentConstraintsFixedWidth)
	shown := v.doc.Part()
	if v.shown != shown {
		v.shown = shown
		v.details.ForceSetScrollOffset(0, 0)
	}
	switch {
	case v.doc.File().IsZero():
		setNote(&v.detail, "Open a configuration to see the properties of an item.")
		return nil
	case len(v.doc.Others) == 0 && shown.Control.IsZero() && v.doc.ShownDevice().IsZero():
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
	u := bw.UnitSize(c)
	upper := v.header.place(c, b.Bounds(), l)
	if v.doc.File().IsZero() {
		l.LayoutWidget(&v.details, upper.Inset(u/2))
		return
	}
	lower := upper
	upper.Max.Y -= b.Bounds().Dy() / 3
	if !v.doc.HasProblems() {
		upper.Max.Y = lower.Max.Y - u - bw.LineHeight(c)
	}
	lower.Min.Y = upper.Max.Y
	upper = upper.Inset(u / 2)
	if v.editable() {
		// The form keeps room at its sides for the focus rings.
		upper.Min.X -= ringRoom(c)
		upper.Max.X += ringRoom(c)
	}
	l.LayoutWidget(&v.details, upper)

	lower = lower.Inset(u / 2)
	checks := lower
	checks.Max.Y = lower.Min.Y + v.checks.Measure(c, guigui.Constraints{}).Y
	l.LayoutWidget(&v.checks, checks)
	lower.Min.Y = min(checks.Max.Y+u/2, lower.Max.Y)
	l.LayoutWidget(&v.lists, lower)
}
