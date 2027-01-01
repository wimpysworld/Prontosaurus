package desktop

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"image"
	"image/png"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/dialog"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wimpysworld/Prontosaurus/internal/document"
	"github.com/wimpysworld/Prontosaurus/internal/gallery"
)

// galleryPane is the left pane with the ready-made controls for the screen of
// the open file.
type galleryPane struct {
	guigui.DefaultWidget
	ring bool

	from   picker // The set that shows.
	search entry
	view   scroller
	list   tiles
	note   bw.Text // In place of the tiles.
	reset  control

	// The foot. On a narrow pane, add is below the others.
	insert, add, take, give, remove control

	wraps bool
	lines [2]int // The y of the lines above the tiles and above the foot.
}

func (v *galleryPane) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteInt(v.lines[0])
	k.WriteInt(v.lines[1])
}

func (v *galleryPane) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.from)
	v.from.ring = v.ring
	v.from.set(v.list.names, slices.Index(v.list.names, v.list.from), func(i int) {
		v.list.from = v.list.names[i]
		v.search.view.text.ForceSetValue("") // A search shows all sets.
	})
	a.AddWidget(&v.search)
	v.search.hint, v.search.icon = "Search all sets", "search"
	v.search.SetVerticalAlign(bw.VerticalAlignMiddle)
	v.search.OnHandleButtonInput(func(*guigui.Context, *guigui.WidgetBounds) guigui.HandleInputResult {
		return guigui.HandleInputResult{}
	})
	v.view.content, v.list.ring = &v.list, v.ring
	if v.empty() {
		a.AddWidget(&v.note)
		a.AddWidget(&v.reset)
	} else {
		a.AddWidget(&v.view)
	}
	setText(&v.note, "No items match.", theme.ink, 1, true)
	v.note.SetHorizontalAlign(bw.HorizontalAlignCenter)
	v.reset.text = "Clear the search"
	v.reset.act = func() {
		v.search.view.text.ForceSetValue("")
		c.SetFocused(&v.search, true) // The button goes away.
	}

	v.insert.text, v.insert.primary = "Insert", !v.insert.off // The text of a disabled control is faint.
	v.add.text = "Add to gallery"
	v.take.icon, v.give.icon, v.remove.icon = "import", "export", "trash"
	v.take.flat, v.give.flat, v.remove.flat = true, true, true
	for _, w := range append(v.foot(), &v.reset) {
		w.ring = v.ring
		if w != &v.reset {
			a.AddWidget(w)
		}
	}
	return nil
}

func (v *galleryPane) empty() bool { return len(v.list.shown) == 0 && v.list.query != "" }

// foot returns the controls of the foot in the order that they show.
func (v *galleryPane) foot() []*control {
	if v.wraps {
		return []*control{&v.insert, &v.take, &v.give, &v.remove, &v.add}
	}
	return []*control{&v.insert, &v.add, &v.take, &v.give, &v.remove}
}

// stops returns the widgets in the order that Tab visits them. A disabled one is
// there too, because Remove must keep the focus after its item is gone.
func (v *galleryPane) stops() []guigui.Widget {
	stops := []guigui.Widget{&v.from, &v.search, &v.list}
	if v.empty() {
		stops[2] = &v.reset
	}
	for _, w := range v.foot() {
		stops = append(stops, w)
	}
	return stops
}

func (v *galleryPane) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u, r, room := bw.UnitSize(c), b.Bounds(), ringRoom(c)
	side, gap := u/3, 2*u/9
	top := image.Rect(r.Min.X+side, r.Min.Y+gap, r.Max.X-side, r.Min.Y+gap+u)
	l.LayoutWidget(&v.from, top.Inset(-room))
	top = top.Add(image.Pt(0, u+gap))
	l.LayoutWidget(&v.search, top)

	width := func(w *control) int {
		_, _, _, width := w.place(c, image.Rectangle{})
		return width
	}
	put := func(w *control, x, y int) { // The left edge.
		l.LayoutWidget(w, image.Rect(x, y, x+width(w), y+u).Inset(-room))
	}
	tools := 3*u + 2*(u/9)
	v.wraps = width(&v.insert)+width(&v.add)+tools+2*gap > r.Dx()-2*side
	y := r.Max.Y - side - u
	at := image.Pt(r.Min.X+side+width(&v.insert)+gap, y)
	if v.wraps {
		at.X = r.Min.X + side
		y -= u + gap
	}
	put(&v.insert, r.Min.X+side, y)
	put(&v.add, at.X, at.Y)
	x := r.Max.X - side - tools
	for _, w := range []*control{&v.take, &v.give, &v.remove} {
		put(w, x, y)
		x += u + u/9
	}

	line := lineWidth(c)
	v.lines = [2]int{top.Max.Y + gap, y - side - line}
	r.Min.Y, r.Max.Y = v.lines[0]+line, v.lines[1]
	l.LayoutWidget(&v.view, r)
	r = r.Inset(u / 2)
	r.Max.Y = r.Min.Y + v.note.Measure(c, guigui.FixedWidthConstraints(r.Dx())).Y
	l.LayoutWidget(&v.note, r)
	put(&v.reset, r.Min.X+(r.Dx()-width(&v.reset))/2, r.Max.Y+gap)
}

