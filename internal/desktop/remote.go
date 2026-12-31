package desktop

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wimpysworld/Prontosaurus/internal/document"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
)

// showsRemote reports whether the canvas has something to draw.
func showsRemote(d *document.Document) bool {
	return !d.Shown.IsZero() || !d.Device.IsZero() && !d.IsTimer()
}

// remoteKey is a hard key on the canvas.
type remoteKey struct {
	document.HardKey
	shape  panel.Shape // On the outline. Nil for a row of the card.
	sign   string
	bounds image.Rectangle // In device pixels from the corner of screen.
}

func (k *remoteKey) actions() string {
	switch k.Actions {
	case 0:
		return "No actions"
	case 1:
		return "1 action"
	}
	return fmt.Sprintf("%d actions", k.Actions)
}

// keyCard lists the keys that have no place on the outline.
type keyCard struct {
	title, detail bw.Text
	names, counts guigui.WidgetSlice[*bw.Text]
	bounds, rows  image.Rectangle // As remoteKey.bounds. Empty without such keys.
}

// buildKeys finds the keys to show: those of the outline in its order, and then
// the rows of the card.
func (v *screen) buildKeys(c *guigui.Context, a *guigui.ChildAdder) {
	v.keys, v.placed = v.keys[:0], 0
	if !v.plain {
		rest := v.doc.HardKeys()
		for _, p := range v.doc.Outline().Keys {
			for i, k := range rest {
				if k.ID == p.ID {
					v.keys = append(v.keys, remoteKey{HardKey: k, shape: p.Shape, sign: p.Sign})
					rest = append(rest[:i:i], rest[i+1:]...)
					break
				}
			}
		}
		v.placed = len(v.keys)
		for _, k := range rest {
			v.keys = append(v.keys, remoteKey{HardKey: k})
		}
	}

	loose, card := v.keys[v.placed:], &v.card
	card.names.SetLen(len(loose))
	card.counts.SetLen(len(loose))
	if len(loose) == 0 {
		return
	}
	add := func(t *bw.Text) {
		a.AddWidget(t)
		c.SetPassthrough(t, true)
	}
	add(&card.title)
	add(&card.detail)
	setText(&card.title, "Keys without a place", theme.ink, 1, true)
	setNote(&card.detail, "The outline does not show these keys.")
	card.detail.SetScale(0.875)
	for i, k := range loose {
		name, count, subtle := card.names.At(i), card.counts.At(i), theme.subtle
		if k.List == v.doc.List { // Subtle ink is too weak on the wash.
			subtle = theme.ink
		}
		add(name)
		add(count)
		setText(name, k.Name, theme.ink, 1, false)
		name.SetEllipsisString("…")
		name.SetVerticalAlign(bw.VerticalAlignMiddle)
		setText(count, k.actions(), subtle, 0.875, false)
		count.SetHorizontalAlign(bw.HorizontalAlignEnd)
		count.SetVerticalAlign(bw.VerticalAlignMiddle)
	}
}

// arrange chooses the zoom and finds the place of each part. room is the size
// of the area that shows the canvas.
func (v *screen) arrange(c *guigui.Context, room image.Point) {
	u := bw.UnitSize(c)
	pad := u / 2
	drawing, at := v.doc.Screen.Rect.Size(), image.Point{}
	view := drawing
	if !v.plain {
		o := v.doc.Outline()
		drawing, at, view = o.Size, o.Screen, o.View
	}
	if v.fit {
		v.zoom = 1
		native := view.Mul(v.pixel(c))
		v.zoom = max(1, min((room.X-2*pad)/native.X, (room.Y-2*pad)/native.Y, maxZoom))
	}
	pixel := v.pixel(c)

	block, card := drawing.Mul(pixel), &v.card
	remote := block
	card.bounds, card.rows = image.Rectangle{}, image.Rectangle{}
	if loose := len(v.keys) - v.placed; loose > 0 {
		in, gap := u/3, 3*u/4
		width := 220 * u / 27
		inside := guigui.FixedWidthConstraints(width - 2*in)
		top := in + card.title.Measure(c, inside).Y + card.detail.Measure(c, inside).Y + 2*u/9
		card.rows = image.Rect(in, top, width-in, top+loose*u)
		card.bounds = image.Rect(0, 0, width, card.rows.Max.Y+in)
		by := image.Pt(remote.X+gap, 0)
		block = image.Pt(by.X+width, max(remote.Y, card.bounds.Dy()))
		if block.X+2*pad > room.X {
			by = image.Pt((remote.X-width)/2, remote.Y+gap)
			block = image.Pt(remote.X, by.Y+card.bounds.Dy())
		}
		card.bounds, card.rows = card.bounds.Add(by), card.rows.Add(by)
	}

	corner := image.Pt(max(pad, (room.X-block.X)/2), max(pad, (room.Y-block.Y)/2))
	v.size = image.Pt(max(room.X, corner.X+block.X+pad), max(room.Y, corner.Y+block.Y+pad))
	v.remote = image.Rectangle{Min: corner, Max: corner.Add(remote)}
	v.corner = corner.Add(at.Mul(pixel))
	card.bounds, card.rows = card.bounds.Add(corner), card.rows.Add(corner)
	for i := range v.keys {
		k := &v.keys[i]
		if i < v.placed {
			k.bounds = scaled(k.shape.Bounds(), corner, pixel)
			continue
		}
		k.bounds = card.rows
		k.bounds.Min.Y += (i - v.placed) * u
		k.bounds.Max.Y = k.bounds.Min.Y + u
	}
}

