package desktop

import (
	"github.com/guigui-gui/guigui"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

// properties is the area on the right. It shows what is selected.
type properties struct {
	guigui.DefaultWidget
	doc    *document.Document
	codes  bool      // The Codes view is in the middle.
	shown  inspected // The selection that the scroll position belongs to.
	header paneHeader
	view   scroller
	form   form
}

// inspected is what the inspector is about.
type inspected struct {
	part    document.Part
	list    int
	several bool
	script  bool // It shows what belongs to the script.
}

func (v *properties) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteUint64(v.doc.Revision)
}

func (v *properties) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.header)
	v.header.title = "Properties"
	if v.form.script != nil {
		v.header.title = "Script"
	} else if v.codes {
		v.header.title = "Infrared code"
	}
	v.form.doc, v.form.steps.doc, v.form.scroll = v.doc, v.doc, &v.view
	v.view.content = &v.form
	a.AddWidget(&v.view)
	shown := inspected{v.doc.Part(), v.doc.List, len(v.doc.Others) > 0, v.form.script != nil}
	if v.doc.IsTimer() { // Both of its lists are in view.
		shown.list = 0
	}
	if v.shown != shown {
		v.shown = shown
		v.view.reset()
		v.form.reset()
	}
	return nil
}

func (v *properties) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	v.view.head = 0
	if v.codes {
		v.view.head = v.form.actionsTop()
	}
	l.LayoutWidget(&v.view, v.header.place(c, b.Bounds(), l))
}
