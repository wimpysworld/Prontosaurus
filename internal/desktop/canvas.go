package desktop

import (
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wimpysworld/Prontosaurus/internal/document"
	"github.com/wimpysworld/Prontosaurus/internal/gallery"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
)

const maxZoom = 4

// canvas is the area in the middle.
type canvas struct {
	guigui.DefaultWidget
	doc    *document.Document
	file   document.ID // The file that the zoom and the scroll position belong to.
	note   bw.Text
	strip  strip
	scroll bw.Panel
	screen screen
}

func (v *canvas) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteUint64(v.doc.Revision)
	k.WriteInt(v.screen.zoom) // Layout can choose it.
}

func (v *canvas) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	if v.file != v.doc.File() {
		v.file, v.screen.fit, v.screen.centre = v.doc.File(), true, true
		v.scroll.ForceSetScrollOffset(0, 0)
	}
	if !showsRemote(v.doc) {
		a.AddWidget(&v.note)
		word := v.doc.Traits().PanelWord
		text := "Select a " + word + " in the structure to see it."
		if !slices.ContainsFunc(v.doc.Rows, func(r document.Row) bool { return !r.Panel.IsZero() }) {
			text = "This configuration has no " + word + "s."
		}
		setNote(&v.note, "")
		setText(&v.note, text, theme.ink, 1, true)
		v.note.SetHorizontalAlign(bw.HorizontalAlignCenter)
		v.note.SetVerticalAlign(bw.VerticalAlignMiddle)
		return nil
	}

	a.AddWidget(&v.strip)
	v.strip.zoom = v.screen.zoom
	a.AddWidget(&v.scroll)
	v.screen.doc, v.screen.scroll = v.doc, &v.scroll
	v.scroll.SetContent(&v.screen)
	return nil
}

// head returns the height of the strip.
func (v *canvas) head(c *guigui.Context) int {
	if !showsRemote(v.doc) {
		return 0
	}
	return 11 * bw.UnitSize(c) / 9
}

func (v *canvas) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	area := b.Bounds()
	tools := area
	tools.Max.Y = area.Min.Y + v.head(c)
	area.Min.Y = tools.Max.Y
	if !showsRemote(v.doc) {
		l.LayoutWidget(&v.note, area.Inset(bw.UnitSize(c)/2))
		return
	}
	l.LayoutWidget(&v.strip, tools)
	v.screen.arrange(c, area.Size())
	if v.screen.centre {
		v.screen.centre = false
		layout := scaled(v.doc.Screen.Rect, v.screen.corner, v.screen.pixel(c))
		size := area.Size()
		corner := layout.Min.Add(layout.Size().Sub(size).Div(2))
		v.scroll.EnsureRectangleVisible(image.Rectangle{Min: corner, Max: corner.Add(size)})
	}
	v.screen.follows(c)
	l.LayoutWidget(&v.scroll, area)
}

// screen shows the panel with whole device pixels for each native pixel, and
// the remote with its hard keys around it.
type screen struct {
	guigui.DefaultWidget
	doc    *document.Document
	scroll *bw.Panel // The panel that contains the screen.
	zoom   int       // 1 to maxZoom: the side of a native pixel, before the scale of the display.
	fit    bool      // arrange chooses the zoom.
	centre bool      // The next Layout puts the layout in the middle of the view.
	plain  bool      // The screen without the outline of the remote.
	image  *ebiten.Image
	outer  *ebiten.Image     // The controls that cross the edge of the screen, or nil.
	reach  image.Point       // The corner of outer on the panel.
	cut    []image.Rectangle // The places of those controls.
	drawn  uint64            // The revision in image and outer.
	ring   bool

	keys   []remoteKey // The keys of the outline, and then the rows of the card.
	placed int         // How many of them are on the outline.
	card   keyCard
	note   bw.Text  // For a device without a panel.
	thumbs [2]thumb // At the right and at the bottom.
	tip    tip
	over   int     // The index of the key at the pointer, or -1.
	turned float64 // The part of a zoom step that the wheel made.

	// From the last arrange, in device pixels.
	size   image.Point
	remote image.Rectangle // The outline, or the screen alone.
	corner image.Point     // The corner of the panel.

	seen seen // What follows brought into view last.

	marks     marks
	press     press
	held      held    // An item of the gallery.
	resizes   bool    // The last arrow key changed the size.
	label     bw.Text // The position or the size during a drag.
	patterns  *ebiten.Image
	patterned patternKey // What patterns shows.

	picked func()                 // Runs after a selection here.
	change func(act func() error) // Runs an edit of the window.
	// takeBack ends a drag without an edit.
	takeBack func()
	menu     func(at image.Point, keyboard bool) // The person asks for the context menu.
	try      func(owner document.ID, list int)   // Presses a button or a key in the preview. Nil outside it.
	drop     func(item *gallery.Item, at image.Point)
}