func (v *galleryPane) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	r := b.Bounds()
	for _, y := range v.lines {
		fillRect(dst, image.Rect(r.Min.X, y, r.Max.X, y+lineWidth(c)), theme.line)
	}
}

// tiles is the list of the items, under the headings of their categories.
type tiles struct {
	guigui.DefaultWidget
	sets   []gallery.Set  // The supplied items for every screen.
	own    []gallery.Item // The person made or imported them.
	turn   int            // Grows with each change of own.
	scroll *scroller
	ring   bool
	off    bool // Nothing can go in the document now.
	held   *held
	insert func() // Inserts the chosen item.

	view              // What shows now.
	names    []string // The sets for the remote, and then mine.
	from     string   // The chosen set, one of names.
	sections []section
	shown    []*gallery.Item // Those of all sections.
	chosen   *gallery.Item   // It can be one that does not show.
	pictures map[*gallery.Item]*ebiten.Image
	over     int   // The index of the tile at the pointer, or -1.
	until    int64 // A press up to this tick is a double-click.

	// From the corner of the list, in the order of sections and of shown.
	heads  []image.Rectangle
	places []image.Rectangle
	hint   image.Rectangle
	height int

	texts       pool[*bw.Text] // The headings, note, and then the names of the tiles in view.
	note        *bw.Text       // In place of the own items. Nil when there are some.
	first, last int            // The tiles in view.
	built       int            // The value of first at the last Build.
}

// view is what the person sees. The list scrolls to its start after a change.
type view struct {
	screen  gallery.Screen
	classic bool
	set     string
	query   string // A search shows the items of all sets.
}

type section struct {
	name  string
	items []*gallery.Item
}

// mine is the set of the person. It can hold items of another person.
const mine = "My items"

const noItems = "You have no items of your own for this screen yet. Select a control with an image, and choose “Add to gallery”."

const noGallery = "The gallery holds no items for this kind of remote yet."

// setOwn replaces the items of the person, and keeps the choice.
func (v *tiles) setOwn(own []gallery.Item) {
	if reflect.DeepEqual(own, v.own) {
		return
	}
	if v.isOwn() {
		now := *v.chosen
		v.chosen = nil
		if n := slices.IndexFunc(own, func(i gallery.Item) bool { return reflect.DeepEqual(i, now) }); n >= 0 {
			v.chosen = &own[n]
		}
	}
	for item, picture := range v.pictures {
		picture.Deallocate()
		delete(v.pictures, item)
	}
	v.own = own
	v.turn++
}

// isOwn reports whether the person made the chosen item.
func (v *tiles) isOwn() bool {
	for n := range v.own {
		if &v.own[n] == v.chosen {
			return true
		}
	}
	return false
}

