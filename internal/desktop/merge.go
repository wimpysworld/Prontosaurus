package desktop

import (
	"cmp"
	"fmt"
	"image"
	"path/filepath"
	"slices"
	"strings"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

// merge is the dialog that copies devices of a second file into the open one.
type merge struct {
	guigui.DefaultWidget
	source  *document.MergeSource // Nil while the dialog is closed.
	files   [2]string             // The second file and the open one, with their facts.
	name    string                // Of the second file.
	summary document.MergeSummary // Of the chosen devices.
	failure string                // Why the chosen devices cannot come across, or empty.
	turns   int                   // Grows with each change of the choice.
	preview func(chosen []document.ID) (document.MergeSummary, error)

	title, count, foot bw.Text
	chips              [2]bw.Text
	heads              [3]bw.Text
	comes, counts      [4]bw.Text
	note               bw.Text // In place of the entries of left.
	devices            mergeDevices
	left               mergeLeft
	views              [2]scroller // Of devices and of left.
	all, none          control
	cancel, accept     control
}

// partsWord names what the dialog lists.
func partsWord(s *document.MergeSource) string {
	if s.OfActivities() {
		return "activities"
	}
	return "devices"
}

func (v *merge) waits() bool { return v.source != nil }

// mergeFile asks for a second file, and then which of its devices to copy.
func (w *window) mergeFile() {
	if !w.settle() {
		return
	}
	w.load("merge", choose(configurations("Merge devices from a file").Load), func(path string) (func(), error) {
		c, err := document.Load(path)
		return func() { w.askMerge(c, filepath.Base(path)) }, err
	})
}

func (w *window) askMerge(c document.Configuration, name string) {
	if !w.settle() { // The person can type while the file is on its way.
		return
	}
	w.canvas.screen.end() // The pointer cannot go on behind a dialog.
	w.notice = notice{}
	source, err := w.doc.CanMerge(c)
	if err != nil {
		w.notice = failure("merge", name, document.Explain(err, false))
		return
	}
	devices := source.Devices()
	if len(devices) == 0 {
		w.notice = failure("merge", name, document.Message{Text: "The file has no " + partsWord(source) + " to copy."})
		return
	}
	var second document.Document
	second.Open(c)
	facts := func(d *document.Document, name string) string {
		text := d.RemoteFacts()
		return name + " · " + text[:max(strings.LastIndex(text, ","), 0)] // Without the number of hard keys.
	}
	v := &w.merge
	v.source, v.name, v.files = source, name, [2]string{facts(&second, name), facts(&w.doc, w.doc.FileName())}
	v.devices.rows, v.devices.on, v.devices.at = devices, make([]bool, len(devices)), 0
	v.devices.icon = "device"
	if source.OfActivities() {
		v.devices.icon = "play"
	}
	v.views[0].reset()
	v.preview = func(chosen []document.ID) (document.MergeSummary, error) { return w.doc.PreviewMerge(source, chosen) }
	v.update()
}

func (w *window) buildMerge() {
	v := &w.merge
	v.cancel.act = func() {
		v.source = nil
		w.focus = w.back
	}
	v.accept.act = func() {
		source, chosen := v.source, v.chosen()
		if source == nil { // A press and a key can come in the same tick.
			return
		}
		v.source = nil
		w.alter(func() error { return w.doc.MergeDevices(source, chosen) })
		w.focus = &w.structure.tree
	}
}

func (v *merge) chosen() []document.ID {
	var chosen []document.ID
	for i, d := range v.devices.rows {
		if v.devices.on[i] {
			chosen = append(chosen, d.ID)
		}
	}
	return chosen
}

// update makes the summary of the present choice.
func (v *merge) update() {
	v.summary, v.failure = document.MergeSummary{}, ""
	v.turns++
	v.views[1].reset()
	if chosen := v.chosen(); len(chosen) > 0 {
		summary, err := v.preview(chosen)
		if err != nil {
			v.failure = document.Explain(err, false).Text
		}
		v.summary = summary
	}
	v.left.entries = v.summary.Left
	v.left.turns = v.turns
	// The notes come after what is lost.
	slices.SortStableFunc(v.left.entries, func(a, b document.LeftBehind) int {
		switch {
		case a.Lost == b.Lost:
			return 0
		case a.Lost:
			return -1
		}
		return 1
	})
}

func (v *merge) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) { k.WriteInt(v.turns) }

