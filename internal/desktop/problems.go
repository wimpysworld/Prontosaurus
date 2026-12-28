package desktop

import (
	"fmt"
	"image"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

// Each problem in view costs four widgets.
const maxProblems = 100

// problems lists what is wrong in the file, above the status line.
type problems struct {
	guigui.DefaultWidget
	list  []document.Problem
	at    int // The selected row, or -1.
	pick  func(i int)
	close func()
	ring  bool

	header       paneHeader
	faults       chip
	warnings     chip
	detail, shut control
	heads        [3]bw.Text
	none         bw.Text // In place of the rows.
	scroll       bw.Panel
	rows         problemRows
	details      bool // Show the technical detail of the selected row.
}

func (v *problems) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteInt(len(v.list))
}

func (v *problems) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.header)
	v.header.title = "Problems"

	faults := 0
	for _, p := range v.list {
		if p.Fault {
			faults++
		}
	}
	v.faults.set(2, faults, "error")
	v.warnings.set(1, len(v.list)-faults, "warning")
	for _, w := range v.chips() {
		a.AddWidget(w)
	}

	a.AddWidget(&v.detail)
	a.AddWidget(&v.shut)
	v.detail.text, v.detail.selected = "Technical detail", v.details
	v.detail.act = func() { v.details, v.rows.follow = !v.details, true }
	v.shut.icon, v.shut.hint, v.shut.act = "x", "Close", v.close
	for _, w := range []*control{&v.detail, &v.shut} {
		w.flat, w.ring = true, v.ring
	}

	if len(v.list) == 0 {
		a.AddWidget(&v.none)
		setText(&v.none, "No problems found", theme.ink, 1, true)
		v.none.SetHorizontalAlign(bw.HorizontalAlignCenter)
		return nil
	}
	for i, name := range []string{"Problem", "Place", "Correction"} {
		t := &v.heads[i]
		a.AddWidget(t)
		setText(t, name, theme.subtle, 0.875, true)
		t.SetVerticalAlign(bw.VerticalAlignMiddle)
	}
	a.AddWidget(&v.scroll)
	v.rows.of = v
	v.scroll.SetContent(&v.rows)
	v.scroll.SetContentConstraints(bw.PanelContentConstraintsFixedWidth)
	return nil
}

// chips returns the counts that are not zero.
func (v *problems) chips() []*chip {
	var chips []*chip
	for _, w := range []*chip{&v.faults, &v.warnings} {
		if w.count > 0 {
			chips = append(chips, w)
		}
	}
	return chips
}

// stops returns the widgets in the order that Tab visits them. The rows come
// first, because F6 goes to the first stop.
func (v *problems) stops() []guigui.Widget {
	if len(v.list) == 0 {
		return []guigui.Widget{&v.detail, &v.shut}
	}
	return []guigui.Widget{&v.rows, &v.detail, &v.shut}
}

// split returns the places of the header, the column headings and the rows.
func (v *problems) split(c *guigui.Context, r image.Rectangle) (header, heads, rows image.Rectangle) {
	u := bw.UnitSize(c)
	r.Min.Y += lineWidth(c)
	header, heads, rows = r, r, r
	header.Max.Y = r.Min.Y + 11*u/9
	heads.Min.Y = header.Max.Y
	heads.Max.Y = heads.Min.Y
	if len(v.list) > 0 {
		heads.Max.Y += u
	}
	rows.Min.Y = heads.Max.Y
	return header, heads, rows
}

// height returns the height of the list with all its rows.
func (v *problems) height(c *guigui.Context, width int) int {
	_, _, rows := v.split(c, image.Rectangle{})
	if len(v.list) > 0 {
		rows.Min.Y += v.rows.Measure(c, guigui.FixedWidthConstraints(width)).Y
	}
	return rows.Min.Y
}

// problemColumns returns the places of the texts of a row, without the
// padding.
func problemColumns(c *guigui.Context, r image.Rectangle) [3]image.Rectangle {
	u := bw.UnitSize(c)
	var columns [3]image.Rectangle
	left := r.Min.X + 36*u/27
	width := r.Max.X - left
	for i, ends := range [3][2]int{{0, 5}, {5, 8}, {8, 13}} {
		columns[i] = image.Rect(left+width*ends[0]/13+u/3, r.Min.Y, left+width*ends[1]/13-u/3, r.Max.Y)
	}
	return columns
}

