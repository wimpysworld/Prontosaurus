package desktop

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

// The trail keeps the last press in full, also when it has more lines.
const maxTrail = 1000

// trial is the state of the preview.
type trial struct {
	file    document.ID   // The preview is on while this file is open.
	from    document.Part // The panel that it started on.
	pressed bool          // Pressed Images was on.
	fit     bool          // The canvas had Zoom to Fit.
}

func (w *window) previews() bool { return !w.trial.file.IsZero() && w.trial.file == w.doc.File() }

// staysOn reports whether a command works in the preview. A command that is not
// here is off, so that a new one cannot edit the file by mistake.
func staysOn(id commandID) bool {
	switch id {
	case cmdNew, cmdOpen, cmdSave, cmdSaveAs, cmdClose, cmdQuit,
		cmdPreview, cmdPreviewAgain, cmdStructurePane, cmdPropertiesPane, cmdProblems,
		cmdZoomIn, cmdZoomOut, cmdZoomFit, cmdActualSize, cmdRemoteOutline,
		cmdThemeSystem, cmdThemeMocha, cmdThemeLatte,
		cmdIdentify, cmdBackUp, cmdWrite, cmdRestore, cmdSaveLog, cmdShortcuts, cmdOpenExample, cmdAbout:
		return true
	}
	return false
}

func (w *window) startPreview() {
	// An image that is on its way would be an edit.
	if w.busy() || !w.settle() {
		return
	}
	d := &w.doc
	d.EndDrag()
	w.structure.tree.renames, w.inCodes, w.inScript = false, false, false // The preview needs the canvas.
	screen := &w.canvas.screen
	w.trial = trial{file: d.File(), pressed: d.Pressed, fit: screen.fit}
	screen.fit = false // The message bar takes room, and the remote must not shrink for it.
	if d.Pressed {
		d.SetPressed(false)
	}
	if d.Shown.IsZero() {
		// A selected activity without a panel stays, because the preview is about it.
		inActivity := !d.Device.IsZero() && d.DeviceWord() == "activity"
		if i := slices.IndexFunc(d.Rows, func(r document.Row) bool {
			return !r.Panel.IsZero() && (!inActivity || r.Device == d.Device)
		}); i >= 0 {
			d.Show(d.Rows[i].Device, d.Rows[i].Panel)
			w.structure.tree.reveal()
		}
	}
	w.trial.from = document.Part{Device: d.Device, Panel: d.Shown}
	w.trail.list.clear()
	w.message, w.heard = "", d.Edits
	w.rightOff, w.focus = false, screen
}

func (w *window) stopPreview() {
	w.doc.Hold(-1)
	w.canvas.screen.fit = w.canvas.screen.fit || w.trial.fit
	if w.trial.pressed {
		w.doc.SetPressed(true)
	}
	w.trial, w.message, w.focus = trial{}, "", &w.canvas.screen
}

// previewAgain clears the list and goes back to where the preview started.
func (w *window) previewAgain() {
	w.trail.list.clear()
	w.doc.Show(w.trial.from.Device, w.trial.from.Panel)
	w.structure.tree.reveal()
}

func (w *window) buildPreview() {
	screen, tree := &w.canvas.screen, &w.structure.tree
	screen.try, tree.try = nil, nil
	if w.previews() {
		screen.try, tree.try = w.try, w.tryNode
	}
	w.trail.ring = w.ring
}

// try lists what a press does. It sends nothing.
func (w *window) try(owner document.ID, list int) {
	device, shown := w.doc.Device, w.doc.Shown
	p := w.doc.Press(owner, list)
	if p.Name == "" {
		return
	}
	w.message = ""
	w.trail.list.add(p)
	if w.doc.Device != device || w.doc.Shown != shown {
		w.structure.tree.reveal()
	}
}

// tryNode takes a click on a line of the tree, or a key that presses it.
func (w *window) tryNode(n document.Node, byKey bool) {
	switch n.Kind {
	case document.NodeFile: // It has no panel to show.
	case document.NodeHome, document.NodeDevice, document.NodeMacroGroup, document.NodeActivity:
		w.try(n.Part.Device, 0)
	case document.NodeTimer:
		w.try(n.Part.Device, 0)
		w.try(n.Part.Device, 1)
	case document.NodeKey:
		if w.doc.SelectNode(n) { // The remote then shows the device of the key.
			w.try(n.Part.Device, n.List)
		}
	default:
		if w.doc.SelectNode(n) && byKey {
			w.canvas.screen.trySelected()
		}
	}
}

