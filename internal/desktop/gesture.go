package desktop

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"slices"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

// marks is what the person can show on the panel, and what a drag snaps to.
type marks struct {
	borders, grid          bool
	step                   int // Of the grid, in native pixels.
	snapsGrid, snapsGuides bool
}

type pressKind int

const (
	pressNone pressKind = iota
	pressControl
	pressHandle
	pressBand   // The selection rectangle.
	pressButton // In the preview.
	pressKey    // In the preview, a hard key.
)

// press is what the pointer does on the canvas while its button is down.
type press struct {
	kind   pressKind
	from   image.Point // From the corner of the canvas, in device pixels.
	moves  bool        // The pointer went far enough for a drag.
	file   document.ID
	before uint64 // The state of the document before the press.
	edits  uint64 // The last state that the press made. Any other edit ends the press.

	index  int         // The control under the pointer, or the key for pressKey.
	handle image.Point // As moves takes it.

	// From the start of the drag.
	lead    document.ID // One of the roots. The others keep their distance from it.
	stored  image.Point // The position of lead.
	bounds  image.Rectangle
	others  []image.Rectangle // What a guide can meet.
	guides  []guide
	band    image.Rectangle // From the corner of the canvas, in device pixels.
	present []int           // The selection that a band with Shift adds to.
}

// writeState writes what Draw shows of the marks and of the press.
func (v *screen) writeState(k *guigui.StateKeyWriter) {
	k.WriteBool(v.marks.borders)
	k.WriteBool(v.marks.grid)
	k.WriteInt(v.marks.step)
	v.held.writeState(k)
	p := &v.press
	k.WriteInt(int(p.kind))
	k.WriteBool(p.moves)
	for _, n := range []int{p.band.Min.X, p.band.Min.Y, p.band.Max.X, p.band.Max.Y} {
		k.WriteInt(n)
	}
	for _, g := range p.guides {
		k.WriteInt(g.at)
		k.WriteBool(g.upright)
		k.WriteBool(g.far)
	}
}

// dragKeys reports whether the keys are down that copy at the start of a drag,
// and that turn the snapping off.
func dragKeys(c *guigui.Context) (copies, free bool) {
	if c.KeyBindingMode() == guigui.KeyBindingModeCommand {
		return ebiten.IsKeyPressed(ebiten.KeyAlt), ebiten.IsKeyPressed(ebiten.KeyMeta)
	}
	return ebiten.IsKeyPressed(ebiten.KeyControl), ebiten.IsKeyPressed(ebiten.KeyAlt)
}

// begin takes a press of the left button.
func (v *screen) begin(c *guigui.Context, b *guigui.WidgetBounds) {
	c.SetFocused(v, true) // This commits an entry, so it comes before the selection.
	if v.try != nil {
		v.hold(c, b)
		return
	}
	at := image.Pt(ebiten.CursorPosition())
	from := at.Sub(b.Bounds().Min)
	p := press{from: from, index: controlAt(v.doc.Controls, at, v.origin(b), v.pixel(c))}
	shift, handle, onHandle := ebiten.IsKeyPressed(ebiten.KeyShift), image.Point{}, false
	if !shift {
		handle, onHandle = v.handleAt(c, from)
	}
	key := v.keyAtCursor(c, b)
	switch {
	case onHandle:
		if !v.doc.Settled() {
			return
		}
		p.kind, p.handle = pressHandle, handle
	case key >= 0:
		v.pickKey(&v.keys[key])
		return
	case p.index < 0:
		if shift && !v.doc.Settled() || !shift && !v.pick(-1) {
			return
		}
		p.kind, p.present = pressBand, v.chosen()
	case shift:
		v.doc.ToggleControl(p.index)
		v.picked()
		return
	case slices.Contains(v.chosen(), p.index):
		if !v.doc.Settled() {
			return
		}
		p.kind = pressControl
	default:
		if !v.pick(p.index) {
			return
		}
		p.kind = pressControl
	}
	v.doc.EndDrag() // The arrow keys can have made the last step.
	p.file, p.before, p.edits = v.doc.File(), v.doc.Edits, v.doc.Edits
	v.press = p
}