// update finds the items to show.
func (v *tiles) update(screen gallery.Screen, classic bool, query string) {
	v.names = nil
	for n := range v.sets {
		if v.sets[n].Fits(screen, classic) {
			v.names = append(v.names, v.sets[n].Name)
		}
	}
	v.names = append(v.names, mine)
	// Without a file, there is only mine, and that is not a choice of the person.
	if !v.view.screen.Known() || !slices.Contains(v.names, v.from) {
		v.from = v.names[0]
	}
	if now := (view{screen, classic, v.from, query}); now != v.view {
		v.view = now
		v.scroll.reset()
	}
	v.sections, v.shown = nil, nil
	lower := strings.ToLower(query)
	add := func(set string, items []gallery.Item) {
		if query == "" && set != v.from {
			return
		}
		for n := range items {
			i := &items[n]
			if i.Screen != screen || !strings.Contains(strings.ToLower(i.Name+"\n"+i.Category+"\n"+set), lower) {
				continue
			}
			name := cmp.Or(i.Category, mine)
			if query != "" && name != set {
				name = set + " · " + name
			}
			at := slices.IndexFunc(v.sections, func(s section) bool { return s.name == name })
			if at < 0 {
				at = len(v.sections)
				v.sections = append(v.sections, section{name: name})
			}
			v.sections[at].items = append(v.sections[at].items, i)
		}
	}
	for n := range v.sets {
		if v.sets[n].Fits(screen, classic) {
			add(v.sets[n].Name, v.sets[n].Items)
		}
	}
	add(mine, v.own)
	for _, s := range v.sections {
		v.shown = append(v.shown, s.items...)
	}
	if query == "" && len(v.sections) == 0 {
		v.sections = []section{{name: mine}}
	}
}

// at returns the index of the chosen tile, or -1.
func (v *tiles) at() int { return slices.Index(v.shown, v.chosen) }

func (v *tiles) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteString(string(v.screen))
	k.WriteString(v.from)
	k.WriteString(v.query)
	k.WriteInt(v.turn)
	k.WriteInt(v.at())
	k.WriteInt(v.first)
	k.WriteInt(v.last)
	k.WriteBool(v.ring)
}

func (v *tiles) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	v.texts.used = 0
	add := func(value string, bold bool) *bw.Text {
		t := v.texts.next()
		a.AddWidget(t)
		c.SetPassthrough(t, true)
		t.SetMultiline(false)
		setText(t, value, theme.subtle, smallText, bold)
		t.SetWrapMode(bw.WrapModeNone)
		t.SetHorizontalAlign(bw.HorizontalAlignStart)
		t.SetVerticalAlign(bw.VerticalAlignMiddle)
		return t
	}
	for _, s := range v.sections {
		add(s.name, true).SetEllipsisString("…")
		add(strconv.Itoa(len(s.items)), false)
	}
	v.note = nil
	if n := len(v.sections); n > 0 && len(v.sections[n-1].items) == 0 {
		text := noItems
		if !v.screen.Known() {
			text = noGallery
		}
		v.note = add(text, false)
		v.note.SetMultiline(true)
		v.note.SetWrapMode(bw.WrapModeNormal)
		v.note.SetVerticalAlign(bw.VerticalAlignTop)
	}
	v.built = v.first
	for i := v.first; i < min(v.last, len(v.shown)); i++ {
		t := add(v.shown[i].Name, false)
		setText(t, t.Value(), theme.ink, smallText, false)
		t.SetHorizontalAlign(bw.HorizontalAlignCenter)
		t.SetEllipsisString("…")
	}
	return nil
}

// Measure also finds the place of each tile.
func (v *tiles) Measure(c *guigui.Context, constraints guigui.Constraints) image.Point {
	width, _ := constraints.FixedWidth()
	u := bw.UnitSize(c)
	side, gap, tile := u/3, 2*u/9, image.Pt(88*u/27, 77*u/27)
	columns := max(1, (width-2*side+gap)/(tile.X+gap))
	v.heads, v.places, v.height = v.heads[:0], v.places[:0], 0
	for _, s := range v.sections {
		v.heads = append(v.heads, image.Rect(side, v.height, width-side, v.height+u))
		v.height += u
		for i := range s.items {
			at := image.Pt(side+i%columns*(tile.X+gap), v.height+i/columns*(tile.Y+gap))
			v.places = append(v.places, image.Rectangle{Min: at, Max: at.Add(tile)})
		}
		v.height += (len(s.items) + columns - 1) / columns * (tile.Y + gap)
	}
	if v.note != nil {
		v.hint = image.Rect(side, v.height, width-side, v.height)
		v.hint.Max.Y += v.note.Measure(c, guigui.FixedWidthConstraints(v.hint.Dx())).Y
		v.height = v.hint.Max.Y + gap
	}
	return image.Pt(width, v.height)
}

