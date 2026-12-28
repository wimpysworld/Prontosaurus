package desktop

import (
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// line is one row of lines.
type line struct {
	icon, text, note string // The note is at the right, in subtle ink.
	faded            [2]int // The bytes of text in subtle ink.
	// name and target are in bold after text. Without room for all, name shortens
	// first, so that two targets of one device do not look the same.
	name, target string
}

// lines is a list of rows in a box, as the design draws an action list.
type lines struct {
	guigui.DefaultWidget
	rows     []line
	at       int  // The selected row, or -1.
	numbered bool // A number before each row, and a grip when the rows can move.
	tall     bool // The note is under the text. Such rows cannot move.
	foot     int  // The height under the rows that the owner fills with an editor.
	ring     bool
	pick     func(i int)        // A press or a key selects a row.
	open     func(i int)        // A click or Enter opens a row. Nil when rows only select.
	move     func(from, to int) // A drag gives a row another index. Nil when the rows cannot move.

	numbers, texts, names, targets, notes guigui.WidgetSlice[*bw.Text]

	width int // At the last layout.
	over  int // The row under the pointer, or -1.

	held  bool        // The pointer holds the row from.
	from  int         // See held.
	start image.Point // Where the hold started.
	moves bool        // The pointer went far enough for a drag.
	gap   int         // The row that the drop comes before.
}

func (v *lines) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteInt(len(v.rows))
	for _, r := range v.rows {
		k.WriteString(r.icon)
		k.WriteString(r.text)
		k.WriteString(r.note)
		k.WriteString(r.name)
		k.WriteString(r.target)
		k.WriteInt(r.faded[0])
		k.WriteInt(r.faded[1])
	}
	k.WriteInt(v.at)
	k.WriteBool(v.numbered)
	k.WriteBool(v.tall)
	k.WriteBool(v.move != nil)
	k.WriteInt(v.foot)
	k.WriteBool(v.ring)
	k.WriteBool(v.moves)
	k.WriteInt(v.from)
	k.WriteInt(v.gap)
}

func (v *lines) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	add := func(t *bw.Text, value string, clr color.Color, scale float64, bold bool) {
		a.AddWidget(t)
		c.SetPassthrough(t, true)
		setText(t, value, clr, scale, bold)
		t.SetVerticalAlign(bw.VerticalAlignMiddle)
	}
	n := len(v.rows)
	v.texts.SetLen(n)
	v.names.SetLen(n)
	v.targets.SetLen(n)
	v.notes.SetLen(n)
	v.numbers.SetLen(0)
	if v.numbered {
		v.numbers.SetLen(n)
	}
	for i, r := range v.rows {
		subtle := theme.subtle
		if i == v.at { // Subtle ink is too weak on the wash.
			subtle = theme.ink
		}
		t := v.texts.At(i)
		add(t, r.text, theme.ink, 1, false)
		t.SetEllipsisString("…")
		// Bold in a part of one text would split the "…" of Guigui where it ends.
		add(v.names.At(i), r.name, theme.ink, 1, true)
		v.names.At(i).SetEllipsisString("…")
		add(v.targets.At(i), r.target, theme.ink, 1, true)
		v.targets.At(i).SetEllipsisString("…")
		var styles bw.TextStyles
		if r.faded[0] < r.faded[1] {
			styles.SetColorInRange(r.faded[0], r.faded[1], subtle)
		}
		t.SetOverrideStyles(&styles, false)
		add(v.notes.At(i), r.note, subtle, smallText, false)
		v.notes.At(i).SetEllipsisString("…")
		if v.numbered {
			add(v.numbers.At(i), strconv.Itoa(i+1), subtle, smallText, false)
			v.numbers.At(i).SetHorizontalAlign(bw.HorizontalAlignEnd)
		}
	}
	return nil
}

// boxEdge returns the width of the border and of the line above the foot.
func boxEdge(c *guigui.Context) int { return max(1, int(c.Scale())) }

func (v *lines) rowHeight(c *guigui.Context) int {
	if v.tall {
		return 44 * bw.UnitSize(c) / 27
	}
	return bw.UnitSize(c)
}

// rowsHeight returns the height without the foot. The foot starts there.
func (v *lines) rowsHeight(c *guigui.Context) int {
	return len(v.rows)*v.rowHeight(c) + 2*boxEdge(c)
}

// row returns the place of a row, from the corner of the widget.
func (v *lines) row(c *guigui.Context, i int) image.Rectangle {
	high, edge := v.rowHeight(c), boxEdge(c)
	return image.Rect(edge, edge+i*high, v.width-edge, edge+(i+1)*high)
}