// chosen returns the indexes of the selected controls.
func (v *screen) chosen() []int { return v.doc.SelectedControls() }

// follow runs in each tick of a press.
func (v *screen) follow(c *guigui.Context, b *guigui.WidgetBounds) {
	p := &v.press
	if p.file != v.doc.File() || p.edits != v.doc.Edits {
		v.press = press{}
		return
	}
	if p.kind == pressButton || p.kind == pressKey {
		if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
			v.letGo(c, b)
		}
		return
	}
	if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		if p.kind == pressControl && !p.moves && len(v.chosen()) > 1 {
			v.pick(p.index)
		}
		v.end()
		return
	}
	at := image.Pt(ebiten.CursorPosition()).Sub(b.Bounds().Min)
	if !p.moves {
		// A click that is not quite still must not move the control.
		far := at.Sub(p.from)
		if max(far.X, -far.X, far.Y, -far.Y) < margin(c) || !v.start(c) {
			return
		}
	}
	if p.kind == pressBand {
		v.stretch(c, at)
		return
	}
	pixel := v.pixel(c)
	v.drag(c, nativePixel(at, v.corner, pixel).Sub(nativePixel(p.from, v.corner, pixel)))
}

// end ends a press and keeps what it did.
func (v *screen) end() {
	p := v.press
	v.press, v.held = press{}, held{}
	if p.kind == pressNone || p.file != v.doc.File() || p.edits != v.doc.Edits {
		return
	}
	if p.moves && p.kind == pressControl {
		if at, _ := v.doc.Bounds(p.lead); at == p.stored && p.edits != p.before {
			v.takeBack() // Copies on their originals are of no use.
			return
		}
	}
	v.doc.EndDrag()
}

// start finds out what a drag moves, and reports whether it can.
func (v *screen) start(c *guigui.Context) bool {
	if v.press.kind == pressBand {
		v.press.moves = true
		return true
	}
	if !v.doc.Movable() {
		return false
	}
	if copies, _ := dragKeys(c); copies && v.press.kind == pressControl {
		p := v.press
		v.change(v.doc.DuplicateInPlace) // An edit of the window ends the press.
		if v.doc.Edits == p.edits {
			return false
		}
		p.edits = v.doc.Edits
		v.press = p
	}
	roots := v.doc.Roots()
	if len(roots) == 0 {
		return false
	}
	p := &v.press
	p.lead = v.record(roots[0])
	if p.lead.IsZero() {
		return false
	}
	p.stored, _ = v.doc.Bounds(p.lead)
	p.bounds, p.others, p.moves = v.around(roots), v.still(), true
	return true
}

// record returns the ID of a control of the shown panel, or zero.
func (v *screen) record(i int) document.ID {
	if len(v.chosen()) == 1 {
		return v.doc.Selected()
	}
	// The lines of the structure name each control.
	shown := func(p document.Part) bool {
		return p == document.Part{} || p.Device == v.doc.Device && (p.Panel.IsZero() || p.Panel == v.doc.Shown)
	}
	for _, n := range v.doc.Tree(shown, "") {
		if n.Index == i && n.Part.Panel == v.doc.Shown && n.Part.Device == v.doc.Device {
			return n.Part.Control
		}
	}
	return document.ID{}
}

// around returns the space that controls cover on the panel.
func (v *screen) around(indexes []int) image.Rectangle {
	r := v.doc.Controls[indexes[0]].Bounds
	for _, i := range indexes[1:] { // Union would leave out a control without a size.
		o := v.doc.Controls[i].Bounds
		r.Min = image.Pt(min(r.Min.X, o.Min.X), min(r.Min.Y, o.Min.Y))
		r.Max = image.Pt(max(r.Max.X, o.Max.X), max(r.Max.Y, o.Max.Y))
	}
	return r
}

