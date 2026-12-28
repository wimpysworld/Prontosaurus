package desktop

import (
	"image"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// tip is a tooltip. Its owner adds it while shown() is true.
type tip struct {
	guigui.DefaultWidget
	layer layer
	body  tipBody

	at    image.Point // Where the pointer rests.
	rest  int         // The ticks that it rests there.
	spent bool        // A press closed the tip until the pointer leaves.
	owner image.Rectangle
}

// over tells the tip in each tick whether the pointer is over its owner.
func (v *tip) over(is bool, text, keys string, owner image.Rectangle) {
	if !is || text == "" {
		v.rest, v.spent = 0, false
		v.layer.hide()
		return
	}
	pressed := inpututil.IsMouseButtonJustPressed
	if pressed(ebiten.MouseButtonLeft) || pressed(ebiten.MouseButtonRight) || pressed(ebiten.MouseButtonMiddle) {
		v.spent = true
		v.layer.hide()
	}
	if v.spent || v.shown() {
		return
	}
	if at := image.Pt(ebiten.CursorPosition()); at != v.at {
		v.at, v.rest = at, 0
	}
	v.rest++
	if v.rest < ebiten.TPS()/2 {
		return
	}
	v.body.set(text, keys)
	v.owner = owner
	v.layer.show(&v.body, owner) // Layout finds the place.
}

func (v *tip) shown() bool { return v.layer.shown() }

func (v *tip) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.layer)
	v.layer.passive, v.layer.raised = true, true
	return nil
}

// Layout puts the tip under its owner, or above it when there is no room.
func (v *tip) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	size, gap := v.body.Measure(c, guigui.Constraints{}), bw.UnitSize(c)/9
	at := image.Pt(v.owner.Min.X, v.owner.Max.Y+gap)
	if at.Y+size.Y > c.AppBounds().Max.Y {
		at.Y = v.owner.Min.Y - gap - size.Y
	}
	v.layer.place = image.Rectangle{Min: at, Max: at.Add(size)}
	l.LayoutWidget(&v.layer, b.Bounds())
}

// tipBody is the text of a tooltip and its key.
type tipBody struct {
	guigui.DefaultWidget
	text, keys bw.Text
}

func (v *tipBody) set(text, keys string) {
	v.text.SetMultiline(true) // First, because a single line drops the line ends.
	setText(&v.text, text, theme.ink, smallText, false)
	setText(&v.keys, keys, theme.ink, smallText, true)
	v.text.SetVerticalAlign(bw.VerticalAlignMiddle)
	v.keys.SetVerticalAlign(bw.VerticalAlignMiddle)
}

func (v *tipBody) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	v.set(v.text.Value(), v.keys.Value()) // The theme can change.
	a.AddWidget(&v.text)
	a.AddWidget(&v.keys)
	return nil
}

func (v *tipBody) Measure(c *guigui.Context, _ guigui.Constraints) image.Point {
	u := bw.UnitSize(c)
	size := v.text.Measure(c, guigui.Constraints{}).Add(image.Pt(2*(8*u/27), 2*u/9))
	if v.keys.Value() != "" {
		size.X += u/3 + v.keys.Measure(c, guigui.Constraints{}).X
	}
	return size
}

func (v *tipBody) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u, r := bw.UnitSize(c), b.Bounds()
	r.Min.X += 8 * u / 27
	r.Max.X -= 8 * u / 27
	text, keys := r, r
	text.Max.X = r.Min.X + v.text.Measure(c, guigui.Constraints{}).X
	keys.Min.X = min(text.Max.X+u/3, r.Max.X)
	l.LayoutWidget(&v.text, text)
	l.LayoutWidget(&v.keys, keys)
}