// Measure includes the foot.
func (v *lines) Measure(c *guigui.Context, constraints guigui.Constraints) image.Point {
	width, _ := constraints.FixedWidth()
	height := v.rowsHeight(c)
	if v.foot > 0 {
		height += v.foot + boxEdge(c)
	}
	return image.Pt(width, height)
}

// marks returns where the grip, the number and the icon of a row end. The text
// starts after the icon.
func (v *lines) marks(c *guigui.Context, r image.Rectangle) (grip, number, icon int) {
	u := bw.UnitSize(c)
	gap, small := 2*u/9, 14*u/27
	icon = r.Min.X + 4*u/27 + 2*u/3
	if v.numbered {
		grip = r.Min.X + 4*u/27 + small
		number = grip
		if v.move != nil {
			number += gap + small
		}
		icon = number + gap + 2*u/3
	}
	return grip, number, icon
}

func (v *lines) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u := bw.UnitSize(c)
	v.width = b.Bounds().Dx()
	for i := range v.texts.Len() {
		r := v.row(c, i).Add(b.Bounds().Min)
		_, number, icon := v.marks(c, r)
		if v.numbered {
			// A long number can go over the space of the grip.
			l.LayoutWidget(v.numbers.At(i), image.Rect(r.Min.X, r.Min.Y, number, r.Max.Y))
		}
		r.Min.X = icon + 2*u/9
		r.Max.X -= 8 * u / 27
		if v.tall {
			r = r.Inset(u / 9)
			r.Min.X, r.Max.X = r.Min.X-u/9, r.Max.X+u/9
			middle := r.Min.Y + 19*r.Dy()/36
			l.LayoutWidget(v.texts.At(i), image.Rect(r.Min.X, r.Min.Y, r.Max.X, middle))
			l.LayoutWidget(v.notes.At(i), image.Rect(r.Min.X, middle, r.Max.X, r.Max.Y))
			continue
		}
		note := r
		note.Min.X = max(r.Min.X, r.Max.X-v.notes.At(i).Measure(c, guigui.Constraints{}).X)
		if note.Dx() > 0 {
			r.Max.X = max(r.Min.X, note.Min.X-2*u/9)
		}
		l.LayoutWidget(v.notes.At(i), note)
		if v.rows[i].name == "" && v.rows[i].target == "" {
			l.LayoutWidget(v.texts.At(i), r)
			continue
		}
		v.placeParts(c, i, r, l)
	}
}

// placeParts puts the text, the name and the target of a row one after the other.
func (v *lines) placeParts(c *guigui.Context, i int, r image.Rectangle, l *guigui.ChildLayouter) {
	u := bw.UnitSize(c)
	parts := [...]*bw.Text{v.texts.At(i), v.names.At(i), v.targets.At(i)}
	var widths [len(parts)]int
	space := 4 * u / 27
	over := -r.Dx()
	for j, t := range parts {
		if t.Value() != "" {
			widths[j] = t.Measure(c, guigui.Constraints{}).X + space
			over += widths[j]
		}
	}
	least := 2 * u
	if widths[0] > r.Dx()/2 {
		least = widths[0] // Such a text says where a button without a name is.
	}
	// The part to shorten, and the width that it keeps.
	for _, p := range [][2]int{{1, 2 * u}, {0, least}, {2, 0}} {
		cut := max(0, min(over, widths[p[0]]-p[1]))
		widths[p[0]] -= cut
		over -= cut
	}
	for j, t := range parts {
		l.LayoutWidget(t, image.Rect(r.Min.X, r.Min.Y, r.Min.X+max(0, widths[j]-space), r.Max.Y))
		r.Min.X += widths[j]
	}
}

func (v *lines) Tick(c *guigui.Context, b *guigui.WidgetBounds) error {
	if over := v.rowAtCursor(c, b); over != v.over {
		v.over = over
		guigui.RequestRedraw(v)
	}
	return nil
}

// rowAtCursor returns the index of the row at the pointer, or -1.
func (v *lines) rowAtCursor(c *guigui.Context, b *guigui.WidgetBounds) int {
	p := image.Pt(ebiten.CursorPosition()).Sub(b.Bounds().Min)
	for i := range v.rows {
		if p.In(v.row(c, i)) && b.IsHitAtCursor() {
			return i
		}
	}
	return -1
}

func (v *lines) CursorShape(c *guigui.Context, b *guigui.WidgetBounds) (ebiten.CursorShapeType, bool) {
	return ebiten.CursorShapePointer, v.rowAtCursor(c, b) >= 0
}