// hold takes a press of the left button in the preview. The outline of the
// selection is for the keyboard, so it goes away.
func (v *screen) hold(c *guigui.Context, b *guigui.WidgetBounds) {
	kind, i := v.under(c, b)
	v.doc.SelectControl(-1)
	if kind == pressNone {
		return
	}
	if kind == pressButton {
		v.doc.Hold(i)
	}
	v.press = press{kind: kind, index: i, file: v.doc.File(), before: v.doc.Edits, edits: v.doc.Edits}
}

// under returns the button or the hard key at the pointer.
func (v *screen) under(c *guigui.Context, b *guigui.WidgetBounds) (pressKind, int) {
	at := image.Pt(ebiten.CursorPosition())
	if !b.IsHitAtCursor() {
		return pressNone, -1
	}
	if i := v.keyAtCursor(c, b); i >= 0 {
		return pressKey, i
	}
	if i := controlAt(v.doc.Controls, at, v.origin(b), v.pixel(c)); !v.doc.ButtonAt(i).IsZero() {
		return pressButton, i
	}
	return pressNone, -1
}

// letGo ends a press of the preview. It counts when the pointer is still over
// the same button or key.
func (v *screen) letGo(c *guigui.Context, b *guigui.WidgetBounds) {
	p := v.press
	v.press = press{}
	v.doc.Hold(-1)
	if kind, i := v.under(c, b); kind != p.kind || i != p.index {
		return
	}
	if p.kind == pressKey {
		v.try(v.doc.Device, v.keys[p.index].List)
	} else {
		v.try(v.doc.ButtonAt(p.index), 0)
	}
}

// trySelected presses the selected button or hard key.
func (v *screen) trySelected() {
	if key, ok := v.doc.Key(); ok {
		v.try(v.doc.Device, key.List)
	} else if button := v.doc.Button(); !button.IsZero() {
		v.try(button, 0)
	}
}

// trail is the right pane in the preview: what each press would do.
type trail struct {
	guigui.DefaultWidget
	ring bool

	header      paneHeader
	view        scroller
	list        trailRows
	empty, hint bw.Text // In place of the rows.
	reset       control
	count, note bw.Text
	line        int // The y of the line above the foot.
}

// stops returns the widgets in the order that Tab visits them.
func (v *trail) stops() []guigui.Widget { return []guigui.Widget{&v.list, &v.reset} }

func (v *trail) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.header)
	v.header.title = "Steps"
	a.AddWidget(&v.view)
	v.view.content, v.list.scroll, v.list.ring = &v.list, &v.view, v.ring
	if len(v.list.rows) == 0 {
		a.AddWidget(&v.empty)
		a.AddWidget(&v.hint)
	}
	setText(&v.empty, "No steps yet", theme.ink, 1, true)
	setNote(&v.hint, "Press a button or a key to see what it does.")
	v.empty.SetHorizontalAlign(bw.HorizontalAlignCenter)
	v.hint.SetHorizontalAlign(bw.HorizontalAlignCenter)

	a.AddWidget(&v.reset)
	v.reset.text, v.reset.off, v.reset.ring = "Clear the list", len(v.list.rows) == 0, v.ring
	v.reset.act = v.list.clear
	a.AddWidget(&v.count)
	count := "No steps"
	switch n := v.list.steps(); {
	case n == 1:
		count = "1 step"
	case n > 1:
		count = fmt.Sprintf("%d steps", n)
	}
	setText(&v.count, count, theme.subtle, smallText, false)
	v.count.SetVerticalAlign(bw.VerticalAlignMiddle)
	a.AddWidget(&v.note)
	setNote(&v.note, "The timing on a real remote can differ.")
	v.note.SetScale(smallText)
	return nil
}

func (v *trail) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u, room := bw.UnitSize(c), ringRoom(c)
	r := v.header.place(c, b.Bounds(), l)
	left, right := r.Min.X+13*u/27, r.Max.X-13*u/27
	note := v.note.Measure(c, guigui.FixedWidthConstraints(right-left)).Y
	y := r.Max.Y - u/3 - note
	l.LayoutWidget(&v.note, image.Rect(left, y, right, y+note))
	y -= 2*u/9 + u
	size := v.reset.Measure(c, guigui.Constraints{})
	l.LayoutWidget(&v.reset, image.Rect(left-room, y-room, left-room+size.X, y-room+size.Y))
	l.LayoutWidget(&v.count, image.Rect(right-v.count.Measure(c, guigui.Constraints{}).X, y, right, y+u))
	v.line = y - 10*u/27
	r.Max.Y = v.line

	v.list.measure(c, r.Dx())
	l.LayoutWidget(&v.view, r)
	r = image.Rect(left, r.Min.Y+u/2, right, r.Max.Y)
	for _, t := range []*bw.Text{&v.empty, &v.hint} {
		r.Max.Y = r.Min.Y + t.Measure(c, guigui.FixedWidthConstraints(r.Dx())).Y
		l.LayoutWidget(t, r)
		r.Min.Y = r.Max.Y + u/9
	}
}

