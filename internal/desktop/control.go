package desktop

import (
	"image"
	"image/color"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// A control is a button that works with the keyboard and takes its colours
// from the palette. Guigui's own button does neither. Its bounds include
// the room for the focus ring.
type control struct {
	guigui.DefaultWidget
	label    bw.Text
	tip      tip
	text     string
	icon     string // An icon before the text.
	hint     string // The tooltip. It also shows for a disabled control.
	keys     string // The key text in the tooltip.
	act      func()
	selected bool
	off      bool // There is nothing to do now.
	flat     bool // No fill and no border until the pointer is over it.
	primary  bool // The main action of its place.
	danger   bool // The action cannot be undone, and can do harm.
	wash     bool // It is on a message bar, where edge is too weak.
	opens    bool // An arrow after the text: the control opens a menu.
	view     bool // A tab of the toolbar: a small icon, and bold text while it is chosen.
	ring     bool // Show the focus.
	strict   bool // A key works only while the control itself has the focus.
	over     bool
}

func (v *control) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteString(v.text)
	k.WriteString(v.icon)
	k.WriteBool(v.selected)
	k.WriteBool(v.off)
	k.WriteBool(v.flat)
	k.WriteBool(v.primary)
	k.WriteBool(v.danger)
	k.WriteBool(v.wash)
	k.WriteBool(v.opens)
	k.WriteBool(v.view)
	k.WriteBool(v.ring)
}

func (v *control) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.label)
	if v.tip.shown() {
		a.AddWidget(&v.tip)
	}
	c.SetPassthrough(&v.label, true)
	setText(&v.label, v.text, v.ink(), 1, v.selected || v.primary || v.danger || v.view && !v.flat)
	v.label.SetHorizontalAlign(bw.HorizontalAlignCenter)
	v.label.SetVerticalAlign(bw.VerticalAlignMiddle)
	return nil
}

func (v *control) ink() color.RGBA {
	switch {
	case v.off:
		return theme.faint
	case v.primary:
		return theme.onTone
	case v.danger:
		return theme.failure.text
	}
	return theme.ink
}

// place centres the icon, the text and the arrow in a box, and returns the
// width that they need with the padding.
func (v *control) place(c *guigui.Context, box image.Rectangle) (icon, text, arrow image.Rectangle, width int) {
	u := bw.UnitSize(c)
	left, right, small := u/2, u/2, 14*u/27
	switch {
	case v.text == "":
		left, right = 0, 0
	case v.flat && v.opens:
		left, right = 8*u/27, 2*u/9
	case v.view:
		left, right = 10*u/27, 10*u/27
	}
	parts := []struct {
		at    *image.Rectangle
		width int
	}{{&icon, 0}, {&text, 0}, {&arrow, 0}}
	if v.icon != "" {
		parts[0].width = 2 * u / 3
		if v.view {
			parts[0].width = small
		}
	}
	if v.text != "" {
		parts[1].width = v.label.Measure(c, guigui.Constraints{}).X
	}
	if v.opens {
		parts[2].width = small
	}
	gap := 0
	for _, p := range parts {
		if p.width > 0 {
			width += gap + p.width
			gap = 2 * u / 9
		}
	}
	width += left + right
	x := box.Min.X + left + (box.Dx()-width)/2
	for _, p := range parts {
		if p.width > 0 {
			*p.at = image.Rect(x, box.Min.Y, x+p.width, box.Max.Y)
			x = p.at.Max.X + gap
		}
	}
	return icon, text.Intersect(box), arrow, max(width, u)
}

func (v *control) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	_, text, _, _ := v.place(c, v.box(c, b))
	l.LayoutWidget(&v.label, text)
	l.LayoutWidget(&v.tip, b.Bounds())
}

func (v *control) Measure(c *guigui.Context, _ guigui.Constraints) image.Point {
	u, room := bw.UnitSize(c), 2*ringRoom(c)
	_, _, _, width := v.place(c, image.Rectangle{})
	width += room
	if v.icon == "" && !v.flat && !v.wash {
		width = max(width, 4*u) // Controls in a row have the same width.
	}
	return image.Pt(width, u+room)
}

func ringRoom(c *guigui.Context) int { return bw.UnitSize(c) / 9 }

// box returns the bounds without the room for the focus ring.
func (v *control) box(c *guigui.Context, b *guigui.WidgetBounds) image.Rectangle {
	return b.Bounds().Inset(ringRoom(c))
}

// isOver leaves out the room for the ring, which two tools can share.
func (v *control) isOver(c *guigui.Context, b *guigui.WidgetBounds) bool {
	return b.IsHitAtCursor() && image.Pt(ebiten.CursorPosition()).In(v.box(c, b))
}

func (v *control) Tick(c *guigui.Context, b *guigui.WidgetBounds) error {
	over := v.isOver(c, b)
	if over != v.over {
		v.over = over
		guigui.RequestRedraw(v)
	}
	v.tip.over(over, v.hint, v.keys, v.box(c, b))
	return nil
}

func (v *control) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	if !v.isOver(c, b) || !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		return guigui.HandleInputResult{}
	}
	c.SetFocused(v, true)
	if !v.off { // The focus can commit an entry, and act must not undo it.
		v.act()
	}
	return guigui.HandleInputByWidget(v)
}

func (v *control) HandleButtonInput(c *guigui.Context, _ *guigui.WidgetBounds) guigui.HandleInputResult {
	if v.strict && !c.IsFocused(v) {
		return guigui.HandleInputResult{}
	}
	if !inpututil.IsKeyJustPressed(ebiten.KeyEnter) && !inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter) && !inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		return guigui.HandleInputResult{}
	}
	if !v.off {
		v.act()
	}
	return guigui.HandleInputByWidget(v) // Enter must not run a command of the window.
}

func (v *control) CursorShape(c *guigui.Context, b *guigui.WidgetBounds) (ebiten.CursorShapeType, bool) {
	return ebiten.CursorShapePointer, !v.off && v.isOver(c, b)
}

func (v *control) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	r, radius := v.box(c, b), 2*bw.UnitSize(c)/9
	var none color.RGBA
	surface, edge := theme.raised, theme.edge
	if v.flat {
		surface, edge = none, none
	}
	switch {
	case v.off && v.flat:
	case v.off:
		surface, edge = none, theme.line
	case v.selected:
		surface, edge = theme.selection.wash, theme.selection.fill
	case v.primary:
		surface, edge = theme.accent.text, theme.accent.text
	case v.over:
		surface = theme.hover
	}
	if v.danger && !v.off {
		edge = theme.failure.text
	}
	if v.wash && !v.flat && !v.off {
		edge = theme.ink
	}
	if surface != none {
		basicwidgetdraw.DrawRoundedRect(c, dst, r, surface, radius)
	}
	if edge != none {
		border(c, dst, r, edge, radius, 1)
	}
	icon, _, arrow, _ := v.place(c, r)
	drawIconIn(c, dst, v.icon, icon, v.ink())
	if v.opens {
		drawIconIn(c, dst, "chevd", arrow, v.ink())
	}
	if v.ring && c.IsFocused(v) {
		border(c, dst, b.Bounds(), theme.selection.fill, radius+ringRoom(c), 2)
	}
}

// drawIconIn draws an icon as wide as a box, in the middle of its height.
func drawIconIn(c *guigui.Context, dst *ebiten.Image, name string, box image.Rectangle, clr color.Color) {
	drawIcon(c, dst, name, image.Pt(box.Min.X, box.Min.Y+(box.Dy()-box.Dx())/2), box.Dx(), clr)
}
