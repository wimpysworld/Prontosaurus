package desktop

import (
	"image"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// A picker chooses one of many names from a list that opens over the window.
// Guigui's Select does not open with the keyboard, and its list can be taller
// than the window. The bounds include the room for the focus ring.
type picker struct {
	guigui.DefaultWidget
	label, value bw.Text
	popup        bw.Popup
	list         bw.List[int]

	text    string
	prompt  string // Takes the place of "Choose", for a list of commands.
	names   []string
	current int // An index in names, or -1.
	pick    func(i int)
	ring    bool
	over    bool
}

func (v *picker) set(text string, names []string, current int, pick func(i int)) {
	v.text, v.names, v.current, v.pick = text, names, current, pick
}

func (v *picker) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteBool(v.ring)
	k.WriteInt(v.current)
}

func (v *picker) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.label)
	a.AddWidget(&v.value)
	c.SetPassthrough(&v.value, true)
	setText(&v.label, v.text, theme.ink, 1, false)
	switch {
	case v.current >= 0:
		setText(&v.value, v.names[v.current], theme.ink, 1, false)
	case len(v.names) == 0:
		setText(&v.value, "None to choose", theme.subtle, 1, false)
	case v.prompt != "":
		setText(&v.value, v.prompt, theme.ink, 1, false)
	default:
		setText(&v.value, "Choose", theme.subtle, 1, false)
	}
	v.value.SetEllipsisString("…")
	v.value.SetVerticalAlign(bw.VerticalAlignMiddle)

	if v.popup.IsOpen() {
		a.AddWidget(&v.popup)
		v.popup.SetContent(&v.list)
		v.popup.SetCloseByClickingOutside(true)
		v.popup.OnClose(func(c *guigui.Context, _ bw.PopupCloseReason) { c.SetFocused(v, true) })
		// A menu reports a click on any row, also on the current one. The arrow
		// keys report each row that they pass, so those wait for Enter.
		v.list.SetStyle(bw.ListStyleMenu)
		v.list.SetHighlightStyle(bw.ListItemHighlightStyleSelection)
		v.list.SetHoverBackgroundVisible(true)
		v.list.OnItemSelected(func(_ *guigui.Context, i int) {
			if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
				v.choose(i)
			}
		})
	}
	return nil
}

func (v *picker) open() {
	if len(v.names) == 0 {
		return
	}
	v.list.SetItemsByStrings(v.names)
	v.highlight(max(0, v.current))
	v.popup.SetOpen(true)
}

func (v *picker) highlight(i int) {
	v.list.SelectItemByIndex(i)
	v.list.EnsureItemVisibleByIndex(i)
}

func (v *picker) choose(i int) {
	v.popup.SetOpen(false)
	if i >= 0 && i < len(v.names) && i != v.current {
		v.pick(i)
	}
}

// box returns the space for the value.
func (v *picker) box(c *guigui.Context, b *guigui.WidgetBounds) image.Rectangle {
	r := b.Bounds().Inset(ringRoom(c))
	r.Min.Y = r.Max.Y - 5*bw.UnitSize(c)/4
	return r
}

func (v *picker) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u, box := bw.UnitSize(c), v.box(c, b)
	l.LayoutWidget(&v.label, image.Rect(box.Min.X, b.Bounds().Min.Y, box.Max.X, box.Min.Y))
	value := box
	value.Min.X += u / 3
	value.Max.X -= u
	l.LayoutWidget(&v.value, value)

	if v.popup.IsOpen() {
		app := c.AppBounds()
		size := v.list.Measure(c, guigui.Constraints{})
		size = image.Pt(min(max(size.X, box.Dx()), app.Dx()), min(size.Y, 14*u, app.Dy()))
		at := image.Pt(min(box.Min.X, app.Max.X-size.X), min(box.Max.Y, app.Max.Y-size.Y))
		l.LayoutWidget(&v.popup, image.Rectangle{Min: at, Max: at.Add(size)})
	}
}

func (v *picker) Measure(c *guigui.Context, _ guigui.Constraints) image.Point {
	u := bw.UnitSize(c)
	return image.Pt(6*u, v.label.Measure(c, guigui.Constraints{}).Y+5*u/4+2*ringRoom(c))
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
	if v.popup.IsOpen() || !v.isOver(c, b) || !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		return guigui.HandleInputResult{}
	}
	c.SetFocused(v, true)
	v.open()
	return guigui.HandleInputByWidget(v)
}

// HandleButtonInput gets the keys while the list is open too. The list itself
// handles only the up and down arrows.
func (v *picker) HandleButtonInput(*guigui.Context, *guigui.WidgetBounds) guigui.HandleInputResult {
	enter := inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter) || inpututil.IsKeyJustPressed(ebiten.KeySpace)
	if !v.popup.IsOpen() {
		if enter {
			v.open()
			return guigui.HandleInputByWidget(v)
		}
		return guigui.HandleInputResult{}
	}
	const page = 10
	at, last := v.list.SelectedItemIndex(), len(v.names)-1
	switch {
	case enter:
		v.choose(at)
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape):
		v.popup.SetOpen(false)
	case inpututil.IsKeyJustPressed(ebiten.KeyPageUp):
		v.highlight(max(at-page, 0))
	case inpututil.IsKeyJustPressed(ebiten.KeyPageDown):
		v.highlight(min(at+page, last))
	case inpututil.IsKeyJustPressed(ebiten.KeyHome):
		v.highlight(0)
	case inpututil.IsKeyJustPressed(ebiten.KeyEnd):
		v.highlight(last)
	}
	// Nothing behind the list can have the other keys, such as Tab.
	return guigui.AbortHandlingInputByWidget(v)
}

func (v *picker) CursorShape(c *guigui.Context, b *guigui.WidgetBounds) (ebiten.CursorShapeType, bool) {
	return ebiten.CursorShapePointer, v.isOver(c, b)
}

func (v *picker) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	r, radius, room := v.box(c, b), 2*bw.UnitSize(c)/5, ringRoom(c)
	surface := theme.raised
	if v.over {
		surface = blend(surface, theme.ink, 0.08)
	}
	basicwidgetdraw.DrawRoundedRect(c, dst, r, surface, radius)
	border(c, dst, r, theme.line, radius, 1)
	if v.ring && c.IsFocused(v) {
		border(c, dst, r.Inset(-room), theme.selection.fill, radius+room, 2)
	}
	// An arrow that points down.
	size := float32(bw.UnitSize(c)) / 6
	x, y := float32(r.Max.X-bw.UnitSize(c)/2), float32(r.Min.Y+r.Dy()/2)
	for _, side := range []float32{-size, size} {
		vector.StrokeLine(dst, x+side, y-size/2, x, y+size/2, float32(2*c.Scale()), theme.ink, true)
	}
}
