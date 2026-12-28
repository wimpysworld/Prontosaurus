package desktop

import (
	"image"
	"image/color"
	"slices"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// A notice is a message about the whole file.
type notice struct {
	level       int    // 0 for information, 1 for a warning, 2 for an error, 3 for the preview.
	title, text string // What happened. Why, and what the person can do.
	detail      string // Empty hides "Show detail".
	button      string // The action, for example "Save As…", or empty.
	act         func()
	stays       bool // No close tool: the read-only message and the preview.
}

// banner shows a notice. It lies over the canvas, so that nothing moves.
type banner struct {
	guigui.DefaultWidget
	notice notice
	close  func()
	ring   bool

	body, detail       bw.Text
	action, more, shut control
	open               bool      // The detail is in view.
	from               [3]string // The texts that open belongs to.
}

func (v *banner) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	n := &v.notice
	k.WriteInt(n.level)
	for _, text := range []string{n.title, n.text, n.detail, n.button} {
		k.WriteString(text)
	}
	k.WriteBool(n.stays)
	k.WriteBool(v.open)
	k.WriteBool(v.ring)
}

func (v *banner) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	n := &v.notice
	if from := [3]string{n.title, n.text, n.detail}; from != v.from {
		v.from, v.open = from, false
	}
	a.AddWidget(&v.body)
	setNote(&v.body, "")
	setLead(&v.body, n.title, " "+n.text, theme.ink, theme.ink)
	if v.open {
		a.AddWidget(&v.detail)
	}
	setNote(&v.detail, "")
	setText(&v.detail, n.detail, theme.ink, 0.875, false)

	v.action.text, v.action.act = n.button, n.act
	v.more.text, v.more.act = "Show detail", func() { v.open = !v.open }
	if v.open {
		v.more.text = "Hide detail"
	}
	v.shut.icon, v.shut.flat, v.shut.hint, v.shut.act = "x", true, "Close", v.close
	for _, w := range v.controls() {
		a.AddWidget(w)
		w.wash, w.ring = true, v.ring
	}
	return nil
}

func (v *banner) controls() []*control {
	var controls []*control
	if v.notice.button != "" {
		controls = append(controls, &v.action)
	}
	if v.notice.detail != "" {
		controls = append(controls, &v.more)
	}
	if !v.notice.stays {
		controls = append(controls, &v.shut)
	}
	return controls
}

// stops returns the widgets in the order that Tab visits them.
func (v *banner) stops() []guigui.Widget {
	var stops []guigui.Widget
	for _, w := range v.controls() {
		stops = append(stops, w)
	}
	return stops
}

// place gives put the bounds of each widget from the corner of the bar. It
// returns the bounds of the icon, and the height of the bar without and with the
// detail.
func (v *banner) place(c *guigui.Context, width int, put func(w guigui.Widget, r image.Rectangle)) (icon image.Rectangle, closed, height int) {
	u, room := bw.UnitSize(c), ringRoom(c)
	left, right := u/9+10*u/27, width-u/2
	size := 2 * u / 3
	icon = image.Rect(left, 0, left+size, 0)
	left += size + u/3

	beside, under := v.controls(), []*control(nil)
	if width < 20*u { // The text needs the width.
		under = slices.DeleteFunc(slices.Clone(beside), func(w *control) bool { return w == &v.shut })
		beside = slices.DeleteFunc(beside, func(w *control) bool { return w != &v.shut })
	}
	end := right
	for _, w := range beside {
		right -= w.Measure(c, guigui.Constraints{}).X - 2*room + u/3
	}
	body := v.body.Measure(c, guigui.FixedWidthConstraints(right-left)).Y
	closed = max(3*u/2, body+4*u/9)
	put(&v.body, image.Rect(left, (closed-body)/2, right, (closed+body)/2))
	icon.Max.Y = closed
	row := func(controls []*control, x, y int) {
		for _, w := range controls {
			size := w.Measure(c, guigui.Constraints{})
			put(w, image.Rect(x-room, y, x-room+size.X, y+size.Y))
			x += size.X - 2*room + u/3
		}
	}
	row(beside, right+u/3, (closed-u)/2-room)
	if len(under) > 0 {
		row(under, left, closed-room)
		closed += u + 2*u/9
	}
	height = closed
	if v.open {
		detail := v.detail.Measure(c, guigui.FixedWidthConstraints(end-left)).Y
		put(&v.detail, image.Rect(left, height, end, height+detail))
		height += detail + 2*u/9
	}
	return icon, closed, height
}

// heights returns the height at a width without and with the detail: 40 px, or
// more when the text wraps.
func (v *banner) heights(c *guigui.Context, width int) (closed, height int) {
	_, closed, height = v.place(c, width, func(guigui.Widget, image.Rectangle) {})
	return closed, height
}

func (v *banner) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	v.place(c, b.Bounds().Dx(), func(w guigui.Widget, r image.Rectangle) { l.LayoutWidget(w, r.Add(b.Bounds().Min)) })
}

// HandlePointingInput keeps the presses and the wheel from the canvas. A drag
// there can still pass under the bar.
func (v *banner) HandlePointingInput(_ *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	pressed := inpututil.IsMouseButtonJustPressed
	dx, dy := ebiten.ScrollDelta()
	if !b.IsHitAtCursor() || dx == 0 && dy == 0 && !pressed(ebiten.MouseButtonLeft) && !pressed(ebiten.MouseButtonRight) {
		return guigui.HandleInputResult{}
	}
	return guigui.HandleInputByWidget(v)
}

func (v *banner) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	r := b.Bounds()
	name, t := severity(v.notice.level)
	fillRect(dst, r, t.wash)
	edge := r
	edge.Max.X = r.Min.X + bw.UnitSize(c)/9
	fillRect(dst, edge, t.fill)
	bottom := r
	bottom.Min.Y = r.Max.Y - lineWidth(c)
	fillRect(dst, bottom, theme.edge) // A panel can have the colour of the wash.
	icon, _, _ := v.place(c, r.Dx(), func(guigui.Widget, image.Rectangle) {})
	drawIconIn(c, dst, name, icon.Add(r.Min), t.fill)
}

// severity returns the icon and the colours of a level of a notice.
func severity(level int) (icon string, t tone) {
	switch level {
	case 1:
		return "warn", theme.warning
	case 2:
		return "error", theme.failure
	case 3:
		return "play", theme.mode
	}
	return "lock", theme.selection // Only the read-only message uses it.
}

// setLead shows a text that starts with bold words.
func setLead(t *bw.Text, lead, rest string, leadColor, restColor color.Color) {
	setText(t, lead+rest, restColor, 1, false)
	var styles bw.TextStyles
	styles.SetWeightInRange(0, len(lead), text.WeightBold)
	styles.SetColorInRange(0, len(lead), leadColor)
	t.SetOverrideStyles(&styles, false)
}

func fillRect(dst *ebiten.Image, r image.Rectangle, clr color.Color) {
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), clr, false)
}