func (v *tiles) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u, corner, seen, next := bw.UnitSize(c), b.Bounds().Min, b.VisibleBounds(), 0
	put := func(r image.Rectangle) {
		if next < v.texts.used {
			l.LayoutWidget(v.texts.all.At(next), r.Add(corner))
			next++
		}
	}
	for _, r := range v.heads {
		if next >= v.texts.used {
			break
		}
		name := r
		name.Max.X = min(r.Max.X-u, r.Min.X+v.texts.all.At(next).Measure(c, guigui.Constraints{}).X) // The number needs room.
		r.Min.X = name.Max.X + 2*u/9
		put(name)
		put(r)
	}
	if v.note != nil {
		put(v.hint)
	}
	for i := v.built; i < len(v.places); i++ {
		r := v.places[i]
		r.Max.Y -= 6 * u / 27
		r.Min.Y = r.Max.Y - 18*u/27
		r.Min.X, r.Max.X = r.Min.X+u/27, r.Max.X-u/27
		put(r)
	}

	v.first, v.last = 0, 0
	for i, r := range v.places {
		if r = r.Add(corner); r.Max.Y <= seen.Min.Y {
			v.first = i + 1
		} else if r.Min.Y < seen.Max.Y {
			v.last = i + 1
		}
	}
}

// atCursor returns the index of the tile at the pointer, or -1.
func (v *tiles) atCursor(b *guigui.WidgetBounds) int {
	if !b.IsHitAtCursor() {
		return -1
	}
	p := image.Pt(ebiten.CursorPosition()).Sub(b.Bounds().Min)
	return slices.IndexFunc(v.places, p.In)
}

func (v *tiles) Tick(_ *guigui.Context, b *guigui.WidgetBounds) error {
	if over := v.atCursor(b); over != v.over {
		v.over = over
		guigui.RequestRedraw(v)
	}
	return nil
}

func (v *tiles) CursorShape(_ *guigui.Context, b *guigui.WidgetBounds) (ebiten.CursorShapeType, bool) {
	return ebiten.CursorShapePointer, v.atCursor(b) >= 0
}

func (v *tiles) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	cursor := image.Pt(ebiten.CursorPosition())
	if h := v.held; h.item != nil {
		// The canvas comes first and takes a drop, so this one is at another place.
		if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
			*h = held{}
		} else if far := cursor.Sub(h.from); max(far.X, -far.X, far.Y, -far.Y) >= margin(c) {
			h.moves, v.until = true, 0
		}
		return guigui.HandleInputByWidget(v)
	}
	if !b.IsHitAtCursor() || !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		return guigui.HandleInputResult{}
	}
	c.SetFocused(v, true)
	i := v.atCursor(b)
	if i < 0 || i >= len(v.shown) {
		return guigui.HandleInputByWidget(v)
	}
	again := v.chosen == v.shown[i] && ebiten.Tick() <= v.until
	v.choose(i)
	v.until = ebiten.Tick() + 30
	switch {
	case v.off:
	case again:
		v.until = 0
		v.insert()
	default:
		*v.held = held{item: v.chosen, picture: v.picture(v.chosen), from: cursor}
	}
	return guigui.HandleInputByWidget(v)
}

// choose selects a tile and brings it into view.
func (v *tiles) choose(i int) {
	v.chosen = v.shown[i]
	if i < len(v.places) {
		v.scroll.show(v.places[i], v.places[i].Dy()/3) // The heading of the first row fits too.
	}
}

// HandleButtonInput moves the choice with the arrow keys, and inserts it with
// Enter.
func (v *tiles) HandleButtonInput(*guigui.Context, *guigui.WidgetBounds) guigui.HandleInputResult {
	if v.held.item != nil { // No command can change what the pointer holds.
		if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
			*v.held = held{}
		}
		return guigui.HandleInputByWidget(v)
	}
	for _, key := range []ebiten.Key{ebiten.KeyControl, ebiten.KeyAlt, ebiten.KeyMeta} {
		if ebiten.IsKeyPressed(key) { // The key belongs to a command.
			return guigui.HandleInputResult{}
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter) {
		if !v.off && v.at() >= 0 {
			v.insert()
		}
		return guigui.HandleInputByWidget(v)
	}
	by, ok := arrowKey()
	if !ok {
		return guigui.HandleInputResult{}
	}
	if to := v.next(by); to >= 0 {
		v.choose(to)
	}
	return guigui.HandleInputByWidget(v)
}