// still returns the screen and each visible control that a drag does not move.
func (v *screen) still() []image.Rectangle {
	chosen, all, inside := v.chosen(), []image.Rectangle{v.doc.Screen.Rect}, -1
	for i, control := range v.doc.Controls {
		if inside >= 0 && control.Depth > inside {
			continue
		}
		inside = -1
		if slices.Contains(chosen, i) {
			inside = control.Depth
		} else if !control.Visible.Empty() {
			all = append(all, control.Bounds)
		}
	}
	return all
}

// drag moves or resizes the selection. by is the way of the pointer from the
// start, so that a snap does not hold the control back.
func (v *screen) drag(c *guigui.Context, by image.Point) {
	p, m, most := &v.press, &v.marks, v.doc.Traits().MaxSize
	step, reach := 0, -1
	if _, free := dragKeys(c); !free && by != (image.Point{}) { // The start is always a place to go back to.
		if m.grid && m.snapsGrid { // Not to points that do not show.
			step = m.step
		}
		if m.snapsGuides {
			reach = 2 * 6 * margin(c) / 4 / v.pixel(c)
		}
	}
	now := p.bounds
	if p.kind == pressHandle {
		by = by.Add(snap(resized(p.bounds, p.handle, by, most), p.handle, p.others, step, reach))
		_ = v.doc.ResizeTo(resized(p.bounds, p.handle, by, most)) // The control stops at the limit.
		now = v.doc.Controls[v.doc.Control].Bounds
	} else {
		by = by.Add(snap(p.bounds.Add(by), p.handle, p.others, step, reach))
		v.doc.Drag(p.lead, p.stored.Add(by))
		at, _ := v.doc.Bounds(p.lead)
		now = now.Add(at.Sub(p.stored))
	}
	p.guides, p.edits = nil, v.doc.Edits
	if reach >= 0 {
		p.guides = guides(now, p.handle, p.others)
	}
}

// stretch selects the controls that are fully inside the selection rectangle.
func (v *screen) stretch(c *guigui.Context, at image.Point) {
	p := &v.press
	p.band = image.Rectangle{Min: p.from, Max: at}.Canon()
	chosen := slices.Clone(p.present)
	for i, control := range v.doc.Controls {
		if !control.Visible.Empty() && scaled(control.Bounds, v.corner, v.pixel(c)).In(p.band) && !slices.Contains(chosen, i) {
			chosen = append(chosen, i)
		}
	}
	if !slices.Equal(chosen, v.chosen()) {
		v.doc.SelectControls(chosen)
		v.picked()
	}
}

// cancel ends a press and takes back what it did.
func (v *screen) cancel() {
	p := v.press
	v.press = press{}
	v.doc.Hold(-1)
	switch {
	case p.file != v.doc.File() || p.edits != v.doc.Edits:
	case p.kind == pressBand:
		v.doc.SelectControls(p.present)
		v.picked()
	case p.edits != p.before:
		v.takeBack()
	}
}

// nudge moves the selection with the arrow keys, or its right and bottom edges.
// The steps until another command are one step of the history.
func (v *screen) nudge(by image.Point, resizes bool) {
	if !v.doc.Settled() {
		return
	}
	if v.resizes != resizes {
		v.doc.EndDrag()
		v.resizes = resizes
	}
	if resizes {
		if v.doc.Resizable() {
			_ = v.doc.ResizeTo(resized(v.doc.Controls[v.doc.Control].Bounds, image.Pt(1, 1), by, v.doc.Traits().MaxSize))
		}
	} else if roots := v.doc.Roots(); len(roots) > 0 && v.doc.Movable() {
		lead := v.record(roots[0])
		at, _ := v.doc.Bounds(lead)
		v.doc.Drag(lead, at.Add(by))
	}
}

// extend adds the next control to the selection. step is 1 or -1.
func (v *screen) extend(c *guigui.Context, step int) {
	n, chosen := len(v.doc.Controls), v.chosen()
	if n == 0 || !v.doc.Settled() {
		return
	}
	at := -1
	if len(chosen) > 0 {
		at = chosen[len(chosen)-1]
	} else if step < 0 {
		at = 0
	}
	for range n {
		at = (at + step + n) % n
		if slices.Contains(chosen, at) {
			continue
		}
		if v.doc.ToggleControl(at); slices.Contains(v.chosen(), at) { // Some have a fixed place.
			v.picked()
			v.bringIntoView(c, scaled(v.doc.Controls[at].Visible, v.corner, v.pixel(c)))
			return
		}
	}
}

