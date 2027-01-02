package desktop

import (
	"image"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// menuItem is a line of an open menu.
type menuItem struct {
	text, keys    string
	heading, rule bool // A rule is a separator before the line.
	off, checked  bool
	why           string // The tooltip of a line that is off, or empty.
	act           func()
	picture       *ebiten.Image // White, before the text. Nil for none.
}

func (v *menuItem) usable() bool { return !v.heading && !v.off }

// explains reports whether the line is off and says why.
func (v *menuItem) explains() bool { return !v.heading && v.off && v.why != "" }

// items makes the lines of a menu from the command table.
func (a *actions) items(c *guigui.Context, entries []menuEntry) []menuItem {
	items := make([]menuItem, len(entries))
	for i, e := range entries {
		if e.heading != "" {
			items[i] = menuItem{text: e.heading, heading: true, rule: e.rule}
			continue
		}
		state, text := a.state(c, e.id), commands[e.id].text
		if e.text != "" {
			text = e.text
		}
		if state.text != "" { // "Add Panel" becomes "Add Page".
			text = strings.Replace(text, commands[e.id].text, state.text, 1)
		}
		items[i] = menuItem{
			text: text, keys: keyText(c, e.id), rule: e.rule,
			off: state.off, checked: state.checked, why: state.why,
			act: func() {
				if !a.state(c, e.id).off { // Another file can come while the menu is open.
					a.run(c, e.id)
				}
			},
		}
	}
	return items
}

// A menu is a list of commands that opens above the window. The parent always
// adds it, at any bounds, because it returns the focus after it closes.
type menu struct {
	guigui.DefaultWidget
	back guigui.Widget  // Gets the focus when the menu closes. Nil for none.
	side func(step int) // Runs on the left and right keys, or nil.

	// With a filter, an entry above the lines has the focus.
	filters bool
	filter  entry
	query   string
	all     []menuItem // The lines without the filter.
	tall    int        // Their height. The menu keeps it, so that the entry stays in place.

	items  []menuItem
	lines  []menuLine
	at     int // The highlighted item, or -1.
	anchor image.Rectangle
	top    layer
	list   menuList

	// Guigui measures only a text that is in the tree, so these have no bounds.
	body, small bw.Text
	width       int // Of the longest item. 0 before the next Layout measures it.
	pictures    int // The width of the widest picture, in native pixels.

	room    int // The height in view.
	scroll  int
	follow  bool // The next Build scrolls to the highlight.
	entered bool // The next tick takes the focus.
	left    bool // The next tick gives the focus back.
}

// A menuLine is the place of an item in the whole list. Its separator is
// between top and start.
type menuLine struct{ top, start, end int }

// show opens the menu under the anchor, or above it when there is more room.
// An empty anchor is a point, for a context menu. The menu is at least as wide
// as the anchor.
func (v *menu) show(items []menuItem, anchor image.Rectangle) {
	v.set(items)
	v.anchor, v.at, v.scroll = anchor, -1, 0
	v.lines = v.lines[:0] // A tick can come before the next Build, with the pointer on a line that is gone.
	v.entered, v.left = true, false
	v.filters, v.tall = false, 0
	v.list.of, v.list.cursor = v, image.Pt(ebiten.CursorPosition())
	v.list.explain(-1, image.Rectangle{})
	v.top.closed = func() { v.left = true }
	v.top.show(&v.list, anchor)
}

// showFiltered opens a menu with an entry that filters its lines, for a long list.
func (v *menu) showFiltered(items []menuItem, anchor image.Rectangle) {
	v.show(items, anchor)
	v.filters, v.all, v.query, v.at = true, items, "", 0
	v.filter.view.text.ForceSetValue("")
}

// find shows the lines that contain a text. The rules are those of Document.Tree.
func (v *menu) find(text string) {
	if text == v.query {
		return
	}
	v.query, v.items, v.at, v.follow = text, nil, 0, true
	for _, i := range v.all {
		if strings.Contains(strings.ToLower(i.text), strings.ToLower(text)) {
			v.items = append(v.items, i)
		}
	}
	if len(v.items) == 0 {
		v.items, v.at = []menuItem{{text: "No name contains “" + text + "”", heading: true}}, -1
	}
}

func (v *menu) set(items []menuItem) {
	v.items, v.width, v.pictures = items, 0, 0
	for i := range items {
		if p := items[i].picture; p != nil {
			v.pictures = max(v.pictures, p.Bounds().Dx())
		}
	}
}

// hide closes the menu and leaves the focus alone.
func (v *menu) hide() { v.top.hide() }

func (v *menu) shown() bool { return v.top.shown() }

// close closes the menu and gives the focus back.
func (v *menu) close(c *guigui.Context) {
	v.hide()
	v.left = false
	if v.back != nil {
		c.SetFocused(v.back, true)
	}
}

func (v *menu) choose(c *guigui.Context, i int) {
	act := v.items[i].act
	v.close(c) // First, because act can open a menu or move the focus.
	act()
}

// move puts the highlight a number of lines on, in the direction of step. It also
// stops at a line that is off when that line says why.
func (v *menu) move(step, count int) {
	from := v.at
	if from < 0 && step < 0 {
		from = len(v.items)
	}
	for i := from + step; i >= 0 && i < len(v.items) && count > 0; i += step {
		if v.items[i].usable() || v.items[i].explains() {
			v.at = i
			count--
		}
	}
	v.follow = true
}

func (v *menu) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	if v.shown() {
		a.AddWidget(&v.top)
		a.AddWidget(&v.body)
		a.AddWidget(&v.small)
		setText(&v.body, v.body.Value(), theme.ink, 1, false)
		setText(&v.small, v.small.Value(), theme.ink, 0.875, false)
		v.placeLines(c)
	}
	return nil
}