func (v *problems) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u, room := bw.UnitSize(c), ringRoom(c)
	header, heads, rows := v.split(c, b.Bounds())
	v.header.place(c, header, l)
	x := header.Min.X + u/3 + v.header.text.Measure(c, guigui.Constraints{}).X
	for _, w := range v.chips() {
		size := w.Measure(c, guigui.Constraints{})
		at := image.Pt(x+2*u/9, header.Min.Y+(header.Dy()-size.Y)/2)
		l.LayoutWidget(w, image.Rectangle{Min: at, Max: at.Add(size)})
		x = at.X + size.X
	}
	x = header.Max.X - u/3 + room
	for _, w := range []*control{&v.shut, &v.detail} {
		size := w.Measure(c, guigui.Constraints{})
		at := image.Pt(x-size.X, header.Min.Y+(header.Dy()-size.Y)/2)
		l.LayoutWidget(w, image.Rectangle{Min: at, Max: at.Add(size)})
		x = at.X + 2*room - 2*u/9
	}
	for i, r := range problemColumns(c, heads) {
		l.LayoutWidget(&v.heads[i], r)
	}
	l.LayoutWidget(&v.scroll, rows)
	_, none := v.empty(c, rows)
	l.LayoutWidget(&v.none, none)
}

// empty returns the places of the icon and the text that say that there is no
// problem.
func (v *problems) empty(c *guigui.Context, r image.Rectangle) (icon, text image.Rectangle) {
	u := bw.UnitSize(c)
	size, height := 2*u/3, v.none.Measure(c, guigui.Constraints{}).Y
	at := image.Pt(r.Min.X+(r.Dx()-size)/2, r.Min.Y+(r.Dy()-size-2*u/9-height)/2)
	icon = image.Rectangle{Min: at, Max: at.Add(image.Pt(size, size))}
	text = r
	text.Min.Y = icon.Max.Y + 2*u/9
	text.Max.Y = text.Min.Y + height
	return icon, text
}

func (v *problems) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	header, heads, rows := v.split(c, b.Bounds())
	line := lineWidth(c)
	fillRect(dst, b.Bounds(), theme.line)
	fillRect(dst, header, theme.chrome)
	heads.Max.Y -= line
	fillRect(dst, heads, theme.chrome)
	fillRect(dst, rows, theme.paper)
	if len(v.list) == 0 {
		icon, _ := v.empty(c, rows)
		drawIconIn(c, dst, "ok", icon, theme.accent.fill)
	}
}

// problemRows are the rows of the list, which scroll.
type problemRows struct {
	guigui.DefaultWidget
	of     *problems
	cells  guigui.WidgetSlice[*bw.Text] // Three for each row.
	detail bw.Text
	more   bw.Text
	places []image.Rectangle // Of the rows, from the last Layout.
	under  image.Rectangle   // Of the detail.
	over   int               // The row under the pointer, or -1.
	follow bool              // The next Layout scrolls to the selected row.
}

func (v *problemRows) count() int { return min(len(v.of.list), maxProblems) }

// opened reports whether the detail of the selected row is in view.
func (v *problemRows) opened() bool {
	p := v.of
	return p.details && p.at >= 0 && p.at < v.count() && p.list[p.at].Detail != ""
}

func (v *problemRows) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteInt(v.of.at)
	k.WriteBool(v.of.details)
	k.WriteBool(v.of.ring)
	k.WriteInt(len(v.of.list))
	for _, p := range v.of.list[:v.count()] {
		k.WriteBool(p.Fault)
	}
}