func (v *screen) bringIntoView(c *guigui.Context, r image.Rectangle) {
	if !r.Empty() {
		v.scroll.EnsureRectangleVisible(r.Inset(-margin(c)))
	}
}

// openMenu opens the menu of the canvas on a press of the right button.
func (v *screen) openMenu(c *guigui.Context, b *guigui.WidgetBounds) {
	c.SetFocused(v, true)
	at := image.Pt(ebiten.CursorPosition())
	i := controlAt(v.doc.Controls, at, v.origin(b), v.pixel(c))
	if i >= 0 && !slices.Contains(v.chosen(), i) && !v.pick(i) {
		return
	}
	v.menu(at, false)
}

// menuPoint returns the place for a menu that the keyboard opens.
func (v *screen) menuPoint(c *guigui.Context, b *guigui.WidgetBounds) image.Point {
	at, chosen := v.glass(c, b).Min, v.chosen()
	if len(chosen) > 0 && chosen[0] < len(v.doc.Controls) {
		if r := v.doc.Controls[chosen[0]].Visible; !r.Empty() {
			at = scaled(r, at, v.pixel(c)).Max
		}
	}
	return at
}

// handles calls yield with each handle of the selected control and its bounds
// from the corner of the canvas. The far corner comes first, so that a control
// without a size can grow.
func (v *screen) handles(c *guigui.Context, yield func(handle image.Point, r image.Rectangle)) {
	if v.try != nil || !v.doc.Resizable() || v.press.kind == pressControl && v.press.moves {
		return
	}
	u, size := bw.UnitSize(c), bw.UnitSize(c)/3
	r := scaled(v.doc.Controls[v.doc.Control].Bounds, v.corner, v.pixel(c))
	middle := r.Min.Add(r.Max).Div(2)
	xs, ys := [...]int{r.Min.X, middle.X, r.Max.X}, [...]int{r.Min.Y, middle.Y, r.Max.Y}
	for _, h := range []image.Point{{1, 1}, {-1, -1}, {1, -1}, {-1, 1}, {0, -1}, {0, 1}, {-1, 0}, {1, 0}} {
		if h.X == 0 && r.Dx() < u || h.Y == 0 && r.Dy() < u {
			continue
		}
		at := image.Pt(xs[h.X+1]-size/2, ys[h.Y+1]-size/2)
		yield(h, image.Rectangle{Min: at, Max: at.Add(image.Pt(size, size))})
	}
}

// handleAt returns the handle at a position from the corner of the canvas.
func (v *screen) handleAt(c *guigui.Context, at image.Point) (handle image.Point, ok bool) {
	v.handles(c, func(h image.Point, r image.Rectangle) {
		if !ok && at.In(r) {
			handle, ok = h, true
		}
	})
	if ok {
		// The handles of a small control cover it, and it must still move.
		r := scaled(v.doc.Controls[v.doc.Control].Bounds, v.corner, v.pixel(c))
		if u := bw.UnitSize(c); min(r.Dx(), r.Dy()) < u && at.In(r) {
			return image.Point{}, false
		}
	}
	return handle, ok
}

// buildLabel sets the text that shows the position or the size during a drag.
func (v *screen) buildLabel(c *guigui.Context, a *guigui.ChildAdder) {
	p := &v.press
	if v.held.drops {
		v.addLabel(c, a, v.held.at)
		return
	}
	if !p.moves || p.kind == pressBand || p.edits != v.doc.Edits {
		return
	}
	at := image.Point{}
	switch roots := v.doc.Roots(); {
	case p.kind == pressHandle:
		at = v.doc.Controls[v.doc.Control].Bounds.Size()
	case len(roots) == 1: // As the form shows it.
		at, _ = v.doc.Bounds(p.lead)
	case len(roots) > 1:
		at = v.around(roots).Min
	}
	v.addLabel(c, a, at)
}