// next returns the index of the tile beside the chosen one, or -1. Up and Down
// go to the nearest tile of another row.
func (v *tiles) next(by image.Point) int {
	at, n := v.at(), min(len(v.shown), len(v.places))
	switch {
	case n == 0:
		return -1
	case at < 0:
		return 0
	case by.X != 0:
		return min(max(at+by.X, 0), n-1)
	}
	from, best, least := v.places[at].Min, -1, image.Point{}
	for i, r := range v.places[:n] {
		way := r.Min.Sub(from)
		way.X, way.Y = max(way.X, -way.X), way.Y*by.Y
		if way.Y > 0 && (best < 0 || way.Y < least.Y || way.Y == least.Y && way.X < least.X) {
			best, least = i, way
		}
	}
	return best
}

// picture returns the normal image of an item.
func (v *tiles) picture(i *gallery.Item) *ebiten.Image {
	picture := v.pictures[i]
	if picture == nil {
		img, err := png.Decode(bytes.NewReader(i.Normal))
		if err != nil { // The gallery checks each image, so this does not happen.
			img = image.NewGray(image.Rect(0, 0, 1, 1))
		}
		if v.pictures == nil {
			v.pictures = map[*gallery.Item]*ebiten.Image{}
		}
		picture = ebiten.NewImageFromImage(img)
		v.pictures[i] = picture
	}
	return picture
}

func (v *tiles) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	u, radius, at := bw.UnitSize(c), 2*bw.UnitSize(c)/9, v.at()
	for i := v.first; i < min(v.last, len(v.shown), len(v.places)); i++ {
		r := v.places[i].Add(b.Bounds().Min)
		surface, edge, width := theme.paper, theme.edge, 1.0
		switch i {
		case at:
			surface, edge, width = theme.selection.wash, theme.selection.fill, 2
		case v.over:
			surface = theme.rowHover
		}
		basicwidgetdraw.DrawRoundedRect(c, dst, r, surface, radius)
		border(c, dst, r, edge, radius, width)
		if i == at && v.ring && c.IsFocused(v) {
			border(c, dst, r.Inset(-ringRoom(c)), theme.selection.fill, radius+ringRoom(c), 2)
		}

		picture := v.picture(v.shown[i])
		size, room := picture.Bounds().Size(), image.Pt(72*u/27, 44*u/27)
		var op ebiten.DrawImageOptions
		scale := float64(min(room.X/size.X, room.Y/size.Y, 2*max(1, int(c.DeviceScale()))))
		if scale == 0 { // It is larger than the tile.
			scale = min(float64(room.X)/float64(size.X), float64(room.Y)/float64(size.Y))
			op.Filter = ebiten.FilterLinear
		}
		wide, high := int(scale*float64(size.X)), int(scale*float64(size.Y))
		op.GeoM.Scale(scale, scale)
		op.GeoM.Translate(float64(r.Min.X+(r.Dx()-wide)/2), float64(r.Min.Y+6*u/27+(room.Y-high)/2))
		dst.DrawImage(picture, &op)
	}
}

// held is an item that the pointer holds.
type held struct {
	item    *gallery.Item // Nil for none.
	picture *ebiten.Image
	from    image.Point // The place of the press.
	moves   bool        // The pointer went far enough for a drag.
	over    bool        // The pointer is over the canvas.
	drops   bool        // It is over the panel, so a release inserts the item.
	at      image.Point // The corner of the item on the panel, in native pixels.
}

func (h *held) bounds() image.Rectangle {
	return image.Rectangle{Min: h.at, Max: h.at.Add(h.picture.Bounds().Size())}
}

func (h *held) writeState(k *guigui.StateKeyWriter) {
	k.WriteBool(h.over)
	k.WriteBool(h.drops)
	k.WriteInt(h.at.X)
	k.WriteInt(h.at.Y)
}

// carry follows the pointer with an item of the gallery, and inserts it after a
// release over the panel.
func (v *screen) carry(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	h, cursor := &v.held, image.Pt(ebiten.CursorPosition())
	h.over = b.IsHitAtCursor()
	h.drops = h.over && cursor.In(v.glass(c, b)) && !v.doc.Shown.IsZero()
	size := h.picture.Bounds().Size()
	h.at = nativePixel(cursor, v.origin(b), v.pixel(c)).Sub(size.Div(2))
	if h.drops { // It must be on the panel completely.
		most := v.doc.Screen.Rect.Size().Sub(size)
		h.at = image.Pt(max(0, min(h.at.X, most.X)), max(0, min(h.at.Y, most.Y)))
	}
	if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) || !h.drops {
		return guigui.HandleInputResult{} // The gallery ends a drag to another place.
	}
	item, at := h.item, h.at
	*h = held{}
	v.drop(item, at)
	return guigui.HandleInputByWidget(v)
}