func (v *problemRows) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	n := v.count()
	v.cells.SetLen(3 * n)
	for i, t := range v.cells.All() {
		a.AddWidget(t)
		c.SetPassthrough(t, true)
		p := v.of.list[i/3]
		setNote(t, "")
		setText(t, breakable([3]string{p.Text, p.Place, p.Fix}[i%3]), theme.ink, 1, false)
	}
	if v.opened() {
		a.AddWidget(&v.detail)
		c.SetPassthrough(&v.detail, true)
		const lead = "Technical detail"
		setNote(&v.detail, "")
		setText(&v.detail, lead+"  "+v.of.list[v.of.at].Detail, theme.ink, 0.875, false)
		var styles bw.TextStyles
		styles.SetColorInRange(0, len(lead), theme.subtle)
		v.detail.SetOverrideStyles(&styles, false)
	}
	if more := len(v.of.list) - n; more > 0 {
		a.AddWidget(&v.more)
		c.SetPassthrough(&v.more, true)
		setText(&v.more, fmt.Sprintf("And %d more.", more), theme.subtle, 1, false)
		v.more.SetVerticalAlign(bw.VerticalAlignMiddle)
	}
	return nil
}

// place returns the bounds of each row, of the detail and of the last line,
// from the corner of the list.
func (v *problemRows) place(c *guigui.Context, width int) (rows []image.Rectangle, detail, more image.Rectangle) {
	u, y := bw.UnitSize(c), 0
	columns := problemColumns(c, image.Rect(0, 0, width, 0))
	for i := range v.count() {
		height := u
		for j, r := range columns {
			height = max(height, v.cells.At(3*i+j).Measure(c, guigui.FixedWidthConstraints(r.Dx())).Y+2*(u/9))
		}
		rows = append(rows, image.Rect(0, y, width, y+height))
		y += height
		if i == v.of.at && v.opened() {
			text := v.detail.Measure(c, guigui.FixedWidthConstraints(columns[2].Max.X-columns[0].Min.X)).Y
			detail = image.Rect(0, y, width, y+max(11*u/9, text+4*u/9))
			y = detail.Max.Y
		}
	}
	more = image.Rect(0, y, width, y)
	if len(v.of.list) > v.count() {
		more.Max.Y += u
	}
	return rows, detail, more
}

func (v *problemRows) Measure(c *guigui.Context, constraints guigui.Constraints) image.Point {
	width, _ := constraints.FixedWidth()
	_, _, more := v.place(c, width)
	return more.Max
}

func (v *problemRows) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u, at := bw.UnitSize(c), b.Bounds().Min
	rows, detail, more := v.place(c, b.Bounds().Dx())
	if i := v.of.at; v.follow && i >= 0 && i < len(rows) {
		r := rows[i].Union(detail)
		if i == len(rows)-1 {
			r = r.Union(more)
		}
		v.of.scroll.EnsureRectangleVisible(r)
	}
	v.follow = false
	v.places = v.places[:0]
	for i, r := range rows {
		r = r.Add(at)
		v.places = append(v.places, r)
		r.Min.Y += u / 9
		for j, cell := range problemColumns(c, r) {
			l.LayoutWidget(v.cells.At(3*i+j), cell)
		}
	}
	v.under = detail.Add(at)
	text := problemColumns(c, v.under)
	height := v.detail.Measure(c, guigui.FixedWidthConstraints(text[2].Max.X-text[0].Min.X)).Y
	y := v.under.Min.Y + (v.under.Dy()-height)/2
	l.LayoutWidget(&v.detail, image.Rect(text[0].Min.X, y, text[2].Max.X, y+height))
	more = more.Add(at)
	more.Min.X = problemColumns(c, more)[0].Min.X
	l.LayoutWidget(&v.more, more)
}

// rowAtCursor returns the index of the row at the pointer, or -1.
func (v *problemRows) rowAtCursor(b *guigui.WidgetBounds) int {
	if b.IsHitAtCursor() {
		for i, r := range v.places {
			if i < v.count() && image.Pt(ebiten.CursorPosition()).In(r) {
				return i
			}
		}
	}
	return -1
}

func (v *problemRows) Tick(_ *guigui.Context, b *guigui.WidgetBounds) error {
	if over := v.rowAtCursor(b); over != v.over {
		v.over = over
		guigui.RequestRedraw(v)
	}
	return nil
}