func (v *merge) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	c.SetButtonInputReceptive(v, true)
	line := func(t *bw.Text, text string, subtle, small, bold bool) {
		a.AddWidget(t)
		ink, scale := theme.ink, 1.0
		if subtle {
			ink = theme.subtle
		}
		if small {
			scale = smallText
		}
		setText(t, text, ink, scale, bold)
		t.SetVerticalAlign(bw.VerticalAlignMiddle)
		t.SetEllipsisString("…")
	}
	line(&v.title, "", false, false, true)
	parts := partsWord(v.source)
	setText(&v.title, "Merge "+parts+" from "+v.name, theme.ink, 1.25, true)
	for i := range v.chips {
		line(&v.chips[i], v.files[i], false, true, false)
	}
	number := len(v.chosen())
	line(&v.count, fmt.Sprintf("%d of %d", number, len(v.devices.rows)), true, true, false)
	v.count.SetHorizontalAlign(bw.HorizontalAlignEnd)
	lost := 0
	for _, e := range v.summary.Left {
		if e.Lost {
			lost++
		}
	}
	behind := "What stays behind"
	if lost > 0 {
		behind += fmt.Sprintf(" (%d)", lost)
	}
	for i, text := range []string{document.Capital(parts) + " to add", "What comes across", behind} {
		line(&v.heads[i], text, false, false, true)
	}
	for i, text := range []string{"Labels, positions and sizes", "Images, at their present size", "Infrared codes", "Jumps and links inside the chosen " + parts} {
		n := v.numbers()[i]
		line(&v.comes[i], text, false, false, false)
		noun := [...]string{"control", "image", "code", "link"}[i]
		if n != 1 {
			noun += "s"
		}
		line(&v.counts[i], fmt.Sprintf("%d %s", n, noun), true, false, false)
		v.counts[i].SetHorizontalAlign(bw.HorizontalAlignEnd)
	}
	line(&v.foot, "The second file does not change. One Undo removes the whole merge.", true, false, false)

	v.devices.scroll, v.devices.toggle = &v.views[0], func(i int) {
		v.devices.on[i] = !v.devices.on[i]
		v.update()
	}
	v.left.scroll = &v.views[1]
	v.views[0].content, v.views[1].content = &v.devices, &v.left
	a.AddWidget(&v.views[0])
	if len(v.left.entries) > 0 {
		a.AddWidget(&v.views[1])
	} else {
		a.AddWidget(&v.note)
		switch {
		case v.failure != "":
			setNote(&v.note, "")
			setLead(&v.note, "Prontosaurus cannot merge these "+parts+".", " "+v.failure, theme.ink, theme.ink)
		case number == 0:
			setNote(&v.note, "")
			setLead(&v.note, "Choose the "+parts+" to add.", " What cannot come across appears here.", theme.ink, theme.subtle)
		default:
			setNote(&v.note, "")
			setLead(&v.note, "Nothing stays behind.", "", theme.ink, theme.ink)
		}
	}

	set := func(on bool) func() {
		return func() {
			for i := range v.devices.on {
				v.devices.on[i] = on
			}
			v.update()
		}
	}
	v.all.text, v.all.act = "Select all", set(true)
	v.none.text, v.none.act = "Select none", set(false)
	v.cancel.text = "Cancel"
	v.accept.text, v.accept.primary = "Merge "+partsText(number, parts), true
	v.accept.off = number == 0 || v.failure != ""
	if number == 0 {
		v.accept.text = "Merge " + parts
	}
	for _, w := range []*control{&v.all, &v.none, &v.cancel, &v.accept} {
		a.AddWidget(w)
		w.ring = true // As in a question, because the keys work at once.
	}
	return nil
}