func (v *screen) addLabel(c *guigui.Context, a *guigui.ChildAdder, at image.Point) {
	format := "%d, %d"
	if v.press.kind == pressHandle {
		format = "%d × %d"
	}
	setText(&v.label, fmt.Sprintf(format, at.X, at.Y), theme.onTone, 0.875, true)
	a.AddWidget(&v.label)
	c.SetPassthrough(&v.label, true)
	v.label.SetHorizontalAlign(bw.HorizontalAlignCenter)
	v.label.SetVerticalAlign(bw.VerticalAlignMiddle)
}

// labelBounds puts the label above the selection, or under it when there is no
// room.
func (v *screen) labelBounds(c *guigui.Context, b *guigui.WidgetBounds) image.Rectangle {
	var r image.Rectangle
	if p := &v.press; v.held.drops {
		r = v.held.bounds()
	} else if roots := v.doc.Roots(); p.moves && p.kind != pressBand && len(roots) > 0 {
		r = v.around(roots)
	} else {
		return image.Rectangle{}
	}
	u := bw.UnitSize(c)
	r = scaled(r, v.origin(b), v.pixel(c))
	size := image.Pt(v.label.Measure(c, guigui.Constraints{}).X+8*u/27, 16*u/27)
	at := image.Pt(r.Min.X, r.Min.Y-8*u/27-size.Y)
	if at.Y < b.VisibleBounds().Min.Y {
		at.Y = r.Max.Y + 8*u/27
	}
	return image.Rectangle{Min: at, Max: at.Add(size)}
}

// patternKey is all that the image of the grid and the borders depends on.
type patternKey struct {
	revision    uint64 // Of the document. Zero without the borders.
	size        image.Point
	pixel, line int
	step        int // Zero without the grid.
	colors      *palette
}

// pattern returns the grid and the borders of the controls as an image. A
// drawing call for each point would be slow.
func (v *screen) pattern(c *guigui.Context) *ebiten.Image {
	key := patternKey{size: v.doc.Screen.Rect.Size(), pixel: v.pixel(c), line: margin(c) / 4, colors: theme}
	if v.marks.grid {
		key.step = v.marks.step
	}
	if v.marks.borders {
		key.revision = v.doc.Revision
	}
	if key.step == 0 && key.revision == 0 {
		return nil
	}
	if v.patterned == key {
		return v.patterns
	}
	img := image.NewRGBA(image.Rectangle{Max: key.size.Mul(key.pixel)})
	fill := func(x, y, w, h int, clr color.Color) {
		draw.Draw(img, image.Rect(x, y, x+w, y+h), image.NewUniform(clr), image.Point{}, draw.Src)
	}
	line := key.line
	if v.marks.borders {
		for _, control := range v.doc.Controls {
			if control.Visible.Empty() {
				continue
			}
			r := scaled(control.Bounds, image.Point{}, key.pixel)
			fill(r.Min.X-line, r.Min.Y-line, r.Dx()+2*line, line, theme.paper)
			fill(r.Min.X-line, r.Max.Y, r.Dx()+2*line, line, theme.paper)
			fill(r.Min.X-line, r.Min.Y, line, r.Dy(), theme.paper)
			fill(r.Max.X, r.Min.Y, line, r.Dy(), theme.paper)
			seen := r.Intersect(img.Rect.Inset(-6 * line)) // A control can be very large.
			for x := seen.Min.X; x < seen.Max.X; x += 6 * line {
				fill(x, r.Min.Y, min(3*line, seen.Max.X-x), line, theme.mode.fill)
				fill(x, r.Max.Y-line, min(3*line, seen.Max.X-x), line, theme.mode.fill)
			}
			for y := seen.Min.Y; y < seen.Max.Y; y += 6 * line {
				fill(r.Min.X, y, line, min(3*line, seen.Max.Y-y), theme.mode.fill)
				fill(r.Max.X-line, y, line, min(3*line, seen.Max.Y-y), theme.mode.fill)
			}
		}
	}
	if key.step > 0 {
		for y := 0; y < img.Rect.Max.Y; y += key.step * key.pixel {
			for x := 0; x < img.Rect.Max.X; x += key.step * key.pixel {
				fill(x, y, line, line, theme.guide.fill)
				fill(x+line, y, line, line, theme.onTone)
			}
		}
	}
	if v.patterns != nil {
		v.patterns.Deallocate()
	}
	v.patterned, v.patterns = key, ebiten.NewImageFromImage(img)
	return v.patterns
}