func (v *screen) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteUint64(v.doc.Revision)
	k.WriteInt(v.zoom)
	k.WriteBool(v.plain)
	k.WriteBool(v.ring)
	k.WriteBool(v.try != nil)
	v.writeState(k)
}

func (v *screen) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	v.buildKeys(c, a)
	v.buildLabel(c, a)
	if v.doc.Shown.IsZero() {
		a.AddWidget(&v.note)
		c.SetPassthrough(&v.note, true)
		setNote(&v.note, "This "+v.doc.DeviceWord()+" has no "+v.doc.Traits().PanelWord+"s.")
		setText(&v.note, v.note.Value(), theme.ink, 1, true)
		v.note.SetHorizontalAlign(bw.HorizontalAlignCenter)
		v.note.SetVerticalAlign(bw.VerticalAlignMiddle)
	}
	for i := range v.thumbs { // Above the texts of the card.
		a.AddWidget(&v.thumbs[i])
		c.SetPassthrough(&v.thumbs[i], true)
	}
	if v.tip.shown() {
		a.AddWidget(&v.tip)
	}
	return nil
}

// setZoom takes the zoom that the person wants.
func (v *screen) setZoom(zoom int) { v.zoom, v.fit = max(1, min(zoom, maxZoom)), false }

// pixel returns the side of a native pixel in device pixels.
func (v *screen) pixel(c *guigui.Context) int {
	return v.zoom * max(1, int(math.Round(c.DeviceScale())))
}

// margin is the room that the outline of a control takes.
func margin(c *guigui.Context) int { return int(math.Ceil(4 * c.DeviceScale())) }

func (v *screen) Measure(*guigui.Context, guigui.Constraints) image.Point { return v.size }

func (v *screen) origin(b *guigui.WidgetBounds) image.Point { return b.Bounds().Min.Add(v.corner) }

// controlAt returns the index of the control at a position on the canvas, or
// -1. The panel starts at origin, and pixel is the side of a native pixel.
func controlAt(controls []panel.Control, position, origin image.Point, pixel int) int {
	// No control is visible outside the panel.
	return panel.At(controls, nativePixel(position, origin, pixel))
}

// pick selects a control, and reports whether the selection could change.
func (v *screen) pick(i int) bool {
	ok := v.doc.SelectControl(i)
	if ok {
		v.picked()
	}
	return ok
}

// pickKey selects a hard key.
func (v *screen) pickKey(k *remoteKey) {
	v.doc.SelectList(k.List)
	if now, ok := v.doc.Key(); ok && now.List == k.List { // An entry can refuse it.
		v.picked()
	}
}

// keyAtCursor returns the index of the key of the outline or of the card at the
// pointer, or -1.
func (v *screen) keyAtCursor(c *guigui.Context, b *guigui.WidgetBounds) int {
	cursor := image.Pt(ebiten.CursorPosition())
	if !b.IsHitAtCursor() {
		return -1
	}
	return keyAt(v.keys, cursor.Sub(b.Bounds().Min), v.remote.Min, v.pixel(c))
}