func (v *trail) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	r := b.Bounds()
	fillRect(dst, image.Rect(r.Min.X, v.line, r.Max.X, v.line+lineWidth(c)), theme.line)
}

// trailRow is the heading of a press, or one line under it.
type trailRow struct {
	heading     bool
	icon, text  string
	bold        [2]int // The bytes of text in bold.
	number      int    // 0 for none.
	depth       int
	mark        document.Mark
	top, height int // From the last measure. The height is 0 before it.
}

// trailRows are the rows of the trail, which scroll. Only those in view have
// widgets.
type trailRows struct {
	guigui.DefaultWidget
	rows   []trailRow
	scroll *scroller
	ring   bool
	turns  int  // Grows with each change of rows.
	follow bool // The next measure scrolls to the last press.

	ruler          bw.Text // Measures the rows. It has no bounds.
	texts, numbers guigui.WidgetSlice[*bw.Text]
	from           int // The row of the first widget.
	first, last    int // The rows in view, from the last layout.
	width, unit    int // What the heights belong to.
	height         int // Of all rows.
}

func (v *trailRows) clear() {
	v.rows = nil
	v.turns++
}

func (v *trailRows) add(p document.Press) {
	p.Name, p.Place = breakable(p.Name), breakable(p.Place)
	v.rows = append(v.rows, trailRow{
		heading: true, icon: p.Icon, text: strings.TrimSpace(p.Name + " " + p.Place), bold: [2]int{0, len(p.Name)},
	})
	for _, s := range p.Steps {
		s.Text.Name = breakable(s.Text.Name)
		value := s.Text.String()
		v.rows = append(v.rows, trailRow{
			icon: s.Text.Icon, text: value, bold: [2]int{len(value) - len(s.Text.Name), len(value)},
			number: s.Number, depth: s.Depth, mark: s.Mark,
		})
	}
	for v.lines() > maxTrail {
		next := slices.IndexFunc(v.rows[1:], func(r trailRow) bool { return r.heading })
		if next < 0 {
			break
		}
		v.rows = slices.Delete(v.rows, 0, next+1)
	}
	v.turns++
	v.follow = true
}

func (v *trailRows) lines() int {
	n := 0
	for i := range v.rows {
		if !v.rows[i].heading {
			n++
		}
	}
	return n
}

// steps counts the actions. A remark about a press is not one.
func (v *trailRows) steps() int {
	n := 0
	for i := range v.rows {
		if r := &v.rows[i]; !r.heading && r.icon != "info" && r.icon != "error" {
			n++
		}
	}
	return n
}

func (v *trailRows) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteInt(v.turns)
	k.WriteInt(v.first)
	k.WriteInt(v.last)
	k.WriteBool(v.ring)
}

func (r *trailRow) show(t *bw.Text) {
	ink := theme.ink
	if r.heading || r.mark == document.MarkNote {
		ink = theme.subtle
	}
	setNote(t, r.text)
	setText(t, r.text, ink, 1, false)
	var styles bw.TextStyles
	if r.bold[0] < r.bold[1] {
		styles.SetWeightInRange(r.bold[0], r.bold[1], text.WeightBold)
		if r.heading {
			styles.SetColorInRange(r.bold[0], r.bold[1], theme.ink)
		}
	}
	t.SetOverrideStyles(&styles, false)
}

// sign returns the icon of a row and its colour.
func (r *trailRow) sign() (icon string, clr color.Color) {
	switch {
	case r.mark == document.MarkNote:
		return "info", theme.subtle
	case r.mark == document.MarkLost:
		return "warn", theme.warning.fill
	case r.mark == document.MarkStop:
		return "error", theme.failure.fill
	case r.heading, r.icon == "jump":
		return r.icon, theme.mode.fill
	}
	return r.icon, theme.ink
}

func (v *trailRows) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.ruler)
	v.from = min(v.first, len(v.rows))
	n := max(0, min(v.last, len(v.rows))-v.from)
	v.texts.SetLen(n)
	v.numbers.SetLen(n)
	for i, t := range v.texts.All() {
		r, number := &v.rows[v.from+i], v.numbers.At(i)
		a.AddWidget(t)
		c.SetPassthrough(t, true)
		r.show(t)
		if r.number > 0 {
			a.AddWidget(number)
			c.SetPassthrough(number, true)
			setText(number, strconv.Itoa(r.number), theme.subtle, smallText, false)
			number.SetHorizontalAlign(bw.HorizontalAlignEnd)
			number.SetVerticalAlign(bw.VerticalAlignMiddle)
		}
	}
	return nil
}

