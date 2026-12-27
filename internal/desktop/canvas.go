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
	"github.com/wimpysworld/Prontosaurus/internal/panel"
)

const maxZoom = 4

// canvas is the area in the middle.
type canvas struct {
	guigui.DefaultWidget
	doc     *document.Document
	file    document.ID // The file that the zoom and the scroll position belong to.
	failure string      // Why the last file did not open.
	note    bw.Text
	message bw.Text
	strip   strip
	scroll  bw.Panel
	screen  screen
}

func (v *canvas) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteUint64(v.doc.Revision)
	k.WriteString(v.failure)
	k.WriteInt(v.screen.zoom) // Layout can choose it.
}

func (v *canvas) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	text, clr := v.failure, theme.failure.text
	if locked := v.doc.ReadOnly(); text == "" && locked != "" {
		text, clr = "You cannot edit this file, because "+locked+".", theme.warning.text
	}
	setNote(&v.message, text)
	if text != "" {
		a.AddWidget(&v.message)
		setText(&v.message, text, clr, 1, true)
	}
	if v.file != v.doc.File() {
		v.file, v.screen.fit = v.doc.File(), true
		v.scroll.ForceSetScrollOffset(0, 0)
	}
	if !showsRemote(v.doc) {
		a.AddWidget(&v.note)
		setNote(&v.note, "Open a configuration to see its panels.")
		if !v.doc.File().IsZero() {
			setNote(&v.note, "This configuration has no "+v.doc.Traits().PanelWord+"s.")
		}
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

func (v *canvas) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u, area := bw.UnitSize(c), b.Bounds()
	if showsRemote(v.doc) {
		tools := area
		tools.Max.Y = area.Min.Y + 11*u/9
		l.LayoutWidget(&v.strip, tools)
		area.Min.Y = tools.Max.Y
	}
	if v.message.Value() != "" {
		m := area.Inset(u / 2)
		m.Max.Y = m.Min.Y + v.message.Measure(c, guigui.FixedWidthConstraints(m.Dx())).Y
		l.LayoutWidget(&v.message, m)
		area.Min.Y = m.Max.Y
	}
	if !showsRemote(v.doc) {
		l.LayoutWidget(&v.note, area.Inset(u/2))
		return
	}
	v.screen.arrange(c, area.Size())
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
	plain  bool      // The screen without the outline of the remote.
	image  *ebiten.Image
	drawn  uint64 // The revision in image.
	ring   bool

	keys   []remoteKey // The keys of the outline, and then the rows of the card.
	placed int         // How many of them are on the outline.
	card   keyCard
	note   bw.Text // For a device without a panel.
	tip    tip
	over   int     // The index of the key at the pointer, or -1.
	turned float64 // The part of a zoom step that the wheel made.

	// From the last arrange, in device pixels.
	size   image.Point
	remote image.Rectangle // The outline, or the screen alone.
	corner image.Point     // The corner of the panel.

	marks     marks
	press     press
	resizes   bool    // The last arrow key changed the size.
	label     bw.Text // The position or the size during a drag.
	patterns  *ebiten.Image
	patterned patternKey // What patterns shows.

	picked func()                 // Runs after a selection here.
	change func(act func() error) // Runs an edit of the window.
	// takeBack ends a drag without an edit.
	takeBack func()
	menu     func(at image.Point, keyboard bool) // The person asks for the context menu.
}

func (v *screen) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteUint64(v.doc.Revision)
	k.WriteInt(v.zoom)
	k.WriteBool(v.plain)
	k.WriteBool(v.ring)
	v.writeState(k)
}

func (v *screen) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	v.buildKeys(c, a)
	v.buildLabel(c, a)
	if v.doc.Shown.IsZero() {
		a.AddWidget(&v.note)
		c.SetPassthrough(&v.note, true)
		setNote(&v.note, "This device has no "+v.doc.Traits().PanelWord+"s.")
		setText(&v.note, v.note.Value(), theme.ink, 1, false)
		v.note.SetHorizontalAlign(bw.HorizontalAlignCenter)
		v.note.SetVerticalAlign(bw.VerticalAlignMiddle)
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
func (v *screen) keyAtCursor(b *guigui.WidgetBounds) int {
	if !b.IsHitAtCursor() {
		return -1
	}
	at := image.Pt(ebiten.CursorPosition()).Sub(b.Bounds().Min)
	return slices.IndexFunc(v.keys, func(k remoteKey) bool { return at.In(k.bounds) })
}

func (v *screen) Tick(_ *guigui.Context, b *guigui.WidgetBounds) error {
	over := v.keyAtCursor(b)
	if v.press.kind != pressNone {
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
	if math.Abs(v.turned) >= 1 {
		v.setZoom(v.zoom + int(math.Copysign(1, v.turned)))
		v.turned = 0
	}
}

func (v *screen) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	if v.press.kind != pressNone {
		v.follow(c, b)
		return guigui.HandleInputByWidget(v)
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
	case inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) && v.keyAtCursor(b) < 0:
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

// HandleButtonInput moves the selection with the arrow keys. With Shift, it
// moves by a step of the grid, and with Alt too it changes the size. Page Up and
// Page Down select a control, also one that is outside the panel, or a hard key.
// With Shift, they add a control.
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
	if shift && !alt && inpututil.IsKeyJustPressed(ebiten.KeyF10) {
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
		case shift && down:
			v.extend(c, 1)
		case shift && up:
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
	if !ok || !v.doc.Movable() {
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
	}
	var op ebiten.DrawImageOptions
	op.GeoM.Scale(float64(v.pixel(c)), float64(v.pixel(c)))
	op.GeoM.Translate(float64(glass.Min.X), float64(glass.Min.Y))
	dst.DrawImage(v.image, &op)

	v.drawMarks(c, b, dst)
}

func outline(dst *ebiten.Image, r image.Rectangle, clr color.Color, width int) {
	w := float32(width)
	vector.StrokeRect(dst, float32(r.Min.X)+w/2, float32(r.Min.Y)+w/2, float32(r.Dx())-w, float32(r.Dy())-w, w, clr, false)
}