// scaled returns the device pixels of a rectangle of native pixels.
func scaled(r image.Rectangle, origin image.Point, pixel int) image.Rectangle {
	return image.Rectangle{Min: origin.Add(r.Min.Mul(pixel)), Max: origin.Add(r.Max.Mul(pixel))}
}

func (v *screen) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	l.LayoutWidget(&v.tip, b.Bounds())
	l.LayoutWidget(&v.label, v.labelBounds(c, b))
	v.placeThumbs(c, b, l)
	at := b.Bounds().Min
	if v.doc.Shown.IsZero() {
		// The panel can be larger than the view.
		l.LayoutWidget(&v.note, v.glass(c, b).Intersect(b.VisibleBounds()).Inset(bw.UnitSize(c)/2))
	}
	if v.placed == len(v.keys) {
		return
	}
	u, card := bw.UnitSize(c), &v.card
	text := card.rows.Add(at)
	text.Min.Y = card.bounds.Add(at).Min.Y + u/3
	for _, t := range []*bw.Text{&card.title, &card.detail} {
		text.Max.Y = text.Min.Y + t.Measure(c, guigui.FixedWidthConstraints(text.Dx())).Y
		l.LayoutWidget(t, text)
		text.Min.Y = text.Max.Y
	}
	for i, k := range v.keys[v.placed:] {
		name, count := k.bounds.Add(at), k.bounds.Add(at)
		count.Max.X -= 8 * u / 27
		count.Min.X = count.Max.X - card.counts.At(i).Measure(c, guigui.Constraints{}).X
		name.Min.X += (4 + 18 + 6) * u / 27
		name.Max.X = count.Min.X - 2*u/9
		l.LayoutWidget(card.names.At(i), name)
		l.LayoutWidget(card.counts.At(i), count)
	}
}

// placeThumbs puts a thumb on each side of the view where the canvas scrolls.
func (v *screen) placeThumbs(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u, all, view := bw.UnitSize(c), b.Bounds(), b.VisibleBounds()
	wide, gap := 5*u/27, 2*u/27
	// along returns the start and the end of a thumb. The canvas starts at from.
	along := func(from, size, start, room int) (int, int) {
		length := max(room*room/size, u)
		start += (room - length) * (start - from) / (size - room)
		return start, start + length
	}
	var right, bottom image.Rectangle
	if all.Dy() > view.Dy() {
		right.Min.X, right.Max.X = view.Max.X-gap-wide, view.Max.X-gap
		right.Min.Y, right.Max.Y = along(all.Min.Y, all.Dy(), view.Min.Y, view.Dy())
	}
	if all.Dx() > view.Dx() {
		bottom.Min.Y, bottom.Max.Y = view.Max.Y-gap-wide, view.Max.Y-gap
		bottom.Min.X, bottom.Max.X = along(all.Min.X, all.Dx(), view.Min.X, view.Dx())
	}
	l.LayoutWidget(&v.thumbs[0], right)
	l.LayoutWidget(&v.thumbs[1], bottom)
}

// glass returns the place of the screen of the remote.
func (v *screen) glass(c *guigui.Context, b *guigui.WidgetBounds) image.Rectangle {
	return scaled(v.doc.Screen.Rect, v.origin(b), v.pixel(c))
}

// box draws a rectangle with round corners. The widths of the lines are in
// whole pixels of the display where possible, so that they stay sharp.
func box(c *guigui.Context, dst *ebiten.Image, r image.Rectangle, fill, edge color.Color, radius int, width float64) {
	if fill != nil {
		basicwidgetdraw.DrawRoundedRect(c, dst, r, fill, radius)
	}
	basicwidgetdraw.DrawRoundedRectBorder(c, dst, r, edge, edge, radius, float32(width), basicwidgetdraw.RoundedRectBorderTypeRegular)
}

// keyAt returns the index of the key at a position, or -1. The outline starts at
// corner, and pixel is the side of a native pixel.
func keyAt(keys []remoteKey, at, corner image.Point, pixel int) int {
	from := at.Sub(corner)
	native := panel.Point{X: (float64(from.X) + 0.5) / float64(pixel), Y: (float64(from.Y) + 0.5) / float64(pixel)}
	return slices.IndexFunc(keys, func(k remoteKey) bool {
		return at.In(k.bounds) && (k.shape == nil || k.shape.Contains(native))
	})
}