func (v *screen) drawHeld(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	h := &v.held
	if !h.over {
		return
	}
	r, line := scaled(h.bounds(), v.origin(b), v.pixel(c)), margin(c)/4
	var op ebiten.DrawImageOptions
	op.GeoM.Scale(float64(v.pixel(c)), float64(v.pixel(c)))
	op.GeoM.Translate(float64(r.Min.X), float64(r.Min.Y))
	op.ColorScale.ScaleAlpha(0.85)
	dst.DrawImage(h.picture, &op)
	if h.drops {
		outline(dst, r.Inset(-line), theme.paper, line)
		outline(dst, r.Inset(-3*line), theme.selection.fill, 2*line)
	}
}

// buildGallery connects the pane to the window.
func (w *window) buildGallery(c *guigui.Context) {
	v := &w.gallery
	v.ring, v.search.command = w.ring, w.command
	list, screen := &v.list, &w.canvas.screen
	list.scroll, list.held = &v.view, &screen.held
	list.update(w.doc.GalleryScreen(), w.forClassic(), v.search.Value())
	insert := w.insertState()
	list.off = insert.off
	list.insert = func() { w.change(func() error { return w.doc.InsertItem(*list.chosen, nil) }) }
	screen.drop = func(item *gallery.Item, at image.Point) {
		w.change(func() error { return w.doc.InsertItem(*item, &at) })
		if w.focus == nil { // The arrow keys can now move the control.
			w.focus = screen
		}
	}
	if !insert.off && list.at() < 0 {
		insert = commandState{off: true, why: "Select an item first."}
	}
	v.insert.off, v.insert.hint, v.insert.act = insert.off, insert.why, list.insert
	for id, t := range map[commandID]*control{cmdAddToGallery: &v.add, cmdImportGallery: &v.take, cmdExportGallery: &v.give} {
		s := w.state(c, id)
		t.off, t.act = s.off, func() { w.run(c, id) }
		t.hint, t.keys = s.hint(c, id)
	}
	v.remove.off, v.remove.act = w.previews() || !list.isOwn() || list.at() < 0, w.removeItem
	v.remove.hint = "Delete the item"
	if w.previews() {
		v.remove.hint = "Stop the preview first."
	} else if v.remove.off {
		v.remove.hint = "Select one of your own items first."
	}
}

// insertState returns whether an item can go in the document now.
func (w *window) insertState() commandState {
	switch {
	case w.previews():
		return commandState{off: true, why: "Stop the preview first."}
	case w.whyNot("") != "":
		return commandState{off: true, why: w.whyNot("")}
	case w.doc.Shown.IsZero():
		return commandState{off: true, why: "Show a " + w.doc.Traits().PanelWord + " first."}
	}
	return commandState{}
}

// addToGalleryState returns whether the selection can go in the gallery. The file
// can be read-only.
func (w *window) addToGalleryState() commandState {
	control := w.doc.Selected()
	switch {
	case w.doc.File().IsZero():
		return commandState{off: true, why: "No file is open."}
	case !w.doc.GalleryScreen().Known():
		return commandState{off: true, why: noGallery}
	case control.IsZero():
		return commandState{off: true, why: "Select one control first."}
	case !w.doc.HasImage(control, false):
		return commandState{off: true, why: "This control has no image. Use Copy or Duplicate for it."}
	}
	return commandState{}
}

// showLeft shows the structure or the gallery in the left pane.
func (w *window) showLeft(inGallery bool) {
	if !w.settle() { // A rename can be open.
		return
	}
	w.leftOff, w.inGallery, w.focus = false, inGallery, &w.structure.tree
	if inGallery {
		w.focus = &w.gallery.search
		if err := w.readGallery(); err != nil {
			w.notice = galleryFailure("read", "the gallery", err, false)
		}
	}
}

// readGallery reads the items of the person.
func (w *window) readGallery() error {
	path, err := w.galleryPath()
	if err != nil {
		return err
	}
	own, err := gallery.Load(path)
	if err == nil {
		w.gallery.list.setOwn(own)
	}
	return err
}

func (w *window) galleryPath() (string, error) {
	return filepath.Join(filepath.Dir(w.settings), "gallery.json"), w.noSettings
}