// menuPad is the space around the rows, with the border.
func menuPad(c *guigui.Context) int { return 4*bw.UnitSize(c)/27 + max(1, int(c.Scale())) }

// head is the height of the filter with the space under it.
func (v *menu) head(c *guigui.Context) int {
	if !v.filters {
		return 0
	}
	return bw.UnitSize(c) + 4*bw.UnitSize(c)/27
}

// pictureScale is the side of a native pixel of a picture.
func pictureScale(c *guigui.Context) int { return max(1, int(c.DeviceScale())) }

// indent returns where the text of a line starts.
func (v *menu) indent(c *guigui.Context) int {
	if v.pictures == 0 {
		return bw.UnitSize(c)
	}
	return v.pictures*pictureScale(c) + 2*(bw.UnitSize(c)/3)
}

// menuBar is the space for the thumb of a menu that scrolls.
func menuBar(c *guigui.Context) int { return bw.UnitSize(c) / 3 }

// placeLines places the lines in the list, and the list in the window except
// for its width.
func (v *menu) placeLines(c *guigui.Context) {
	u, pad := bw.UnitSize(c), menuPad(c)
	v.lines = v.lines[:0]
	y := 0
	for i := range v.items {
		line := menuLine{top: y, start: y}
		if v.items[i].rule {
			line.start += 8*u/27 + max(1, int(c.Scale()))
		}
		line.end = line.start + u
		if v.items[i].heading {
			line.end = line.start + 8*u/9
		}
		v.lines, y = append(v.lines, line), line.end
	}

	app, r := c.AppBounds(), v.anchor
	under, above := app.Max.Y-r.Max.Y, r.Min.Y-app.Min.Y
	if v.filters {
		v.tall = max(v.tall, y)
	}
	size := max(y, v.tall) + v.head(c) + 2*pad
	if size > under && above > under {
		r.Max.Y = r.Min.Y
		r.Min.Y -= min(size, above)
	} else {
		r.Min.Y = r.Max.Y
		r.Max.Y += min(size, under)
	}
	v.top.place = r

	v.room = r.Dy() - v.head(c) - 2*pad
	if v.follow && v.at >= 0 {
		v.scroll = max(min(v.scroll, v.lines[v.at].top), v.lines[v.at].end-v.room)
	}
	v.follow = false
	v.scrollTo(v.scroll)
}

// itemsWidth returns the width of the longest item, which is not without a limit: a
// name of a file can be very long.
func (v *menu) itemsWidth(c *guigui.Context) int {
	u, longest := bw.UnitSize(c), 0
	measure := func(t *bw.Text, value string) int {
		t.SetValue(value)
		return t.Measure(c, guigui.Constraints{}).X
	}
	for i := range v.items {
		width := v.indent(c) + u/3 + measure(&v.body, v.items[i].text)
		if keys := v.items[i].keys; keys != "" {
			width += u/2 + u/3 + measure(&v.small, keys)
		}
		longest = max(longest, width)
	}
	return min(longest, 12*u)
}