// place returns where the icon and the text of a row start. A long chain of
// links must leave room for the text.
func (v *trailRows) place(r *trailRow) (icon, words int) {
	u := v.unit
	if r.heading {
		return 10 * u / 27, 33 * u / 27
	}
	icon = 34*u/27 + min(r.depth, 6)*u/2
	return icon, icon + 22*u/27
}

// measure finds the height of each new row, and of all rows after a change of
// the width.
func (v *trailRows) measure(c *guigui.Context, width int) {
	u, y := bw.UnitSize(c), 0
	all := v.width != width || v.unit != u
	v.width, v.unit = width, u
	newest := 0
	for i := range v.rows {
		r := &v.rows[i]
		if all || r.height == 0 {
			_, left := v.place(r)
			r.show(&v.ruler)
			text := v.ruler.Measure(c, guigui.FixedWidthConstraints(width-left-u/3)).Y
			r.height = max(u, text+u-bw.LineHeight(c))
		}
		if r.heading {
			newest = y
		}
		r.top = y
		y += r.height
	}
	v.height = y
	if v.follow { // The scroller goes no further than the end.
		v.follow, v.scroll.y = false, float64(newest)
	}
}

// Measure fills the pane, so that a click under the rows gets the focus too.
func (v *trailRows) Measure(*guigui.Context, guigui.Constraints) image.Point {
	return image.Pt(v.width, max(v.height, v.scroll.room))
}

func (v *trailRows) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u, at := v.unit, b.Bounds().Min
	for i, t := range v.texts.All() {
		if v.from+i >= len(v.rows) {
			break
		}
		r := &v.rows[v.from+i]
		_, left := v.place(r)
		top := at.Y + r.top
		l.LayoutWidget(t, image.Rect(at.X+left, top+(u-bw.LineHeight(c))/2, at.X+v.width-u/3, top+r.height))
		l.LayoutWidget(v.numbers.At(i), image.Rect(at.X, top, at.X+28*u/27, top+u))
	}
	y := int(v.scroll.y)
	v.first, v.last = len(v.rows), len(v.rows)
	for i := range v.rows {
		r := &v.rows[i]
		if r.top+r.height > y {
			v.first = min(v.first, i)
		}
		if r.top >= y+v.scroll.room {
			v.last = i
			break
		}
	}
}

func (v *trailRows) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	if !b.IsHitAtCursor() || !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		return guigui.HandleInputResult{}
	}
	c.SetFocused(v, true)
	return guigui.HandleInputByWidget(v)
}

func (v *trailRows) HandleButtonInput(*guigui.Context, *guigui.WidgetBounds) guigui.HandleInputResult {
	// With a modifier, an arrow key belongs to a command.
	if ebiten.IsKeyPressed(ebiten.KeyAlt) || ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta) {
		return guigui.HandleInputResult{}
	}
	for key, by := range map[ebiten.Key]int{
		ebiten.KeyUp: -v.unit, ebiten.KeyDown: v.unit, ebiten.KeyPageUp: -v.scroll.room, ebiten.KeyPageDown: v.scroll.room,
		ebiten.KeyHome: -v.height, ebiten.KeyEnd: v.height,
	} {
		if repeats(key) {
			v.scroll.y += float64(by)
			v.scroll.limit()
			return guigui.HandleInputByWidget(v)
		}
	}
	return guigui.HandleInputResult{}
}

func (v *trailRows) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	u, line, at := v.unit, lineWidth(c), b.Bounds().Min
	for i := v.first; i < min(v.last, len(v.rows)); i++ {
		r := &v.rows[i]
		top := at.Y + r.top
		if r.heading {
			if i > 0 { // The header of the pane has a line too.
				fillRect(dst, image.Rect(at.X, top, at.X+v.width, top+line), theme.line)
			}
			end := top + r.height
			fillRect(dst, image.Rect(at.X, end-line, at.X+v.width, end), theme.line)
		}
		name, clr := r.sign()
		left, _ := v.place(r)
		drawIconIn(c, dst, name, image.Rect(at.X+left, top, at.X+left+16*u/27, top+u), clr)
	}
	if v.ring && c.IsFocused(v) {
		outline(dst, b.VisibleBounds(), theme.selection.fill, 2*line)
	}
}