// changeGallery changes the items of the person, and reports whether it could. It
// reads the file again first, so that two open windows keep the items of both.
func (w *window) changeGallery(change func(own []gallery.Item) []gallery.Item) bool {
	err := w.readGallery()
	read := err == nil
	if read {
		var path string
		own := change(w.gallery.list.own)
		if path, err = w.galleryPath(); err == nil {
			err = gallery.Save(path, own)
		}
		if err == nil {
			w.gallery.list.setOwn(own)
			return true
		}
	}
	w.notice = galleryFailure("change", "the gallery", err, read)
	return false
}

// galleryFailure makes the message about a gallery file. saving says that the
// file could not be written.
func galleryFailure(verb, name string, err error, saving bool) notice {
	m := document.Explain(err, false)
	if saving && m.Detail != "" { // It is a problem of the disk. The rest is about a configuration.
		reason, _, _ := strings.Cut(document.Explain(err, true).Text, ". ")
		m.Text = strings.TrimSuffix(reason, ".") + "."
	}
	return failure(verb, name, m)
}

// addItems puts items in the gallery, except those that are there.
func (w *window) addItems(items []gallery.Item) {
	added := 0
	if !w.changeGallery(func(own []gallery.Item) []gallery.Item {
		all := gallery.Merge(own, items)
		added = len(all) - len(own)
		return all
	}) {
		return
	}
	w.notice = notice{}
	switch {
	case added == 1:
		own := w.gallery.list.own
		w.message = fmt.Sprintf("Added %s to the gallery", own[len(own)-1].Name)
	case added > 1:
		w.message = fmt.Sprintf("Added %d items to the gallery", added)
	case len(items) == 0:
		w.message = "The file has no items"
	default:
		w.message = "The gallery has this already"
	}
	if len(items) > 0 {
		w.gallery.list.from = mine
		w.gallery.search.view.text.ForceSetValue("")
	}
}

func (w *window) addToGallery() {
	if !w.settle() {
		return
	}
	item, err := w.doc.GalleryItem()
	if err != nil {
		w.notice = galleryFailure("change", "the gallery", err, false)
		return
	}
	w.addItems([]gallery.Item{item})
}

// removeItem deletes the chosen item after a question.
func (w *window) removeItem() {
	item := *w.gallery.list.chosen
	w.question.askRemove(1, "gallery item", item.Name, nil, func() {
		if w.changeGallery(func(own []gallery.Item) []gallery.Item {
			return slices.DeleteFunc(slices.Clone(own), func(o gallery.Item) bool { return reflect.DeepEqual(o, item) })
		}) {
			w.message = fmt.Sprintf("Deleted %s from the gallery", item.Name)
		}
	})
	w.question.effect = "Undo does not bring it back. The configuration does not change."
}

// importGallery adds the items of a gallery file, or an image as a symbol.
func (w *window) importGallery() {
	chooser := dialog.File().Title("Import into the gallery").
		Filter("Galleries and images (*.json, *.png, *.bmp)", "json", "JSON", "png", "PNG", "bmp", "BMP").Filter("All files", "*")
	screen := w.doc.GalleryScreen()
	w.load("read", choose(chooser.Load), func(path string) (func(), error) {
		var items []gallery.Item
		var err error
		switch strings.ToLower(filepath.Ext(path)) {
		case ".png", ".bmp":
			items = make([]gallery.Item, 1)
			items[0], err = document.ImageItem(path, screen)
		default:
			items, err = gallery.Load(path)
		}
		return func() { w.addItems(items) }, err
	})
}

// exportGallery writes the items of the person for all screens.
func (w *window) exportGallery() {
	from, err := w.galleryPath()
	if err != nil {
		w.notice = galleryFailure("read", "the gallery", err, false)
		return
	}
	chooser := dialog.File().Title("Export your gallery items").SetStartFile("my-gallery.json").
		Filter("Galleries (*.json)", "json", "JSON").Filter("All files", "*")
	w.load("write", choose(chooser.Save), func(to string) (func(), error) {
		items, err := gallery.Load(from)
		read := err == nil
		if read && len(items) == 0 { // Another window can remove them.
			err = errors.New("you have no items of your own")
		}
		if err == nil {
			err = gallery.Save(to, items)
		}
		return func() {
			if err != nil {
				w.notice = galleryFailure("write", filepath.Base(to), err, read)
				return
			}
			w.notice, w.message = notice{}, "Exported your items to "+filepath.Base(to)
		}, nil
	})
}