func partsText(n int, parts string) string {
	if n == 1 {
		return "1 " + map[string]string{"devices": "device", "activities": "activity"}[parts]
	}
	return fmt.Sprintf("%d %s", n, parts)
}

func (v *merge) numbers() [4]int {
	s := &v.summary
	return [...]int{s.Controls, s.Images, s.Codes, s.Links}
}

// mergePlaces are the parts of the dialog.
type mergePlaces struct {
	title, foot           image.Rectangle
	chips                 [2]image.Rectangle
	heads                 [3]image.Rectangle
	devices, comes, stays image.Rectangle // The boxes under the headings.
	buttons               image.Rectangle // Under devices.
}

func (v *merge) places(c *guigui.Context, r image.Rectangle) mergePlaces {
	u := bw.UnitSize(c)
	px := func(n int) int { return n * u / 27 }
	in := r
	in.Min.X, in.Max.X = r.Min.X+px(20), r.Max.X-px(20)
	row := func(x0, x1, y, height int) image.Rectangle { return image.Rect(x0, y, x1, y+height) }

	var p mergePlaces
	p.title = row(in.Min.X, in.Max.X, r.Min.Y+px(14), u)
	x, limit := in.Min.X, (in.Dx()-px(36))/2
	for i := range v.chips {
		width := min(px(35)+v.chips[i].Measure(c, guigui.Constraints{}).X, limit)
		p.chips[i] = row(x, x+width, r.Min.Y+px(53), px(20))
		x += width + px(36)
	}
	p.foot = image.Rect(in.Min.X, r.Max.Y-2*(u/2)-u-lineWidth(c), in.Max.X, r.Max.Y)
	left, right, end := in.Min.X+px(300), in.Min.X+px(320), p.foot.Min.Y-u/2
	top := r.Min.Y + px(87)
	p.heads[0] = row(in.Min.X, left, top, u)
	p.heads[1] = row(right, in.Max.X, top, u)
	top += u
	p.buttons = row(in.Min.X, left, end-u, u)
	p.devices = image.Rect(in.Min.X, top, left, p.buttons.Min.Y-px(6))
	p.comes = row(right, in.Max.X, top, 4*u+px(9))
	p.heads[2] = row(right, in.Max.X, p.comes.Max.Y+px(9), u)
	p.stays = image.Rect(right, p.heads[2].Max.Y, in.Max.X, end)
	return p
}

func (v *merge) Measure(c *guigui.Context, _ guigui.Constraints) image.Point {
	u := bw.UnitSize(c)
	return image.Pt(920*u/27, 590*u/27)
}