func (v *screen) Tick(c *guigui.Context, b *guigui.WidgetBounds) error {
	over := v.keyAtCursor(c, b)
	if v.press.kind != pressNone || v.held.moves {
		over = -1
	}
	if over != v.over {
		v.over = over
		v.tip.over(false, "", "", image.Rectangle{}) // It is about another key.
		guigui.RequestRedraw(v)
	}
	if over >= 0 && over < v.placed {
		k := &v.keys[over]
		v.tip.over(true, k.Name+": "+k.actions(), "", k.bounds.Add(b.Bounds().Min))
	}
	return nil
}

// turn zooms with the wheel, one step for each notch.
func (v *screen) turn(delta float64) {
	v.turned += delta
	if steps := int(v.turned); steps != 0 {
		v.setZoom(v.zoom + steps)
		v.turned -= float64(steps)
	}
}

func (v *screen) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	if v.press.kind != pressNone {
		v.follow(c, b)
		return guigui.HandleInputByWidget(v)
	}
	if v.held.moves {
		return v.carry(c, b)
	}
	if !b.IsHitAtCursor() {
		return guigui.HandleInputResult{}
	}
	_, delta := ebiten.ScrollDelta()
	switch {
	case delta != 0 && ebiten.IsKeyPressed(c.KeyBindingMode().ShortcutModifierKey()):
		v.turn(delta)
	case inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft):
		v.begin(c, b)
	case inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) && v.try == nil && v.keyAtCursor(c, b) < 0:
		v.openMenu(c, b)
	default:
		return guigui.HandleInputResult{}
	}
	return guigui.HandleInputByWidget(v)
}

// nativePixel returns the native pixel at a position on the canvas, which can
// be outside the panel.
func nativePixel(position, origin image.Point, pixel int) image.Point {
	floor := func(n int) int { return int(math.Floor(float64(n) / float64(pixel))) }
	p := position.Sub(origin)
	return image.Pt(floor(p.X), floor(p.Y))
}

// visit selects a control or a hard key by its number in the order of Page Down,
// and brings it into view.
func (v *screen) visit(c *guigui.Context, i int) {
	var r image.Rectangle
	if n := len(v.doc.Controls); i < n {
		v.pick(i)
		if r = v.doc.Controls[i].Visible; !r.Empty() {
			r = scaled(r, v.corner, v.pixel(c))
		}
	} else {
		v.pickKey(&v.keys[i-n])
		r = v.keys[i-n].bounds
	}
	v.bringIntoView(c, r)
}

// seen is the panel and the control or the hard key of a selection.
type seen struct {
	panel, control document.ID
	list           int
}

// follows brings a new selection into view, such as one from the tree. What the
// pointer holds must not move.
func (v *screen) follows(c *guigui.Context) {
	now := seen{v.doc.Shown, v.doc.Selected(), v.doc.List}
	if now == v.seen {
		return
	}
	v.seen = now
	if v.press.kind != pressNone {
		return
	}
	if !now.control.IsZero() {
		if r := v.doc.Controls[v.doc.Control].Visible; !r.Empty() {
			v.bringIntoView(c, scaled(r, v.corner, v.pixel(c)))
		}
	} else if i := slices.IndexFunc(v.keys, func(k remoteKey) bool { return k.List == now.list }); i >= 0 {
		v.bringIntoView(c, v.keys[i].bounds)
	}
}