// height is that of the whole list.
func (v *menu) height() int {
	if len(v.lines) == 0 {
		return 0
	}
	return v.lines[len(v.lines)-1].end
}

func (v *menu) scrollTo(y int) { v.scroll = max(min(y, v.height()-v.room), 0) }

func (v *menu) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	if !v.shown() {
		return
	}
	if v.width == 0 {
		v.width = v.itemsWidth(c)
	}
	width := max(v.width+2*menuPad(c), v.anchor.Dx(), 200*bw.UnitSize(c)/27)
	if max(v.height(), v.tall) > v.room {
		width += menuBar(c)
	}
	v.top.place.Max.X = v.top.place.Min.X + min(width, c.AppBounds().Dx())
	l.LayoutWidget(&v.top, b.Bounds())
}

func (v *menu) Tick(c *guigui.Context, _ *guigui.WidgetBounds) error {
	if v.left {
		v.close(c)
	}
	return nil
}

// A menuList is the content of an open menu. It takes the focus, so that no
// key and no typed text reaches the widget that had it.
type menuList struct {
	guigui.DefaultWidget
	of     *menu
	view   menuView
	cursor image.Point // A pointer that rests does not move the highlight.
	tip    tip         // Says why a line is off.
	about  int         // The line of tip, or -1.
}

func (v *menuList) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteInt(v.of.scroll)
	k.WriteInt(v.of.room)
	k.WriteInt(v.of.height())
}

func (v *menuList) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.view)
	if f := &v.of.filter; v.of.filters {
		a.AddWidget(f)
		f.hint, f.icon = "Filter by name", "search"
		f.SetVerticalAlign(bw.VerticalAlignMiddle)
		f.command = func(*guigui.Context) bool { return false } // As for the other keys here.
		f.OnValueChanged(func(_ *guigui.Context, text string, _ bool) { v.of.find(text) })
		f.OnHandleButtonInput(func(c *guigui.Context, _ *guigui.WidgetBounds) guigui.HandleInputResult { return v.press(c) })
	}
	if v.tip.shown() {
		a.AddWidget(&v.tip)
	}
	v.view.of = v.of
	c.SetPassthrough(&v.view, true)
	c.SetClipChildren(&v.view, true)
	c.SetButtonInputReceptive(v, true)
	return nil
}

// area returns the place of the lines, with that of the thumb.
func (v *menuList) area(c *guigui.Context, b *guigui.WidgetBounds) image.Rectangle {
	r := b.Bounds().Inset(menuPad(c))
	r.Min.Y += v.of.head(c)
	return r
}

func (v *menuList) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	r := b.Bounds().Inset(menuPad(c))
	r.Max.Y = r.Min.Y + bw.UnitSize(c)
	l.LayoutWidget(&v.of.filter, r)
	r = v.area(c, b)
	if v.of.height() > v.of.room {
		r.Max.X -= menuBar(c)
	}
	l.LayoutWidget(&v.view, r)
	l.LayoutWidget(&v.tip, b.Bounds())
}

// lineAt returns the index of the line at the pointer, or -1.
func (v *menuList) lineAt(c *guigui.Context, b *guigui.WidgetBounds) int {
	m, at := v.of, image.Pt(ebiten.CursorPosition()).Y-v.area(c, b).Min.Y
	if at < 0 || at >= m.room || !b.IsHitAtCursor() {
		return -1
	}
	return slices.IndexFunc(m.lines, func(l menuLine) bool { return at+m.scroll >= l.start && at+m.scroll < l.end })
}

// explain shows the tooltip of a line that is off. It runs in each tick.
func (v *menuList) explain(i int, place image.Rectangle) {
	why := ""
	if i >= 0 && v.of.items[i].off {
		why = v.of.items[i].why
	}
	if i != v.about {
		v.about = i
		v.tip.over(false, "", "", place)
	}
	v.tip.over(why != "", why, "", place)
}

