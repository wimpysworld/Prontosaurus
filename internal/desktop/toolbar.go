package desktop

import (
	"image"
	"slices"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// toolbar holds the tools under the menu bar. The window draws its surface.
type toolbar struct {
	guigui.DefaultWidget
	actions *actions
	ring    bool
	create  func(anchor image.Rectangle) // The New tool asks for its menu of models.
	add     func(anchor image.Rectangle) // The Add tool asks for its menu.

	tools [len(toolbarTools)]control
	boxes [len(toolbarTools)]image.Rectangle // The anchors of the menus.
	rules [4]image.Rectangle
	short bool // The window has no room for the tools that space controls.
}

// The tools in their order. Add stands for all of addMenu, so its command is
// only the first one.
var toolbarTools = [...]struct {
	id   commandID
	icon string
}{
	{cmdNew, "new"},
	{cmdOpen, "open"},
	{cmdSave, "save"},
	{cmdUndo, "undo"},
	{cmdRedo, "redo"},
	{cmdAddDevice, "plus"},
	{cmdAlignLeft, "alignl"},
	{cmdAlignCentre, "alignc"},
	{cmdAlignRight, "alignr"},
	{cmdAlignTop, "alignt"},
	{cmdAlignMiddle, "alignm"},
	{cmdAlignBottom, "alignb"},
	{cmdSpaceAcross, "spaceh"},
	{cmdSpaceDown, "spacev"},
	{cmdFront, "front"},
	{cmdBack, "back"},
	{cmdPreview, "play"},
}

const (
	toolNew     = 0
	toolUndo    = 3
	toolAdd     = 5
	toolAlign   = 6
	toolSpace   = 12
	toolFront   = 14
	toolPreview = 16 // At the right.
)

func (v *toolbar) hides(i int) bool { return v.short && i >= toolSpace && i < toolFront }

func (v *toolbar) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	off := func(id commandID) bool { return v.actions.state(c, id).off }
	v.short = c.AppBounds().Dx() < 1000*bw.UnitSize(c)/27
	for i, t := range toolbarTools {
		w := &v.tools[i]
		if v.hides(i) {
			continue
		}
		a.AddWidget(w)
		w.icon, w.flat, w.ring = t.icon, true, v.ring
		if i == toolAdd {
			w.text, w.opens = "Add", true
			w.off = !slices.ContainsFunc(addMenu, func(e menuEntry) bool { return !off(e.id) })
			w.act, w.hint = func() { v.add(v.boxes[i]) }, ""
			if w.off {
				w.hint, _ = v.actions.state(c, t.id).hint(c, t.id)
			}
			continue
		}
		s := v.actions.state(c, t.id)
		w.off, w.selected = s.off, s.checked
		w.hint, w.keys = s.hint(c, t.id)
		w.act = func() { v.actions.run(c, t.id) }
		if i == toolNew {
			w.act = func() { v.create(v.boxes[i]) }
		}
		if i == toolPreview {
			w.text = "Preview"
		}
	}
	return nil
}

// stops returns the tools in the order that Tab visits them, without the
// disabled ones.
func (v *toolbar) stops() []guigui.Widget {
	var stops []guigui.Widget
	for i := range v.tools {
		if !v.tools[i].off && !v.hides(i) {
			stops = append(stops, &v.tools[i])
		}
	}
	return stops
}

func (v *toolbar) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u, room, line := bw.UnitSize(c), ringRoom(c), max(1, int(c.Scale()))
	r := b.Bounds()
	x, gap := r.Min.X+u/3, u/9
	rules := v.rules[:0]
	for i := range v.tools {
		if v.hides(i) {
			continue
		}
		if i == toolUndo || i == toolAdd || i == toolAlign || i == toolFront {
			x += 2 * u / 9
			top := r.Min.Y + (r.Dy()-19*u/27)/2
			rules = append(rules, image.Rect(x, top, x+line, top+19*u/27))
			x += line + 2*u/9 + gap
		}
		size := v.tools[i].Measure(c, guigui.Constraints{})
		if i == toolPreview {
			x = r.Max.X - u/3 - size.X + 2*room
		}
		at := image.Pt(x-room, r.Min.Y+(r.Dy()-size.Y)/2)
		bounds := image.Rectangle{Min: at, Max: at.Add(size)}
		l.LayoutWidget(&v.tools[i], bounds)
		v.boxes[i] = bounds.Inset(room)
		x = v.boxes[i].Max.X + gap
	}
}

func (v *toolbar) Draw(_ *guigui.Context, _ *guigui.WidgetBounds, dst *ebiten.Image) {
	for _, r := range v.rules {
		vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), theme.line, false)
	}
}