func (v *problemRows) choose(i int) {
	v.of.at, v.follow = i, true
	v.of.pick(i) // It can refuse, and put another row in at.
}

func (v *problemRows) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	if !b.IsHitAtCursor() || !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		return guigui.HandleInputResult{}
	}
	c.SetFocused(v, true) // This commits an entry, so it comes before the selection.
	if i := v.rowAtCursor(b); i >= 0 {
		v.choose(i)
	}
	return guigui.HandleInputByWidget(v)
}

func (v *problemRows) HandleButtonInput(*guigui.Context, *guigui.WidgetBounds) guigui.HandleInputResult {
	// With a modifier, an arrow key belongs to a command.
	if v.count() == 0 || ebiten.IsKeyPressed(ebiten.KeyAlt) || ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta) {
		return guigui.HandleInputResult{}
	}
	last := v.count() - 1
	for key, to := range map[ebiten.Key]int{ebiten.KeyUp: v.of.at - 1, ebiten.KeyDown: v.of.at + 1, ebiten.KeyHome: 0, ebiten.KeyEnd: last} {
		if repeats(key) {
			v.choose(max(0, min(to, last)))
			return guigui.HandleInputByWidget(v)
		}
	}
	return guigui.HandleInputResult{}
}

func (v *problemRows) CursorShape(_ *guigui.Context, b *guigui.WidgetBounds) (ebiten.CursorShapeType, bool) {
	i := v.rowAtCursor(b)
	// A problem of the whole file has nothing to select.
	return ebiten.CursorShapePointer, i >= 0 && v.of.list[i].Place != "The file"
}

func (v *problemRows) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	u := bw.UnitSize(c)
	ring := -1
	if v.of.ring && c.IsFocused(v) {
		ring = max(0, v.of.at)
	}
	for i, r := range v.places {
		if !r.Overlaps(b.VisibleBounds()) {
			continue
		}
		surface := theme.paper
		switch i {
		case v.of.at:
			surface = theme.selection.wash
		case v.over:
			surface = theme.rowHover
		}
		inside := r
		if i == ring { // Guigui draws no border with square corners.
			fillRect(dst, r, theme.selection.fill)
			inside = r.Inset(2 * u / 27)
		}
		fillRect(dst, inside, surface)
		level := 1
		if v.of.list[i].Fault {
			level = 2
		}
		name, t := severity(level)
		drawIconIn(c, dst, name, image.Rect(r.Min.X+u/3, r.Min.Y, r.Min.X+u, r.Min.Y+u), t.fill)
	}
	if v.opened() {
		fillRect(dst, v.under, theme.line)
		inside := v.under
		inside.Max.Y -= lineWidth(c)
		fillRect(dst, inside, theme.chrome)
	}
}

// chip shows a count of problems beside its icon.
type chip struct {
	guigui.DefaultWidget
	level, count int
	text         bw.Text
}

func (v *chip) set(level, count int, word string) {
	if count != 1 {
		word += "s"
	}
	v.level, v.count = level, count
	setText(&v.text, fmt.Sprintf("%d %s", count, word), theme.ink, 0.875, false)
	v.text.SetVerticalAlign(bw.VerticalAlignMiddle)
}

func (v *chip) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) { k.WriteInt(v.level) }

func (v *chip) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.text)
	return nil
}

func (v *chip) Measure(c *guigui.Context, _ guigui.Constraints) image.Point {
	u := bw.UnitSize(c)
	return image.Pt((7+14+4+7)*u/27+v.text.Measure(c, guigui.Constraints{}).X, 20*u/27)
}

func (v *chip) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	r := b.Bounds()
	r.Min.X += (7 + 14 + 4) * bw.UnitSize(c) / 27
	l.LayoutWidget(&v.text, r)
}

func (v *chip) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	u, r := bw.UnitSize(c), b.Bounds()
	border(c, dst, r, theme.edge, r.Dy()/2, 1)
	name, t := severity(v.level)
	x := r.Min.X + 7*u/27
	drawIconIn(c, dst, name, image.Rect(x, r.Min.Y, x+14*u/27, r.Max.Y), t.fill)
}
