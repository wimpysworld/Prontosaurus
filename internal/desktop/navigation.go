package desktop

import (
	"image"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// navigation is the area on the left. It lists the devices and their panels.
// Guigui's own list stops at a heading when a person uses the arrow keys.
type navigation struct {
	guigui.DefaultWidget
	doc           *document
	heading, note bw.Text
	lines         guigui.WidgetSlice[*bw.Text] // Only the rows in view.
	file          *ccf.File                    // The file that top belongs to.
	top, visible  int                          // The first row in view, and how many fit.
	scrolled      float64                      // The part of a row that is left to scroll.
	ring          bool
}

func (v *navigation) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteUint64(v.doc.revision)
	k.WriteInt(v.top)
	k.WriteInt(v.visible)
	k.WriteBool(v.ring)
}

func (v *navigation) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	if v.doc.file == nil {
		a.AddWidget(&v.heading)
		a.AddWidget(&v.note)
		setText(&v.heading, "Devices", theme.ink, 1, true)
		setNote(&v.note, "Open a configuration to see its devices.")
		return nil
	}
	if v.file != v.doc.file {
		v.file, v.top, v.scrolled = v.doc.file, 0, 0
	}
	v.lines.SetLen(max(0, min(v.visible, len(v.doc.rows)-v.top)))
	for i, t := range v.lines.All() {
		a.AddWidget(t)
		c.SetPassthrough(t, true)
		r := v.doc.rows[v.top+i]
		switch {
		case r.panel == nil && r.device == nil:
			setText(t, r.text, theme.selection.text, 1, true)
		case r.panel == nil:
			setText(t, r.text, theme.ink, 1, true)
		case r.panel.Hidden:
			setText(t, "(hidden) "+r.text, theme.subtle, 1, false)
		default:
			setText(t, r.text, theme.ink, 1, false)
		}
		if v.isShown(r) { // Subtle ink is too weak on the wash.
			setText(t, t.Value(), theme.ink, 1, true)
		}
		t.SetEllipsisString("…")
		t.SetVerticalAlign(bw.VerticalAlignMiddle)
	}
	return nil
}

func (v *navigation) isShown(r row) bool {
	return r.selectable() && r.panel == v.doc.panel && r.device == v.doc.device
}

// list returns the space for the rows and the height of a row.
func (v *navigation) list(c *guigui.Context, b *guigui.WidgetBounds) (image.Rectangle, int) {
	u := bw.UnitSize(c)
	return b.Bounds().Inset(u / 3), u
}

func (v *navigation) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	if v.doc.file == nil {
		layoutArea(c, b.Bounds(), l, &v.heading, &v.note)
		return
	}
	r, height := v.list(c, b)
	v.visible = r.Dy() / height
	v.top = max(0, min(v.top, len(v.doc.rows)-v.visible))
	for i, t := range v.lines.All() {
		line := image.Rect(r.Min.X, r.Min.Y+i*height, r.Max.X-height/2, r.Min.Y+(i+1)*height)
		line.Min.X += height / 3
		if v.top+i < len(v.doc.rows) && v.doc.rows[v.top+i].panel != nil {
			line.Min.X += height / 2
		}
		l.LayoutWidget(t, line)
	}
}

func (v *navigation) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	if v.doc.file == nil || !b.IsHitAtCursor() {
		return guigui.HandleInputResult{}
	}
	if _, delta := ebiten.ScrollDelta(); delta != 0 {
		_, height := v.list(c, b)
		v.scrolled -= delta * c.DeviceScale() / float64(height)
		rows := int(v.scrolled)
		v.scrolled -= float64(rows)
		v.top = max(0, min(v.top+rows, len(v.doc.rows)-v.visible))
		return guigui.HandleInputByWidget(v)
	}
	if !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		return guigui.HandleInputResult{}
	}
	c.SetFocused(v, true)
	if i := v.rowAtCursor(c, b); i >= 0 {
		v.doc.show(v.doc.rows[i].device, v.doc.rows[i].panel)
	}
	return guigui.HandleInputByWidget(v)
}

// rowAtCursor returns the index of the panel or device at the pointer, or -1.
func (v *navigation) rowAtCursor(c *guigui.Context, b *guigui.WidgetBounds) int {
	r, height := v.list(c, b)
	p := image.Pt(ebiten.CursorPosition())
	i := v.top + (p.Y-r.Min.Y)/height
	if !p.In(r) || i >= min(len(v.doc.rows), v.top+v.visible) || !v.doc.rows[i].selectable() {
		return -1
	}
	return i
}

func (v *navigation) CursorShape(c *guigui.Context, b *guigui.WidgetBounds) (ebiten.CursorShapeType, bool) {
	return ebiten.CursorShapePointer, v.doc.file != nil && v.rowAtCursor(c, b) >= 0
}

func (v *navigation) HandleButtonInput(*guigui.Context, *guigui.WidgetBounds) guigui.HandleInputResult {
	last := len(v.doc.rows)
	for key, move := range map[ebiten.Key]int{
		ebiten.KeyUp: -1, ebiten.KeyDown: 1, ebiten.KeyPageUp: -v.visible, ebiten.KeyPageDown: v.visible,
		ebiten.KeyHome: -last, ebiten.KeyEnd: last,
	} {
		if d := inpututil.KeyPressDuration(key); d == 1 || d >= 24 && d%3 == 0 {
			v.move(move)
			return guigui.HandleInputByWidget(v)
		}
	}
	return guigui.HandleInputResult{}
}

// move shows the panel or device that is some rows away, and passes over
// headings.
func (v *navigation) move(by int) {
	rows := v.doc.rows
	at := 0
	for i, r := range rows {
		if v.isShown(r) {
			at = i
		}
	}
	step := 1
	if by < 0 {
		step = -1
	}
	to := -1
	for i := at + step; i >= 0 && i < len(rows); i += step {
		if rows[i].selectable() {
			to = i
			if (i-at)*step >= by*step {
				break
			}
		}
	}
	if to < 0 {
		return
	}
	v.doc.show(rows[to].device, rows[to].panel)
	v.bringIntoView(to)
}

func (v *navigation) bringIntoView(to int) {
	// Two rows above keep the headings of a first panel in view.
	v.top = max(min(v.top, to-2), to-v.visible+1, 0)
}

func (v *navigation) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	r, height := v.list(c, b)
	if v.ring && c.IsFocused(v) {
		border(c, dst, b.Bounds().Inset(ringRoom(c)/2), theme.selection.fill, height/4, 2)
	}
	rows := v.doc.rows
	for i := v.top; i < min(len(rows), v.top+v.visible); i++ {
		if v.isShown(rows[i]) {
			y := r.Min.Y + (i-v.top)*height
			basicwidgetdraw.DrawRoundedRect(c, dst, image.Rect(r.Min.X, y, r.Max.X-height/3, y+height), theme.selection.wash, height/4)
		}
	}
	if len(rows) > v.visible {
		length := max(height, r.Dy()*v.visible/len(rows))
		y := r.Min.Y + (r.Dy()-length)*v.top/(len(rows)-v.visible)
		basicwidgetdraw.DrawRoundedRect(c, dst, image.Rect(r.Max.X-height/5, y, r.Max.X, y+length), theme.line, height/10)
	}
}
