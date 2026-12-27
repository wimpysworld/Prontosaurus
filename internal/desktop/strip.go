package desktop

import (
	"image"
	"strconv"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// strip holds the tools of the canvas, above it.
type strip struct {
	guigui.DefaultWidget
	actions *actions
	ring    bool
	zoom    int

	tools [len(stripTools)]control
	level bw.Text
	rule  image.Rectangle
}

// The tools in their order. The zoom level is before stripIn.
var stripTools = [...]struct {
	id         commandID
	icon, text string
}{
	{cmdRemoteOutline, "device", ""},
	{cmdGrid, "grid", ""},
	{cmdSnap, "snap", ""},
	{cmdBorders, "borders", ""},
	{cmdPressedImages, "", "Pressed"},
	{cmdZoomOut, "minus", ""},
	{cmdZoomIn, "plus", ""},
	{cmdZoomFit, "fit", ""},
}

const (
	stripPressed = 4
	stripOut     = 5 // The first tool at the right.
	stripIn      = 6
)

func (v *strip) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	for i, t := range stripTools {
		w, s := &v.tools[i], v.actions.state(c, t.id)
		a.AddWidget(w)
		w.icon, w.text, w.flat, w.ring = t.icon, t.text, true, v.ring
		w.off, w.selected = s.off, s.checked
		w.hint, w.keys = commands[t.id].text, keyText(c, t.id)
		w.act = func() { v.actions.run(c, t.id) }
	}
	a.AddWidget(&v.level)
	setText(&v.level, zoomText(v.zoom), theme.ink, 0.875, false)
	v.level.SetHorizontalAlign(bw.HorizontalAlignCenter)
	v.level.SetVerticalAlign(bw.VerticalAlignMiddle)
	return nil
}

func zoomText(zoom int) string { return strconv.Itoa(100*zoom) + "%" }

// stops returns the tools in the order that Tab visits them. A disabled one is
// there too, because a zoom tool at its limit must keep the focus.
func (v *strip) stops() []guigui.Widget {
	var stops []guigui.Widget
	for i := range v.tools {
		stops = append(stops, &v.tools[i])
	}
	return stops
}

func (v *strip) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u, room, r := bw.UnitSize(c), ringRoom(c), b.Bounds()
	gap, level := u/9, 44*u/27
	// Two tools share the room for their rings.
	put := func(i, x int) int {
		size := v.tools[i].Measure(c, guigui.Constraints{})
		at := image.Pt(x-room, r.Min.Y+(r.Dy()-size.Y)/2)
		l.LayoutWidget(&v.tools[i], image.Rectangle{Min: at, Max: at.Add(size)})
		return at.X + size.X - room + gap
	}
	x := r.Min.X + u/3
	for i := range stripOut {
		if i == stripPressed {
			x += 2 * u / 9
			top := r.Min.Y + (r.Dy()-19*u/27)/2
			v.rule = image.Rect(x, top, x+lineWidth(c), top+19*u/27)
			x = v.rule.Max.X + 2*u/9 + gap
		}
		x = put(i, x)
	}
	x = r.Max.X - u/3 - level - gap
	for i := stripOut; i < len(v.tools); i++ {
		x -= v.tools[i].Measure(c, guigui.Constraints{}).X - 2*room + gap
	}
	x += gap
	for i := stripOut; i < len(v.tools); i++ {
		if i == stripIn {
			l.LayoutWidget(&v.level, image.Rect(x, r.Min.Y, x+level, r.Max.Y))
			x += level + gap
		}
		x = put(i, x)
	}
}

func (v *strip) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	fill := func(r image.Rectangle) {
		vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), theme.line, false)
	}
	dst.Fill(theme.chrome)
	bottom := b.Bounds()
	bottom.Min.Y = bottom.Max.Y - lineWidth(c)
	fill(bottom)
	fill(v.rule)
}
