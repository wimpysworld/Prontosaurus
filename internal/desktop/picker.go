package desktop

import (
	"cmp"
	"image"
	"image/color"
	"slices"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// A picker chooses one of many names from a list that opens over the window.
// Guigui's Select does not open with the keyboard or take the colours of the
// palette. The bounds include the room for the focus ring. The label is not a
// part of it.
type picker struct {
	guigui.DefaultWidget
	value bw.Text
	menu  menu
	grid  grid // Opens in place of the menu when it has a palette.

	names   []string
	current int         // An index in names, or -1.
	other   string      // The value when current is -1. Empty when there is none.
	mark    color.Color // A square before the value, or nil.
	pick    func(i int)
	filters bool // The list can be long, so it has a filter.
	ring    bool
	over    bool
}

func (v *picker) set(names []string, current int, pick func(i int)) {
	if v.shown() && !slices.Equal(v.names, names) {
		v.grid.top.hide()
		v.menu.left = true // Another file came, so the lines are wrong.
	}
	v.names, v.current, v.pick = names, current, pick
}

// shown reports whether the list is open.
func (v *picker) shown() bool { return v.menu.shown() || v.grid.top.shown() }

// hide closes the list and leaves the focus alone.
func (v *picker) hide() {
	v.menu.hide()
	v.grid.top.hide()
}

func (v *picker) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteBool(v.ring)
	k.WriteInt(v.current)
	k.WriteBool(len(v.names) == 0)
	if v.mark != nil {
		r, g, b, _ := v.mark.RGBA()
		k.WriteUint64(uint64(r)<<32 | uint64(g)<<16 | uint64(b))
	}
}

func (v *picker) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.value)
	c.SetPassthrough(&v.value, true)
	switch {
	case v.current >= 0:
		setText(&v.value, v.names[v.current], theme.ink, 1, false)
	case len(v.names) == 0:
		setText(&v.value, "None to choose", theme.faint, 1, false)
	default:
		setText(&v.value, cmp.Or(v.other, "Choose"), theme.ink, 1, false)
	}
	v.value.SetEllipsisString("…")
	v.value.SetVerticalAlign(bw.VerticalAlignMiddle)
	a.AddWidget(&v.menu)
	v.menu.back, v.grid.of = v, v
	if v.grid.top.shown() {
		a.AddWidget(&v.grid.top)
	}
	return nil
}

func (v *picker) open(c *guigui.Context, b *guigui.WidgetBounds) {
	if len(v.names) == 0 {
		return
	}
	if v.grid.palette != nil {
		v.grid.show()
		return
	}
	items := make([]menuItem, len(v.names))
	for i, name := range v.names {
		items[i] = menuItem{text: name, checked: i == v.current, act: func() {
			if i != v.current {
				v.pick(i)
			}
		}}
	}
	show := v.menu.show
	if v.filters {
		show = v.menu.showFiltered
	}
	show(items, v.anchor(c, b))
	v.menu.at, v.menu.follow = max(0, v.current), true
}

// box returns the space for the value.
func (v *picker) box(c *guigui.Context, b *guigui.WidgetBounds) image.Rectangle {
	return b.Bounds().Inset(ringRoom(c))
}

// square returns the place of the mark in the box.
func (v *picker) square(c *guigui.Context, box image.Rectangle) image.Rectangle {
	size := 2 * bw.UnitSize(c) / 3
	at := box.Min.Add(image.Pt(box.Dy()-size, box.Dy()-size).Div(2))
	return image.Rectangle{Min: at, Max: at.Add(image.Pt(size, size))}
}

// anchor returns the box with the gap between it and the list.
func (v *picker) anchor(c *guigui.Context, b *guigui.WidgetBounds) image.Rectangle {
	r, gap := v.box(c, b), 4*bw.UnitSize(c)/27
	r.Min.Y -= gap
	r.Max.Y += gap
	return r
}

func (v *picker) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u, box := bw.UnitSize(c), v.box(c, b)
	value := box
	value.Min.X += u / 3
	if v.mark != nil {
		value.Min.X = v.square(c, box).Max.X + 2*u/9
	}
	value.Max.X -= u
	l.LayoutWidget(&v.value, value)

	v.grid.top.place = v.grid.place(c, v.anchor(c, b))
	l.LayoutWidget(&v.grid.top, box)
	l.LayoutWidget(&v.menu, box)
	// The list stays with the box when the form scrolls.
	if at := v.anchor(c, b); v.menu.shown() && v.menu.anchor != at {
		v.menu.anchor = at
		guigui.RequestRebuild()
	}
}

func (v *picker) Measure(c *guigui.Context, _ guigui.Constraints) image.Point {
	u := bw.UnitSize(c)
	return image.Pt(6*u, u+2*ringRoom(c))
}

func (v *picker) Tick(c *guigui.Context, b *guigui.WidgetBounds) error {
	if over := v.isOver(c, b); over != v.over {
		v.over = over
		guigui.RequestRedraw(v)
	}
	return nil
}

func (v *picker) isOver(c *guigui.Context, b *guigui.WidgetBounds) bool {
	return b.IsHitAtCursor() && image.Pt(ebiten.CursorPosition()).In(v.box(c, b))
}

func (v *picker) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	if !v.isOver(c, b) || !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		return guigui.HandleInputResult{}
	}
	c.SetFocused(v, true)
	v.open(c, b)
	return guigui.HandleInputByWidget(v)
}

func (v *picker) HandleButtonInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	if !inpututil.IsKeyJustPressed(ebiten.KeyEnter) && !inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter) && !inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		return guigui.HandleInputResult{}
	}
	v.open(c, b)
	return guigui.HandleInputByWidget(v)
}

func (v *picker) CursorShape(c *guigui.Context, b *guigui.WidgetBounds) (ebiten.CursorShapeType, bool) {
	return ebiten.CursorShapePointer, len(v.names) > 0 && v.isOver(c, b)
}

func (v *picker) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	u, r := bw.UnitSize(c), v.box(c, b)
	radius, edge, ink := 2*u/9, theme.edge, theme.ink
	switch {
	case len(v.names) == 0:
		edge, ink = theme.line, theme.faint
	case v.over:
		basicwidgetdraw.DrawRoundedRect(c, dst, r, theme.hover, radius)
	default:
		basicwidgetdraw.DrawRoundedRect(c, dst, r, theme.raised, radius)
	}
	border(c, dst, r, edge, radius, 1)
	if v.ring && c.IsFocusedOrHasFocusedDescendant(v) {
		border(c, dst, r.Inset(-u/9), theme.selection.fill, radius+u/9, 2)
	}
	if v.mark != nil {
		drawSquare(c, dst, v.square(c, r), v.mark)
	}
	size := 14 * u / 27
	drawIcon(c, dst, "chevd", image.Pt(r.Max.X-2*u/9-size, r.Min.Y+(r.Dy()-size)/2), size, ink)
}