// drawShape draws a part of the outline so that its line fills r from the inside,
// as box does.
func drawShape(dst *ebiten.Image, s panel.Shape, r image.Rectangle, fill, edge color.Color, width float64) {
	from := s.Bounds()
	x, y := float64(r.Min.X)+width/2, float64(r.Min.Y)+width/2
	wide, high := (float64(r.Dx())-width)/float64(from.Dx()), (float64(r.Dy())-width)/float64(from.Dy())
	var path vector.Path
	for _, p := range s {
		path.LineTo(float32(x+(p.X-float64(from.Min.X))*wide), float32(y+(p.Y-float64(from.Min.Y))*high))
	}
	path.Close()
	op := vector.DrawPathOptions{AntiAlias: true}
	if fill != nil {
		op.ColorScale.ScaleWithColor(fill)
		vector.FillPath(dst, &path, nil, &op)
		op.ColorScale.Reset()
	}
	op.ColorScale.ScaleWithColor(edge)
	vector.StrokePath(dst, &path, &vector.StrokeOptions{Width: float32(width), LineJoin: vector.LineJoinRound}, &op)
}

// drawRemote draws the outline, its keys and the card.
func (v *screen) drawRemote(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	at, pixel, line := b.Bounds().Min, v.pixel(c), margin(c)/4
	corner, o := v.remote.Min.Add(at), v.doc.Outline()
	drawShape(dst, o.Body, v.remote.Add(at), theme.chrome, theme.edge, 1.5*c.DeviceScale())
	for _, s := range o.Trim {
		drawShape(dst, s, scaled(s.Bounds(), corner, pixel), theme.bar, theme.edge, float64(line))
	}
	if o.Trim == nil {
		box(c, dst, v.glass(c, b).Inset(-5*pixel), theme.bar, theme.edge, 4*pixel, float64(line))
	}

	selected := -1
	for i, k := range v.keys[:v.placed] {
		r, fill := k.bounds.Add(at), theme.raised
		switch {
		case v.press.kind == pressKey && i == v.press.index:
			fill = theme.mode.wash
		case k.List == v.doc.List:
			fill, selected = theme.selection.wash, i
		case i == v.over:
			fill = theme.hover
		}
		drawShape(dst, k.shape, r, fill, theme.edge, float64(line))
		size := min(r.Dx(), r.Dy(), 22*pixel) * 62 / 100
		drawIcon(c, dst, k.sign, r.Min.Add(r.Size().Sub(image.Pt(size, size)).Div(2)), size, theme.ink)
		if k.Actions > 0 {
			mark := k.shape.Mark()
			x, y := float32(corner.X)+float32(mark.X)*float32(pixel), float32(corner.Y)+float32(mark.Y)*float32(pixel)
			radius := float32(math.Max(2.2*float64(pixel), 3*float64(line)))
			vector.FillCircle(dst, x, y, radius+float32(line), theme.raised, true)
			vector.FillCircle(dst, x, y, radius, theme.accent.fill, true)
		}
	}
	if selected >= 0 { // It comes last, because it can reach the next key.
		k := &v.keys[selected]
		drawShape(dst, k.shape, k.bounds.Add(at).Inset(-3*line), nil, theme.selection.fill, float64(2*line))
	}
	if v.placed == len(v.keys) {
		return
	}

	u, rows := bw.UnitSize(c), v.card.rows.Add(at)
	box(c, dst, v.card.bounds.Add(at), theme.chrome, theme.line, u/3, float64(line))
	basicwidgetdraw.DrawRoundedRect(c, dst, rows, theme.paper, 2*u/9)
	for i, k := range v.keys[v.placed:] {
		r := k.bounds.Add(at)
		switch {
		case v.press.kind == pressKey && v.placed+i == v.press.index:
			basicwidgetdraw.DrawRoundedRect(c, dst, r, theme.mode.wash, 2*u/9)
		case k.List == v.doc.List:
			basicwidgetdraw.DrawRoundedRect(c, dst, r, theme.selection.wash, 2*u/9)
		case v.placed+i == v.over:
			basicwidgetdraw.DrawRoundedRect(c, dst, r, theme.rowHover, 2*u/9)
		}
		r.Min.X += 4 * u / 27
		r.Max.X = r.Min.X + 2*u/3
		drawIconIn(c, dst, "key", r, theme.ink)
	}
	box(c, dst, rows, nil, theme.edge, 2*u/9, float64(line))
}

// drawOutside draws the parts of the controls that are outside the screen. The
// screen comes later and covers the rest. The panel starts at origin.
func (v *screen) drawOutside(c *guigui.Context, dst *ebiten.Image, origin image.Point) {
	if v.outer == nil {
		return
	}
	at := origin.Add(v.reach.Mul(v.pixel(c)))
	var op ebiten.DrawImageOptions
	op.GeoM.Scale(float64(v.pixel(c)), float64(v.pixel(c)))
	op.GeoM.Translate(float64(at.X), float64(at.Y))
	op.ColorScale.ScaleAlpha(0.55)
	dst.DrawImage(v.outer, &op)
	for _, r := range v.cut {
		dashedBorder(c, dst, scaled(r, origin, v.pixel(c)), theme.warning.fill, 0, float32(margin(c)/4))
	}
}