func (v *menuList) Tick(c *guigui.Context, b *guigui.WidgetBounds) error {
	i, place := v.lineAt(c, b), b.Bounds()
	if v.of.at >= 0 { // The keys can put the highlight on another line than the pointer.
		i = v.of.at
	}
	if i >= 0 {
		line, top := v.of.lines[i], v.area(c, b).Min.Y-v.of.scroll
		place.Min.Y, place.Max.Y = top+line.start, top+line.end
	}
	v.explain(i, place)
	if v.of.entered {
		v.of.entered = false
		if v.of.filters {
			c.SetFocused(&v.of.filter, true)
		} else {
			c.SetFocused(v, true)
		}
	}
	return nil
}

func (v *menuList) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	if !b.IsHitAtCursor() {
		return guigui.HandleInputResult{}
	}
	m, cursor := v.of, image.Pt(ebiten.CursorPosition())
	at, scroll := m.at, m.scroll
	_, dy := ebiten.ScrollDelta()
	m.scrollTo(m.scroll - int(math.Round(dy*c.DeviceScale())))
	over := v.lineAt(c, b)
	if over >= 0 && !m.items[over].usable() {
		over = -1
	}
	if cursor != v.cursor || m.scroll != scroll {
		v.cursor, m.at = cursor, over
	}
	if over >= 0 && inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		m.choose(c, over)
		return guigui.HandleInputByWidget(v)
	}
	if m.at != at || m.scroll != scroll {
		return guigui.HandleInputByWidget(v)
	}
	return guigui.AbortHandlingInputByWidget(v)
}

func (v *menuList) HandleButtonInput(c *guigui.Context, _ *guigui.WidgetBounds) guigui.HandleInputResult {
	if r := v.press(c); r.IsHandled() {
		return r
	}
	// Nothing behind the menu can have the other keys, such as Tab.
	return guigui.AbortHandlingInputByWidget(v)
}

// press takes the keys of a menu. Space, Home and End are for the text of a filter.
func (v *menuList) press(c *guigui.Context) guigui.HandleInputResult {
	pressed := inpututil.IsKeyJustPressed
	repeats := func(key ebiten.Key) bool {
		d := inpututil.KeyPressDuration(key)
		return d == 1 || d >= 24 && d%3 == 0
	}
	const page = 10
	m := v.of
	switch {
	case pressed(ebiten.KeyEnter), pressed(ebiten.KeyNumpadEnter), pressed(ebiten.KeySpace) && !m.filters:
		if m.at >= 0 && m.items[m.at].usable() {
			m.choose(c, m.at)
		}
	case pressed(ebiten.KeyEscape):
		m.close(c)
	case repeats(ebiten.KeyArrowUp):
		m.move(-1, 1)
	case repeats(ebiten.KeyArrowDown):
		m.move(1, 1)
	case repeats(ebiten.KeyPageUp):
		m.move(-1, page)
	case repeats(ebiten.KeyPageDown):
		m.move(1, page)
	case pressed(ebiten.KeyHome) && !m.filters:
		m.at = -1
		m.move(1, 1)
	case pressed(ebiten.KeyEnd) && !m.filters:
		m.at = -1
		m.move(-1, 1)
	case pressed(ebiten.KeyArrowLeft) && m.side != nil:
		m.side(-1)
	case pressed(ebiten.KeyArrowRight) && m.side != nil:
		m.side(1)
	default:
		return guigui.HandleInputResult{}
	}
	return guigui.HandleInputByWidget(v)
}

func (v *menuList) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	room, height := v.of.room, v.of.height()
	if height <= room {
		return
	}
	u, r := bw.UnitSize(c), v.area(c, b)
	size := max(room*room/height, u)
	y := r.Min.Y + (room-size)*v.of.scroll/(height-room)
	basicwidgetdraw.DrawRoundedRect(c, dst, image.Rect(r.Max.X-5*u/27, y, r.Max.X, y+size), theme.edge, u/9)
}

// A menuView shows the lines that are in view.
type menuView struct {
	guigui.DefaultWidget
	of    *menu
	first int
	rows  guigui.WidgetSlice[*menuRow]
}

func (v *menuView) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	m := v.of
	first, end := 0, len(m.lines)
	for first < end && m.lines[first].end <= m.scroll {
		first++
	}
	for end > first && m.lines[end-1].top >= m.scroll+m.room {
		end--
	}
	v.first = first
	v.rows.SetLen(end - first)
	for i, row := range v.rows.All() {
		row.item = m.items[first+i]
		row.lit, row.of = first+i == m.at, m
		a.AddWidget(row)
	}
	return nil
}