func (v *merge) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u, room := bw.UnitSize(c), ringRoom(c)
	px := func(n int) int { return n * u / 27 }
	p := v.places(c, b.Bounds())
	title := p.title
	title.Min.X += u
	l.LayoutWidget(&v.title, title)
	for i, r := range p.chips {
		l.LayoutWidget(&v.chips[i], image.Rect(r.Min.X+px(26), r.Min.Y, r.Max.X-px(9), r.Max.Y))
	}
	for i, r := range p.heads {
		l.LayoutWidget(&v.heads[i], r)
	}
	count := p.heads[0]
	count.Min.X = count.Max.X - 3*u
	l.LayoutWidget(&v.count, count)
	for i := range v.comes {
		r := v.comesRow(c, p.comes, i)
		l.LayoutWidget(&v.counts[i], image.Rect(r.Max.X-4*u, r.Min.Y, r.Max.X, r.Max.Y))
		r.Min.X += px(20)
		r.Max.X -= 4 * u
		l.LayoutWidget(&v.comes[i], r)
	}
	// The rows stay clear of the round corners.
	l.LayoutWidget(&v.views[0], p.devices.Inset(u/9))
	l.LayoutWidget(&v.views[1], p.stays.Inset(u/9))
	l.LayoutWidget(&v.note, p.stays.Inset(px(10)))

	put := func(w *control, x, y int) int { // The left edge. It returns the right one.
		_, _, _, width := w.place(c, image.Rectangle{})
		l.LayoutWidget(w, image.Rect(x, y, x+width, y+u).Inset(-room))
		return x + width
	}
	x := put(&v.all, p.buttons.Min.X, p.buttons.Min.Y)
	put(&v.none, x+px(6), p.buttons.Min.Y)
	x = p.foot.Max.X
	y := p.foot.Min.Y + lineWidth(c) + u/2
	for _, w := range []*control{&v.accept, &v.cancel} {
		_, _, _, width := w.place(c, image.Rectangle{})
		put(w, x-width, y)
		x -= width + u/3
	}
	l.LayoutWidget(&v.foot, image.Rect(p.foot.Min.X, y, x, y+u))
}

func (v *merge) comesRow(c *guigui.Context, box image.Rectangle, i int) image.Rectangle {
	u := bw.UnitSize(c)
	side := 10 * u / 27
	y := box.Min.Y + 4*u/27 + i*u
	return image.Rect(box.Min.X+side, y, box.Max.X-side, y+u)
}

func (v *merge) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	u := bw.UnitSize(c)
	px := func(n int) int { return n * u / 27 }
	p := v.places(c, b.Bounds())
	icon := func(name string, x, size int, r image.Rectangle, clr tone) {
		drawIconIn(c, dst, name, image.Rect(x, r.Min.Y, x+size, r.Max.Y), clr.fill)
	}
	ink := tone{fill: theme.ink}
	icon("merge", p.title.Min.X, px(18), p.title, ink)
	for _, r := range p.chips {
		border(c, dst, r, theme.edge, r.Dy()/2, 1)
		icon("file", r.Min.X+px(8), px(14), r, ink)
	}
	icon("jump", p.chips[0].Max.X+px(9), px(18), p.chips[0], tone{fill: theme.subtle})
	for i, r := range []image.Rectangle{p.devices, p.comes, p.stays} {
		edge := theme.line
		if i == 0 {
			edge = theme.edge // Its rows are controls.
		}
		basicwidgetdraw.DrawRoundedRect(c, dst, r, theme.paper, px(6))
		border(c, dst, r, edge, px(6), 1)
	}
	for i, n := range v.numbers() {
		r := v.comesRow(c, p.comes, i)
		if n > 0 {
			icon("ok", r.Min.X, px(14), r, theme.accent)
		} else {
			icon("minus", r.Min.X, px(14), r, tone{fill: theme.subtle})
		}
	}
	line := b.Bounds()
	line.Min.Y = p.foot.Min.Y
	line.Max.Y = line.Min.Y + lineWidth(c)
	fillRect(dst, line, theme.line)
}

// stops returns the widgets in the order that Tab visits them.
func (v *merge) stops() []guigui.Widget {
	stops := []guigui.Widget{&v.devices, &v.all, &v.none}
	if len(v.left.entries) > 0 {
		stops = append(stops, &v.left)
	}
	return append(stops, &v.cancel, &v.accept)
}

// Tick takes the focus from the widgets behind the dialog.
func (v *merge) Tick(c *guigui.Context, _ *guigui.WidgetBounds) error {
	if v.waits() && !slices.ContainsFunc(v.stops(), c.IsFocused) {
		c.SetFocused(&v.devices, true)
	}
	return nil
}

