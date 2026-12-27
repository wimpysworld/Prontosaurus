package desktop

import (
	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

// properties is the area on the right. It shows what is selected.
type properties struct {
	guigui.DefaultWidget
	doc     *document.Document
	shown   document.Part // The part that the scroll position belongs to.
	header  paneHeader
	detail  bw.Text
	details bw.Panel
	form    form // In the place of detail for what can change.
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
	case len(v.doc.Others) == 0 && shown.Control.IsZero() && v.doc.ShownDevice().IsZero():
		setNote(&v.detail, v.doc.Traits().SelectHint)
	case !v.editable():
		setNote(&v.detail, "")
		setText(&v.detail, v.doc.Describe(), theme.ink, 1, false)
	}
	return nil
}

func (v *properties) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u := bw.UnitSize(c)
	upper := v.header.place(c, b.Bounds(), l)
	upper = upper.Inset(u / 2)
	if v.editable() {
		// The form keeps room at its sides for the focus rings.
		upper.Min.X -= ringRoom(c)
		upper.Max.X += ringRoom(c)
	}
	l.LayoutWidget(&v.details, upper)
}