func (v *lines) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	at := image.Pt(ebiten.CursorPosition())
	if i := v.rowAtCursor(c, b); i >= 0 && inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		c.SetFocused(v, true) // This commits an entry, so it comes before the selection.
		v.held, v.from, v.start, v.moves = v.move != nil, i, at, false
		v.pick(i)
		if v.open != nil {
			v.open(i)
		}
		return guigui.HandleInputByWidget(v)
	}
	if !v.held {
		return guigui.HandleInputResult{}
	}
	if v.at != v.from { // The owner refused the selection, or changed it.
		v.held, v.moves = false, false
		return guigui.HandleInputByWidget(v)
	}
	if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		to, moved := v.target(), v.moves
		v.held, v.moves = false, false
		if moved && to != v.from {
			v.move(v.from, to)
		}
		return guigui.HandleInputByWidget(v)
	}
	// A click that is not quite still must not move the row.
	slack := int(math.Ceil(4 * c.DeviceScale()))
	if far := at.Sub(v.start); max(far.X, -far.X, far.Y, -far.Y) > slack {
		v.moves = true
	}
	u := bw.UnitSize(c)
	v.gap = min(max(at.Y-b.Bounds().Min.Y-boxEdge(c)+u/2, 0)/u, len(v.rows))
	return guigui.HandleInputByWidget(v)
}

// target returns the index that the drop gives to the held row.
func (v *lines) target() int {
	if v.gap > v.from {
		return v.gap - 1
	}
	return v.gap
}

func (v *lines) HandleButtonInput(*guigui.Context, *guigui.WidgetBounds) guigui.HandleInputResult {
	// With a modifier, an arrow key belongs to a command.
	if len(v.rows) == 0 || ebiten.IsKeyPressed(ebiten.KeyAlt) || ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta) {
		return guigui.HandleInputResult{}
	}
	last := len(v.rows) - 1
	to := v.at
	switch {
	case v.held && inpututil.IsKeyJustPressed(ebiten.KeyEscape):
		v.held, v.moves = false, false
	case v.open != nil && v.at >= 0 && activates():
		v.open(v.at)
	case repeats(ebiten.KeyUp):
		to = max(v.at-1, 0)
	case repeats(ebiten.KeyDown):
		to = min(v.at+1, last)
	case repeats(ebiten.KeyHome):
		to = 0
	case repeats(ebiten.KeyEnd):
		to = last
	default:
		return guigui.HandleInputResult{}
	}
	if to != v.at {
		v.pick(to)
	}
	return guigui.HandleInputByWidget(v)
}

func (v *lines) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	u, edge, box := bw.UnitSize(c), boxEdge(c), b.Bounds()
	radius := 2 * u / 9
	ring := v.ring && c.IsFocused(v)
	basicwidgetdraw.DrawRoundedRect(c, dst, box, theme.paper, radius)
	last := len(v.rows) - 1
	for i, line := range v.rows {
		r := v.row(c, i).Add(box.Min)
		// The first row and the last one follow the corners of the box.
		sharp := basicwidgetdraw.Corners{TopStart: i > 0, TopEnd: i > 0}
		sharp.BottomStart = i < last || v.foot > 0
		sharp.BottomEnd = sharp.BottomStart
		fill := func(r image.Rectangle, clr color.Color) {
			basicwidgetdraw.DrawRoundedRectWithSharpCorners(c, dst, r, clr, radius-edge, sharp)
		}
		switch {
		case i == v.at && ring:
			fill(r, theme.selection.fill)
			fill(r.Inset(2*u/27), theme.selection.wash)
		case i == v.at:
			fill(r, theme.selection.wash)
		case i == v.over:
			fill(r, theme.rowHover)
		}
		grip, _, icon := v.marks(c, r)
		if v.numbered && v.move != nil {
			drawIconIn(c, dst, "grip", image.Rect(grip-14*u/27, r.Min.Y, grip, r.Max.Y), theme.subtle)
		}
		drawIconIn(c, dst, line.icon, image.Rect(icon-2*u/3, r.Min.Y, icon, r.Max.Y), theme.ink)
	}
	bar := func(y, height int, clr color.Color) {
		vector.FillRect(dst, float32(box.Min.X+edge), float32(y), float32(box.Dx()-2*edge), float32(height), clr, false)
	}
	if v.foot > 0 {
		y := box.Min.Y + v.rowsHeight(c)
		foot := image.Rect(box.Min.X+edge, y, box.Max.X-edge, y+v.foot)
		basicwidgetdraw.DrawRoundedRectWithSharpCorners(c, dst, foot, theme.chrome, radius-edge, basicwidgetdraw.Corners{TopStart: true, TopEnd: true})
		bar(y-edge, edge, theme.line)
	}
	if v.moves && v.target() != v.from {
		thick := 2 * u / 27
		top := box.Min.Y + edge
		bar(max(top+v.gap*u-thick/2, top), thick, theme.selection.fill)
	}
	if ring && v.at < 0 {
		border(c, dst, box, theme.selection.fill, radius, 2)
		return
	}
	border(c, dst, box, theme.edge, radius, 1)
}