// HandleButtonInput moves the selection with the arrow keys. With Shift, it
// moves by a step of the grid, and with Alt too it changes the size. Page Up and
// Page Down select a control, also one that is outside the panel, or a hard key.
// With Shift, they add a control. In the preview, Space presses the selection and
// nothing changes it but Page Up and Page Down.
func (v *screen) HandleButtonInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	if v.press.kind != pressNone { // No command can change what the pointer holds.
		if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
			v.cancel()
		}
		return guigui.HandleInputByWidget(v)
	}
	shift, alt := ebiten.IsKeyPressed(ebiten.KeyShift), ebiten.IsKeyPressed(ebiten.KeyAlt)
	// With another modifier, a key belongs to a command.
	if alt && !shift || ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta) {
		return guigui.HandleInputResult{}
	}
	if v.try != nil && inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		v.trySelected()
		return guigui.HandleInputByWidget(v)
	}
	if v.try == nil && shift && !alt && inpututil.IsKeyJustPressed(ebiten.KeyF10) {
		v.menu(v.menuPoint(c, b), true)
		return guigui.HandleInputByWidget(v)
	}
	if n := len(v.doc.Controls) + len(v.keys); n > 0 && !alt {
		now := v.doc.Control
		if chosen := v.chosen(); len(chosen) > 0 {
			now = chosen[len(chosen)-1]
		}
		if i := slices.IndexFunc(v.keys, func(k remoteKey) bool { return k.List == v.doc.List }); i >= 0 {
			now = len(v.doc.Controls) + i
		}
		down, up := repeats(ebiten.KeyPageDown), repeats(ebiten.KeyPageUp)
		switch {
		case shift && down && v.try == nil:
			v.extend(c, 1)
		case shift && up && v.try == nil:
			v.extend(c, -1)
		case down:
			v.visit(c, (now+1)%n)
		case up:
			v.visit(c, (max(now, 0)+n-1)%n)
		}
		if down || up {
			return guigui.HandleInputByWidget(v)
		}
	}
	by, ok := arrowKey()
	if !ok || v.try != nil || !v.doc.Movable() {
		return guigui.HandleInputResult{}
	}
	if shift && !alt {
		by = by.Mul(v.marks.step)
	}
	v.nudge(by, alt)
	return guigui.HandleInputByWidget(v)
}

func (v *screen) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	line, glass := margin(c)/4, v.glass(c, b)
	if v.plain {
		outline(dst, glass.Inset(-line), theme.edge, line) // White on Latte has no edge.
	} else {
		v.drawRemote(c, b, dst)
	}
	if v.ring && c.IsFocused(v) {
		defer outline(dst, b.VisibleBounds(), theme.selection.fill, 2*line)
	}
	if v.doc.Shown.IsZero() {
		vector.FillRect(dst, float32(glass.Min.X), float32(glass.Min.Y), float32(glass.Dx()), float32(glass.Dy()), theme.raised, false)
		return
	}

	size := v.doc.Screen.Rect.Size()
	if v.image == nil || v.image.Bounds().Size() != size {
		v.image, v.drawn = ebiten.NewImage(size.X, size.Y), 0
	}
	if v.drawn != v.doc.Revision {
		v.drawn = v.doc.Revision
		v.image.WritePixels(v.doc.Screen.Pix)
		if v.outer != nil {
			v.outer.Deallocate()
			v.outer = nil
		}
		var outer *image.RGBA
		if outer, v.cut = v.doc.Outside(); outer != nil {
			v.outer, v.reach = ebiten.NewImageFromImage(outer), outer.Rect.Min
		}
	}
	if v.try == nil { // The preview shows only what the remote shows.
		v.drawOutside(c, dst, glass.Min)
	}
	var op ebiten.DrawImageOptions
	op.GeoM.Scale(float64(v.pixel(c)), float64(v.pixel(c)))
	op.GeoM.Translate(float64(glass.Min.X), float64(glass.Min.Y))
	dst.DrawImage(v.image, &op)

	v.drawMarks(c, b, dst)
	v.drawHeld(c, b, dst)
}

func outline(dst *ebiten.Image, r image.Rectangle, clr color.Color, width int) {
	w := float32(width)
	vector.StrokeRect(dst, float32(r.Min.X)+w/2, float32(r.Min.Y)+w/2, float32(r.Dx())-w, float32(r.Dy())-w, w, clr, false)
}