func (v *menuView) Layout(_ *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	r := b.Bounds()
	for i, row := range v.rows.All() {
		line, y := v.of.lines[v.first+i], r.Min.Y-v.of.scroll
		row.start = line.start - line.top
		l.LayoutWidget(row, image.Rect(r.Min.X, y+line.top, r.Max.X, y+line.end))
	}
}

type menuRow struct {
	guigui.DefaultWidget
	of         *menu
	item       menuItem
	lit        bool
	start      int // The height of the separator.
	text, keys bw.Text

	ruler bw.Text // Measures a text. It has no bounds.
	short string  // The text of the item that fits, from the last Layout.
	full  string  // The text that short belongs to.
}

func (v *menuRow) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteBool(v.lit)
	k.WriteBool(v.item.rule)
	k.WriteBool(v.item.checked)
	k.WriteBool(v.item.off)
	k.WriteString(v.short)
}

func (v *menuRow) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.text)
	a.AddWidget(&v.keys)
	a.AddWidget(&v.ruler)
	if v.full != v.item.text {
		v.full, v.short = v.item.text, v.item.text
	}
	ink, subtle := theme.ink, theme.subtle
	switch {
	case v.item.off:
		ink, subtle = theme.faint, theme.faint
	case v.lit:
		subtle = theme.ink
	}
	if v.item.heading {
		setText(&v.text, v.item.text, theme.subtle, 0.875, true)
	} else {
		setText(&v.text, v.short, ink, 1, false)
	}
	setText(&v.keys, v.item.keys, subtle, 0.875, false)
	v.text.SetEllipsisString("…")
	v.text.SetVerticalAlign(bw.VerticalAlignMiddle)
	v.keys.SetVerticalAlign(bw.VerticalAlignMiddle)
	return nil
}

func (v *menuRow) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u, text := bw.UnitSize(c), b.Bounds()
	text.Min.X += v.of.indent(c)
	if v.item.heading {
		text.Min.X = b.Bounds().Min.X + u
	}
	text.Min.Y += v.start
	text.Max.X -= u / 3
	keys := text
	if v.item.keys != "" {
		keys.Min.X = keys.Max.X - v.keys.Measure(c, guigui.Constraints{}).X
		text.Max.X = keys.Min.X - u/2
	}
	l.LayoutWidget(&v.text, text)
	l.LayoutWidget(&v.keys, keys)
	if !v.item.heading {
		v.short = v.cut(c, text.Dx())
	}
}

// cut returns the text of the item with "…" in place of its middle, when it is
// wider than the room.
func (v *menuRow) cut(c *guigui.Context, room int) string {
	fits := func(s string) bool {
		setText(&v.ruler, s, theme.ink, 1, false)
		return v.ruler.Measure(c, guigui.Constraints{}).X <= room
	}
	if fits(v.full) {
		return v.full
	}
	letters := []rune(v.full)
	short := func(n int) string { // With n letters at each side.
		return string(letters[:n]) + "…" + string(letters[len(letters)-n:])
	}
	return short(max(0, sort.Search(len(letters)/2, func(n int) bool { return !fits(short(n)) })-1))
}

func (v *menuRow) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	u, r := bw.UnitSize(c), b.Bounds()
	if v.item.rule {
		width := max(1, int(c.Scale()))
		vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y+4*u/27), float32(r.Dx()), float32(width), theme.line, false)
	}
	r.Min.Y += v.start
	if v.lit {
		basicwidgetdraw.DrawRoundedRect(c, dst, r, theme.selection.wash, 4*u/27)
	}
	if p := v.item.picture; p != nil {
		scale := pictureScale(c)
		size := p.Bounds().Size().Mul(scale)
		var op ebiten.DrawImageOptions
		op.GeoM.Scale(float64(scale), float64(scale))
		op.GeoM.Translate(float64(r.Min.X+u/3+(v.of.pictures*scale-size.X)/2), float64(r.Min.Y+(r.Dy()-size.Y)/2))
		op.ColorScale.ScaleWithColor(theme.ink)
		dst.DrawImage(p, &op)
	}
	if v.item.checked {
		clr := theme.ink
		if v.item.off {
			clr = theme.faint
		}
		drawIcon(c, dst, "check", r.Min.Add(image.Pt(2*u/9, 2*u/9)), 5*u/9, clr)
	}
}