// drawMarks draws the grid, the borders, the outlines and what a press shows.
func (v *screen) drawMarks(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	line, glass, corner, p := margin(c)/4, v.glass(c, b), b.Bounds().Min, &v.press
	fill := func(r image.Rectangle, clr color.Color) {
		vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), clr, false)
	}
	through := func(clr color.RGBA, alpha uint8) color.Color { return color.NRGBA{clr.R, clr.G, clr.B, alpha} }
	roots := v.doc.Roots()
	if p.kind == pressControl && p.moves {
		for _, i := range roots { // The same as 85% opacity on the canvas.
			fill(scaled(v.doc.Controls[i].Visible, glass.Min, v.pixel(c)), through(theme.paper, 255*15/100))
		}
	}
	if pattern := v.pattern(c); pattern != nil && v.try == nil {
		var op ebiten.DrawImageOptions
		op.GeoM.Translate(float64(glass.Min.X), float64(glass.Min.Y))
		dst.DrawImage(pattern, &op)
	}
	for _, g := range p.guides {
		at := g.at * v.pixel(c) / 2
		if g.far {
			at -= line
		}
		r := glass
		if g.upright {
			r.Min.X += at
			r.Max.X = r.Min.X + line
		} else {
			r.Min.Y += at
			r.Max.Y = r.Min.Y + line
		}
		fill(r, theme.guide.fill)
	}
	around := func(i int, clr color.Color) {
		// The outline is outside the control, so it hides none of its pixels. Two
		// tones show on every colour.
		r := scaled(v.doc.Controls[i].Bounds, glass.Min, v.pixel(c))
		outline(dst, r.Inset(-line), theme.paper, line)
		outline(dst, r.Inset(-3*line), clr, 2*line)
	}
	for _, i := range v.chosen() {
		if i >= len(v.doc.Controls) {
			break
		}
		around(i, theme.selection.fill)
	}
	if p.kind == pressButton {
		around(p.index, theme.mode.fill)
	}
	v.handles(c, func(_ image.Point, r image.Rectangle) {
		fill(r.Add(corner), theme.paper)
		outline(dst, r.Add(corner), theme.selection.fill, 2*line)
	})
	if p.kind == pressBand && p.moves {
		r := p.band.Add(corner)
		fill(r, through(theme.selection.fill, 255*18/100))
		outline(dst, r, theme.selection.fill, line)
	}
	if r := v.labelBounds(c, b); !r.Empty() {
		basicwidgetdraw.DrawRoundedRect(c, dst, r, theme.guide.text, bw.UnitSize(c)/9)
	}
}

// arrowKey returns the way of the arrow key that goes down or repeats now.
func arrowKey() (by image.Point, ok bool) {
	for key, by := range map[ebiten.Key]image.Point{
		ebiten.KeyLeft: {X: -1}, ebiten.KeyRight: {X: 1}, ebiten.KeyUp: {Y: -1}, ebiten.KeyDown: {Y: 1},
	} {
		if repeats(key) {
			return by, true
		}
	}
	return image.Point{}, false
}

func repeats(key ebiten.Key) bool {
	d := inpututil.KeyPressDuration(key)
	return d == 1 || d >= 24 && d%3 == 0
}

// modified reports whether a modifier key is down.
func modified() bool {
	return slices.ContainsFunc([]ebiten.Key{ebiten.KeyShift, ebiten.KeyAlt, ebiten.KeyControl, ebiten.KeyMeta}, ebiten.IsKeyPressed)
}