func (v *merge) HandleButtonInput(c *guigui.Context, _ *guigui.WidgetBounds) guigui.HandleInputResult {
	pressed := inpututil.IsKeyJustPressed
	switch {
	case pressed(ebiten.KeyEscape):
		v.cancel.act()
	case pressed(ebiten.KeyTab):
		stops := v.stops()
		step := 1
		if ebiten.IsKeyPressed(ebiten.KeyShift) {
			step = len(stops) - 1
		}
		c.SetFocused(stops[(max(slices.IndexFunc(stops, c.IsFocused), 0)+step)%len(stops)], true)
	case (pressed(ebiten.KeyEnter) || pressed(ebiten.KeyNumpadEnter)) && !v.accept.off:
		v.accept.act()
	}
	// Nothing behind the dialog can have the other keys.
	return guigui.AbortHandlingInputByWidget(v)
}

// mergeDevices are the devices of the second file, each with a check box.
type mergeDevices struct {
	guigui.DefaultWidget
	rows   []document.MergeDevice
	icon   string // For a row that is no macro group.
	on     []bool // The chosen ones.
	at     int    // The row that the keys act on.
	toggle func(i int)
	scroll *scroller

	boxes        guigui.WidgetSlice[*check]
	names, notes guigui.WidgetSlice[*bw.Text]
	over         int // The row under the pointer, or -1.
}

func (v *mergeDevices) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) { k.WriteInt(v.at) }

func (v *mergeDevices) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	v.boxes.SetLen(len(v.rows))
	v.names.SetLen(len(v.rows))
	v.notes.SetLen(len(v.rows))
	for i, d := range v.rows {
		box, name, note := v.boxes.At(i), v.names.At(i), v.notes.At(i)
		box.on = v.on[i]
		contents := d.Contents
		if d.Macro {
			contents = "Macro group · " + contents
		}
		subtle := theme.subtle
		if i == v.at && c.IsFocused(v) { // Subtle ink is too weak on the wash.
			subtle = theme.ink
		}
		setText(name, cmp.Or(oneLine(d.Name), "(no name)"), theme.ink, 1, false)
		setText(note, contents, subtle, smallText, false)
		name.SetEllipsisString("…")
		note.SetEllipsisString("…")
		for _, w := range []guigui.Widget{box, name, note} {
			a.AddWidget(w)
			c.SetPassthrough(w, true)
		}
	}
	return nil
}

func mergeRowHeight(c *guigui.Context) int { return 44 * bw.UnitSize(c) / 27 }

// row returns the place of a row, from the corner of the widget.
func (v *mergeDevices) row(c *guigui.Context, width, i int) image.Rectangle {
	h := mergeRowHeight(c)
	return image.Rect(0, i*h, width, (i+1)*h)
}

// Measure fills the view, so that a click under the rows gets the focus too.
func (v *mergeDevices) Measure(c *guigui.Context, constraints guigui.Constraints) image.Point {
	width, _ := constraints.FixedWidth()
	return image.Pt(width, max(len(v.rows)*mergeRowHeight(c), v.scroll.room))
}

func (v *mergeDevices) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	px := func(n int) int { return n * bw.UnitSize(c) / 27 }
	for i := range v.rows {
		r := v.row(c, b.Bounds().Dx(), i).Add(b.Bounds().Min)
		box := r
		box.Min.X += px(7) - ringRoom(c)
		box.Max.X = box.Min.X + v.boxes.At(i).Measure(c, guigui.Constraints{}).X
		l.LayoutWidget(v.boxes.At(i), box)
		r.Min.X += px(61)
		r.Max.X -= px(12) // The room of the scroll thumb.
		stack(c, l, r, 0, v.names.At(i), v.notes.At(i))
	}
}

func (v *mergeDevices) rowAtCursor(c *guigui.Context, b *guigui.WidgetBounds) int {
	y := image.Pt(ebiten.CursorPosition()).Y - b.Bounds().Min.Y
	if i := y / mergeRowHeight(c); b.IsHitAtCursor() && y >= 0 && i < len(v.rows) {
		return i
	}
	return -1
}

