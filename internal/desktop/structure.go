package desktop

import (
	"image"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

// structure is the left pane: a filter above the tree.
type structure struct {
	guigui.DefaultWidget
	doc    *document.Document
	filter entry
	tree   tree
}

func (v *structure) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	if !v.doc.File().IsZero() {
		a.AddWidget(&v.filter)
	}
	v.filter.hint, v.filter.icon = "Filter by name", "search"
	v.filter.SetVerticalAlign(bw.VerticalAlignMiddle)
	v.filter.OnValueChanged(func(_ *guigui.Context, text string, _ bool) { v.search(text) })
	v.filter.OnHandleButtonInput(func(*guigui.Context, *guigui.WidgetBounds) guigui.HandleInputResult {
		return guigui.HandleInputResult{}
	})
	a.AddWidget(&v.tree)
	v.tree.doc = v.doc
	v.tree.clear = func() {
		v.filter.view.text.ForceSetValue("")
		v.search("")
		c.SetFocused(&v.filter, true) // The button goes away.
	}
	return nil
}

func (v *structure) search(text string) {
	if text == v.tree.filter {
		return
	}
	v.tree.filter = text
	if text == "" {
		v.tree.reveal()
	}
}

// stops returns the widgets in the order that Tab visits them.
func (v *structure) stops() []guigui.Widget {
	switch {
	case v.doc.File().IsZero():
		return nil
	case len(v.tree.nodes) == 0:
		return []guigui.Widget{&v.filter, &v.tree.reset}
	case v.tree.renames:
		return []guigui.Widget{&v.filter, &v.tree.name.input}
	}
	return []guigui.Widget{&v.filter, &v.tree}
}

func (v *structure) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u := bw.UnitSize(c)
	r := b.Bounds()
	if !v.doc.File().IsZero() {
		at := image.Pt(r.Min.X+u/3, r.Min.Y+2*u/9)
		l.LayoutWidget(&v.filter, image.Rect(at.X, at.Y, r.Max.X-u/3, at.Y+u))
		r.Min.Y = at.Y + u + 2*u/9
	}
	l.LayoutWidget(&v.tree, r)
}

// paneTabs chooses what the left pane shows. It is in place of a title.
type paneTabs struct {
	guigui.DefaultWidget
	actions *actions
	chosen  commandID
	ring    bool
	narrow  bool // There is no room for the icons.
	tabs    [len(paneChoices)]control
}

var paneChoices = [...]struct {
	id         commandID
	text, icon string
}{{cmdStructurePane, "Structure", "tree"}, {cmdGallery, "Gallery", "gallery"}}

func (v *paneTabs) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) { k.WriteBool(v.narrow) }

func (v *paneTabs) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	for i, t := range paneChoices {
		w, s, chosen := &v.tabs[i], v.actions.state(c, t.id), t.id == v.chosen
		a.AddWidget(w)
		w.text, w.icon, w.ring = t.text, t.icon, v.ring
		if v.narrow {
			w.icon = ""
		}
		w.flat, w.off = !chosen, s.off && !chosen
		w.hint, w.keys = s.hint(c, t.id)
		w.act = func() {
			if !chosen { // The command would hide the pane.
				v.actions.run(c, t.id)
			}
		}
	}
	return nil
}

func (v *paneTabs) stops() []guigui.Widget { return []guigui.Widget{&v.tabs[0], &v.tabs[1]} }

// box returns the space for the tabs, without the line under them.
func (v *paneTabs) box(c *guigui.Context, b *guigui.WidgetBounds) image.Rectangle {
	u, r := bw.UnitSize(c), b.Bounds()
	top := r.Min.Y + (r.Dy()-lineWidth(c)-u)/2
	return image.Rect(r.Min.X+u/3, top, r.Max.X-u/3, top+u)
}

func (v *paneTabs) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	gap := 2 * bw.UnitSize(c) / 27
	r := v.box(c, b).Inset(gap)
	v.narrow = r.Dx() < 200*bw.UnitSize(c)/27
	left, right := r, r
	left.Max.X = r.Min.X + (r.Dx()-gap)/2
	right.Min.X = left.Max.X + gap
	l.LayoutWidget(&v.tabs[0], left.Inset(-ringRoom(c)))
	l.LayoutWidget(&v.tabs[1], right.Inset(-ringRoom(c)))
}

func (v *paneTabs) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	basicwidgetdraw.DrawRoundedRect(c, dst, v.box(c, b), theme.bar, 2*bw.UnitSize(c)/9)
	line := b.Bounds()
	line.Min.Y = line.Max.Y - lineWidth(c)
	fillRect(dst, line, theme.line)
}

// paneHeader is the title of a side pane, with a line under it.
type paneHeader struct {
	guigui.DefaultWidget
	title string
	text  bw.Text
}

func (v *paneHeader) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.text)
	setText(&v.text, v.title, theme.ink, 1, true)
	v.text.SetVerticalAlign(bw.VerticalAlignMiddle)
	return nil
}

func (v *paneHeader) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	r := b.Bounds()
	r.Min.X += bw.UnitSize(c) / 3
	l.LayoutWidget(&v.text, r)
}

// place puts the header at the top of a pane, and returns the rest.
func (v *paneHeader) place(c *guigui.Context, pane image.Rectangle, l *guigui.ChildLayouter) image.Rectangle {
	header := pane
	header.Max.Y = header.Min.Y + 11*bw.UnitSize(c)/9
	l.LayoutWidget(v, header)
	pane.Min.Y = header.Max.Y
	return pane
}

func (v *paneHeader) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	r, line := b.Bounds(), max(1, int(c.Scale()))
	vector.FillRect(dst, float32(r.Min.X), float32(r.Max.Y-line), float32(r.Dx()), float32(line), theme.line, false)
}