func (v *mergeDevices) Tick(c *guigui.Context, b *guigui.WidgetBounds) error {
	if over := v.rowAtCursor(c, b); over != v.over {
		v.over = over
		guigui.RequestRedraw(v)
	}
	return nil
}

func (v *mergeDevices) CursorShape(c *guigui.Context, b *guigui.WidgetBounds) (ebiten.CursorShapeType, bool) {
	return ebiten.CursorShapePointer, v.rowAtCursor(c, b) >= 0
}

func (v *mergeDevices) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	if !b.IsHitAtCursor() || !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		return guigui.HandleInputResult{}
	}
	c.SetFocused(v, true)
	if i := v.rowAtCursor(c, b); i >= 0 {
		v.at = i
		v.toggle(i)
	}
	return guigui.HandleInputByWidget(v)
}

func (v *mergeDevices) HandleButtonInput(c *guigui.Context, _ *guigui.WidgetBounds) guigui.HandleInputResult {
	if inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		v.toggle(v.at)
		return guigui.HandleInputByWidget(v)
	}
	last, page := len(v.rows)-1, max(1, v.scroll.room/mergeRowHeight(c)-1)
	for key, to := range map[ebiten.Key]int{
		ebiten.KeyUp: v.at - 1, ebiten.KeyDown: v.at + 1, ebiten.KeyPageUp: v.at - page, ebiten.KeyPageDown: v.at + page,
		ebiten.KeyHome: 0, ebiten.KeyEnd: last,
	} {
		if repeats(key) {
			v.at = max(0, min(to, last))
			v.scroll.show(v.row(c, 0, v.at), 0)
			return guigui.HandleInputByWidget(v)
		}
	}
	return guigui.HandleInputResult{}
}

func (v *mergeDevices) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	px := func(n int) int { return n * bw.UnitSize(c) / 27 }
	for i, d := range v.rows {
		r := v.row(c, b.Bounds().Dx(), i).Add(b.Bounds().Min)
		switch {
		case i == v.at && c.IsFocused(v): // Guigui draws no border with square corners.
			fillRect(dst, r, theme.selection.fill)
			fillRect(dst, r.Inset(px(2)), theme.selection.wash)
		case i == v.over:
			fillRect(dst, r, theme.rowHover)
		}
		icon := v.icon
		if d.Macro {
			icon = "macro"
		}
		drawIconIn(c, dst, icon, image.Rect(r.Min.X+px(34), r.Min.Y, r.Min.X+px(52), r.Max.Y), theme.ink)
	}
}

// mergeLeft lists what stays behind. A file can have thousands of codes that
// cannot come across, so only the entries in view have widgets.
type mergeLeft struct {
	guigui.DefaultWidget
	entries []document.LeftBehind
	turns   int // Grows with each change of entries.
	scroll  *scroller

	texts       guigui.WidgetSlice[*bw.Text] // Of the entries in view.
	first, last int                          // The entries in view, from the last layout.
	built       int                          // The value of first at the last build.

	ruler bw.Text // Measures the entries.
	tops  []int   // Where each entry starts, and the end of the last one.
	from  [3]int  // The turns, the width and the unit that tops is for.
}

func (v *mergeLeft) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteInt(v.turns)
	k.WriteInt(v.first)
	k.WriteInt(v.last)
}

func setLeftBehind(t *bw.Text, e *document.LeftBehind) {
	t.SetMultiline(true)
	t.SetWrapMode(bw.WrapModeNormal)
	lead := ""
	if e.Place != "" {
		lead = e.Place + ": "
	}
	ink, scale := theme.ink, 1.0
	if !e.Lost {
		ink, scale = theme.subtle, smallText
	}
	setLead(t, lead, e.Reason, ink, ink)
	t.SetScale(scale)
}

func (v *mergeLeft) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.ruler) // It has no size, but a text needs a build to know the scale.
	v.built = min(v.first, len(v.entries))
	v.texts.SetLen(max(0, min(v.last, len(v.entries))-v.built))
	for i, t := range v.texts.All() {
		a.AddWidget(t)
		c.SetPassthrough(t, true)
		setLeftBehind(t, &v.entries[v.built+i])
	}
	return nil
}

func mergeTextRoom(c *guigui.Context) (left, right int) {
	u := bw.UnitSize(c)
	return u, 12 * u / 27
}

func (v *mergeLeft) Measure(c *guigui.Context, constraints guigui.Constraints) image.Point {
	width, _ := constraints.FixedWidth()
	u := bw.UnitSize(c)
	if from := [3]int{v.turns, width, u}; from != v.from {
		v.from, v.tops = from, append(v.tops[:0], 2*u/27)
		left, right := mergeTextRoom(c)
		y := v.tops[0]
		for i := range v.entries {
			setLeftBehind(&v.ruler, &v.entries[i])
			y += v.ruler.Measure(c, guigui.FixedWidthConstraints(width-left-right)).Y + 6*u/27
			v.tops = append(v.tops, y)
		}
	}
	return image.Pt(width, max(v.tops[len(v.tops)-1], v.scroll.room))
}

func (v *mergeLeft) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	left, right := mergeTextRoom(c)
	r, gap := b.Bounds(), 3*bw.UnitSize(c)/27
	for i, t := range v.texts.All() {
		if at := v.built + i; at < len(v.entries) {
			l.LayoutWidget(t, image.Rect(r.Min.X+left, r.Min.Y+v.tops[at]+gap, r.Max.X-right, r.Min.Y+v.tops[at+1]-gap))
		}
	}
	y := int(v.scroll.y)
	after := func(y int) int { // The first entry that starts below y.
		at, _ := slices.BinarySearch(v.tops[:len(v.entries)], y+1)
		return at
	}
	v.first, v.last = max(after(y)-1, 0), after(y+v.scroll.room)
}

func (v *mergeLeft) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	if !b.IsHitAtCursor() || !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		return guigui.HandleInputResult{}
	}
	c.SetFocused(v, true)
	return guigui.HandleInputByWidget(v)
}

func (v *mergeLeft) HandleButtonInput(c *guigui.Context, _ *guigui.WidgetBounds) guigui.HandleInputResult {
	s := v.scroll
	line, page := float64(bw.UnitSize(c)), float64(s.room-bw.UnitSize(c))
	for key, y := range map[ebiten.Key]float64{
		ebiten.KeyUp: s.y - line, ebiten.KeyDown: s.y + line, ebiten.KeyPageUp: s.y - page, ebiten.KeyPageDown: s.y + page,
		ebiten.KeyHome: 0, ebiten.KeyEnd: float64(s.height),
	} {
		if repeats(key) {
			s.y = y
			s.limit()
			return guigui.HandleInputByWidget(v)
		}
	}
	return guigui.HandleInputResult{}
}

func (v *mergeLeft) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	u, r := bw.UnitSize(c), b.Bounds()
	for i := v.first; i < min(v.last, len(v.entries)); i++ {
		name, clr := "warn", theme.warning.fill
		y := r.Min.Y + v.tops[i]
		if !v.entries[i].Lost {
			name, clr = "info", theme.subtle
			if i > 0 && v.entries[i-1].Lost {
				fillRect(dst, image.Rect(r.Min.X+7*u/27, y, r.Max.X-12*u/27, y+lineWidth(c)), theme.line)
			}
		}
		x := r.Min.X + 7*u/27
		drawIconIn(c, dst, name, image.Rect(x, y+3*u/27, x+14*u/27, y+3*u/27+20*u/27), clr)
	}
	if c.IsFocused(v) {
		outline(dst, b.VisibleBounds(), theme.selection.fill, 2*lineWidth(c))
	}
}
