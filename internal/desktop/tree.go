package desktop

import (
	"image"
	"image/color"
	"slices"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

// tree is the list of the left pane.
type tree struct {
	guigui.DefaultWidget
	doc    *document.Document
	filter string // With a filter, every branch is open.
	ring   bool
	idle   bool                 // The focus is in another pane.
	menu   func(at image.Point) // The person asks for the context menu.
	clear  func()               // The button "Clear the filter".
	// try takes a click or a key on a line in the preview. Nil outside it.
	try func(n document.Node, byKey bool)

	note     bw.Text // In place of the rows.
	reset    control
	names    guigui.WidgetSlice[*bw.Text] // Only the rows in view.
	open     map[document.Part]bool
	turns    int // Grows with each change of open.
	nodes    []document.Node
	from     treeSource      // What nodes shows.
	marks    document.Marks  // The lines with a problem.
	marked   uint64          // The value of Revision that marks belongs to.
	area     image.Rectangle // The space for the rows.
	unit     int             // The height of a row.
	top      int             // The first row in view.
	visible  int             // How many rows fit.
	scrolled float64         // The part of a row that is left to scroll.
	over     int             // The row under the pointer, or -1.
	icons    map[treeIcon]*ebiten.Image

	renames bool // The entry name is over the selected line.
	name    field
	named   named       // What the entry renames.
	accept  func() bool // Puts the entry in the document, or shows why not.
}

// named is a part, or a hard key of a device.
type named struct {
	part document.Part
	list int
}

type treeIcon struct {
	name string
	size int
}

// treeSource is all that the result of Document.Tree depends on.
type treeSource struct {
	file         document.ID
	edits        uint64
	name, filter string
	turns        int
}

var nodeIcons = map[document.NodeKind]string{
	document.NodeFile: "file", document.NodeHome: "home", document.NodeDevice: "device", document.NodeMacroGroup: "macro",
	document.NodePanel: "panel", document.NodeFrame: "frame", document.NodeButton: "button",
	document.NodeKeys: "key", document.NodeKey: "key", document.NodeTimer: "timer", document.NodeActivity: "play",
}

func (v *tree) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteUint64(v.doc.Revision)
	k.WriteString(v.filter)
	k.WriteBool(v.ring)
	k.WriteBool(v.idle)
	k.WriteInt(v.turns)
	k.WriteInt(v.top)
	k.WriteInt(v.visible)
	k.WriteBool(v.renames)
	k.WriteString(v.name.failure)
}

// update brings the lines up to date. A large file has thousands of them.
func (v *tree) update() {
	if file := v.doc.File(); file != v.from.file {
		v.open = map[document.Part]bool{{}: true, {Device: v.doc.Device}: true}
		v.top, v.scrolled = 0, 0
	}
	now := treeSource{v.doc.File(), v.doc.Edits, v.doc.FileName(), v.filter, v.turns}
	if now == v.from {
		return
	}
	if v.filter != v.from.filter {
		v.top, v.scrolled = 0, 0
	}
	v.from = now
	v.nodes = v.doc.Tree(func(p document.Part) bool { return v.open[p] }, v.filter)
}

func (v *tree) fold(p document.Part, open bool) {
	v.open[p] = open
	v.turns++
}

func (v *tree) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	v.update()
	if v.marked != v.doc.Revision {
		v.marks, v.marked = v.doc.Marks(), v.doc.Revision
	}
	if len(v.nodes) == 0 {
		a.AddWidget(&v.note)
		setNote(&v.note, "No name contains “"+v.filter+"”")
		setText(&v.note, v.note.Value(), theme.ink, 1, true)
		v.note.SetHorizontalAlign(bw.HorizontalAlignCenter)
		a.AddWidget(&v.reset)
		v.reset.text, v.reset.ring, v.reset.act = "Clear the filter", v.ring, v.clear
		return nil
	}
	v.names.SetLen(max(0, min(v.visible, len(v.nodes)-v.top)))
	for i, t := range v.names.All() {
		a.AddWidget(t)
		c.SetPassthrough(t, true)
		n := v.nodes[v.top+i]
		if n.Kind == document.NodeHeading {
			setText(t, n.Text, theme.subtle, 0.875, true)
		} else {
			ink, _ := v.inks(n)
			setText(t, n.Text, ink, 1, n.Kind == document.NodeFile)
		}
		t.SetEllipsisString("…")
		t.SetVerticalAlign(bw.VerticalAlignMiddle)
	}
	if v.renames = v.renames && v.named == (named{v.doc.Part(), v.doc.List}); v.renames {
		// The entry of the inspector has more lines too, so nothing gets lost.
		v.name.input.SetMultiline(true)
		v.name.build(a, "Name", v.named, v.doc.SelectionName(), v.rename)
		v.name.end = func(keep bool) {
			if !keep || v.accept() {
				v.renames = false
			}
		}
	}
	return nil
}

// startRename opens an entry over the name of the selected line. It reports
// whether the line shows.
func (v *tree) startRename() bool {
	if len(v.nodes) == 0 || !v.isSelected(v.nodes[v.at()]) {
		return false
	}
	v.renames, v.named, v.name.stale = true, named{v.doc.Part(), v.doc.List}, true
	return true
}

func (v *tree) rename(name string) error {
	// Guigui also commits an entry that goes away, after another selection.
	if !v.renames || v.named != (named{v.doc.Part(), v.doc.List}) {
		return nil
	}
	return v.doc.RenameSelection(name)
}

// inks returns the colours of a name with its icon, and of the marks beside it.
func (v *tree) inks(n document.Node) (name, mark color.Color) {
	switch {
	case v.isSelected(n): // Subtle ink is too weak on the wash.
		return theme.ink, theme.ink
	case n.Hidden:
		return theme.subtle, theme.subtle
	}
	return theme.ink, theme.subtle
}

// state is a mark at the right of a line.
type state struct {
	icon string
	clr  color.Color
}

// states returns the marks of a line, from the right.
func (v *tree) states(n document.Node) []state {
	var states []state
	if marked, fault := v.marks.Of(n); fault {
		states = append(states, state{"error", theme.failure.fill})
	} else if marked {
		states = append(states, state{"warn", theme.warning.fill})
	}
	_, mark := v.inks(n)
	if n.Script {
		states = append(states, state{"script", mark})
	}
	if n.Hidden {
		states = append(states, state{"eyeoff", mark})
	}
	return states
}

func selectable(n document.Node) bool {
	return n.Kind != document.NodeHeading && n.Kind != document.NodeKeys
}

func (v *tree) isSelected(n document.Node) bool {
	s := v.doc.Selection
	for _, i := range s.Others {
		if isNodeOf(n, document.Selection{Device: s.Device, Panel: s.Panel, Control: i}) {
			return true
		}
	}
	return isNodeOf(n, s)
}

func isNodeOf(n document.Node, s document.Selection) bool {
	return selectable(n) && n.Part.Device == s.Device && n.Part.Panel == s.Panel && n.Index == s.Control &&
		(n.List == s.List || n.Kind == document.NodeTimer) // The line of a timer is for both of its lists.
}

// px returns a length of the design in device pixels.
func (v *tree) px(n int) int { return n * v.unit / 27 }

// row returns the place of a line, which must be in view.
func (v *tree) row(i int) image.Rectangle {
	r := v.area
	r.Min.Y += (i - v.top) * v.unit
	r.Max.Y = r.Min.Y + v.unit
	return r
}

// arrow returns where the space for the fold arrow of a line starts.
func (v *tree) arrow(n document.Node) int { return v.area.Min.X + v.px(6+14*n.Depth) }

// text returns where the name of a line starts.
func (v *tree) text(n document.Node) int { return v.arrow(n) + v.px(14+5+14+5) }

func (v *tree) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	v.area, v.unit = b.Bounds(), bw.UnitSize(c)
	v.visible = v.area.Dy() / v.unit
	v.top = max(0, min(v.top, len(v.nodes)-v.visible))
	if len(v.nodes) == 0 {
		r := v.area.Inset(v.unit / 2)
		r.Max.Y = r.Min.Y + v.note.Measure(c, guigui.FixedWidthConstraints(r.Dx())).Y
		l.LayoutWidget(&v.note, r)
		size := v.reset.Measure(c, guigui.Constraints{})
		at := image.Pt(r.Min.X+(r.Dx()-size.X)/2, r.Max.Y+v.px(6)-ringRoom(c))
		l.LayoutWidget(&v.reset, image.Rectangle{Min: at, Max: at.Add(size)})
		return
	}
	for i, t := range v.names.All() {
		if v.top+i >= len(v.nodes) {
			break
		}
		n, r := v.nodes[v.top+i], v.row(v.top+i)
		r.Max.X -= v.px(8)
		if n.Kind == document.NodeHeading {
			r.Min.X += v.px(9)
		} else {
			r.Min.X = v.text(n)
		}
		r.Max.X -= len(v.states(n)) * v.px(14+5)
		l.LayoutWidget(t, r)
	}
	if v.renames {
		i := v.at()
		r := v.row(i)
		r.Min.X = v.text(v.nodes[i]) - v.px(3) // Beside the icon.
		r.Max.Y = min(r.Min.Y+v.name.input.Measure(c, guigui.FixedWidthConstraints(r.Dx())).Y, v.area.Max.Y)
		l.LayoutWidget(&v.name.input, r)
	}
}

func (v *tree) Tick(_ *guigui.Context, b *guigui.WidgetBounds) error {
	if over := v.rowAtCursor(b); over != v.over {
		v.over = over
		guigui.RequestRedraw(v)
	}
	return nil
}

func (v *tree) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	if len(v.nodes) == 0 || !b.IsHitAtCursor() {
		return guigui.HandleInputResult{}
	}
	if _, delta := ebiten.ScrollDelta(); delta != 0 {
		if v.renames { // The line goes away under the entry.
			if !v.accept() {
				return guigui.HandleInputByWidget(v)
			}
			v.renames = false
		}
		v.scrolled -= delta * c.DeviceScale() / float64(v.unit)
		rows := int(v.scrolled)
		v.scrolled -= float64(rows)
		v.top = max(0, min(v.top+rows, len(v.nodes)-v.visible))
		return guigui.HandleInputByWidget(v)
	}
	right := inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight)
	if !right && !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		return guigui.HandleInputResult{}
	}
	c.SetFocused(v, true)
	i := v.rowAtCursor(b)
	if i < 0 {
		return guigui.HandleInputByWidget(v)
	}
	n, at := v.nodes[i], image.Pt(ebiten.CursorPosition())
	if x := at.X - v.arrow(n); !right && n.Folds && v.filter == "" && x >= 0 && x < v.px(14+5) {
		v.fold(n.Fold, !n.Open)
		return guigui.HandleInputByWidget(v)
	}
	if v.try != nil {
		if !right {
			v.try(n, false)
		}
		return guigui.HandleInputByWidget(v)
	}
	if v.doc.SelectNode(n) && right { // The commands of the menu are for the selection.
		v.menu(at)
	}
	return guigui.HandleInputByWidget(v)
}

// rowAtCursor returns the index of the line at the pointer, or -1.
func (v *tree) rowAtCursor(b *guigui.WidgetBounds) int {
	p := image.Pt(ebiten.CursorPosition())
	if len(v.nodes) == 0 || !b.IsHitAtCursor() || !p.In(v.area) {
		return -1
	}
	i := v.top + (p.Y-v.area.Min.Y)/v.unit
	if i >= min(len(v.nodes), v.top+v.visible) {
		return -1
	}
	return i
}

func (v *tree) CursorShape(_ *guigui.Context, b *guigui.WidgetBounds) (ebiten.CursorShapeType, bool) {
	i := v.rowAtCursor(b)
	return ebiten.CursorShapePointer, i >= 0 && v.nodes[i].Kind != document.NodeHeading
}

func (v *tree) HandleButtonInput(*guigui.Context, *guigui.WidgetBounds) guigui.HandleInputResult {
	// With a modifier, an arrow key belongs to a command.
	if len(v.nodes) == 0 || v.renames || ebiten.IsKeyPressed(ebiten.KeyAlt) || ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta) {
		return guigui.HandleInputResult{}
	}
	if v.try != nil && activates() {
		v.try(v.nodes[v.at()], true)
		return guigui.HandleInputByWidget(v)
	}
	last := len(v.nodes)
	for key, act := range map[ebiten.Key]func(){
		ebiten.KeyUp: func() { v.move(-1) }, ebiten.KeyDown: func() { v.move(1) },
		ebiten.KeyPageUp: func() { v.move(-v.visible) }, ebiten.KeyPageDown: func() { v.move(v.visible) },
		ebiten.KeyHome: func() { v.move(-last) }, ebiten.KeyEnd: func() { v.move(last) },
		ebiten.KeyLeft: v.leave, ebiten.KeyRight: v.enter,
	} {
		if d := inpututil.KeyPressDuration(key); d == 1 || d >= 24 && d%3 == 0 {
			act()
			return guigui.HandleInputByWidget(v)
		}
	}
	return guigui.HandleInputResult{}
}

// at returns the index of the selected line. When a closed branch or the filter
// hides it, at returns the line of its panel, of its device or of the file.
func (v *tree) at() int {
	s := v.doc.Selection
	for _, s := range []document.Selection{s, {Device: s.Device, Panel: s.Panel, Control: -1}, {Device: s.Device, Control: -1}} {
		if i := slices.IndexFunc(v.nodes, func(n document.Node) bool { return isNodeOf(n, s) }); i >= 0 {
			return i
		}
	}
	return 0
}

// move selects the line that is some rows away, and passes over the headings
// and the lines "Hard keys".
func (v *tree) move(by int) {
	at, step := v.at(), 1
	if by < 0 {
		step = -1
	}
	to := -1
	for i := at + step; i >= 0 && i < len(v.nodes); i += step {
		if selectable(v.nodes[i]) {
			to = i
			if (i-at)*step >= by*step {
				break
			}
		}
	}
	if to >= 0 {
		v.choose(to)
	}
}

func (v *tree) choose(i int) bool {
	ok := v.doc.SelectNode(v.nodes[i])
	if ok {
		v.bringIntoView(i)
	}
	return ok
}

// enter opens the branch of the selection. On a device that is open, it opens
// the hard keys, because their line cannot be the selection.
func (v *tree) enter() {
	n := v.nodes[v.at()]
	if n.Open && n.Part.Panel.IsZero() {
		if i := slices.IndexFunc(v.nodes, func(k document.Node) bool {
			return k.Kind == document.NodeKeys && k.Part == n.Part
		}); i >= 0 {
			n = v.nodes[i]
		}
	}
	if n.Folds && !n.Open && v.filter == "" {
		v.fold(n.Fold, true)
	}
}

// leave closes the branch of the selection, or selects the line above it in the
// structure. From a hard key, it does both.
func (v *tree) leave() {
	i := v.at()
	if n := v.nodes[i]; n.Open && v.filter == "" {
		v.fold(n.Fold, false)
		return
	}
	i = v.parent(i)
	if i >= 0 && v.nodes[i].Kind == document.NodeKeys {
		keys := v.nodes[i]
		if i = v.parent(i); v.choose(i) && v.filter == "" {
			v.fold(keys.Fold, false)
		}
	} else if i >= 0 {
		v.choose(i)
	}
}

// parent returns the index of the line that a line is under, or -1. No line is
// under a heading.
func (v *tree) parent(i int) int {
	depth := v.nodes[i].Depth
	for i--; i >= 0; i-- {
		if n := v.nodes[i]; n.Kind != document.NodeHeading && n.Depth < depth {
			return i
		}
	}
	return -1
}

func (v *tree) bringIntoView(to int) {
	if v.visible > 0 { // Zero before the first layout.
		// Two rows above keep the file and the first heading in view.
		v.top = max(min(v.top, to-2), to-v.visible+1, 0)
	}
}

// reveal opens the lines above the selection and brings it into view.
func (v *tree) reveal() {
	v.update()
	if len(v.nodes) == 0 {
		return
	}
	if v.filter == "" && !v.isSelected(v.nodes[v.at()]) {
		s := v.doc.Selection
		// Open the whole panel to find the frames around a control, or the whole
		// device to find a hard key.
		inside := func(p document.Part) bool {
			return p == document.Part{} || p.Device == s.Device && (p.Panel.IsZero() || p.Panel == s.Panel || s.List > 0)
		}
		shown := v.nodes
		v.nodes = v.doc.Tree(inside, "")
		if i := v.at(); v.isSelected(v.nodes[i]) {
			for i = v.parent(i); i >= 0; i = v.parent(i) {
				v.fold(v.nodes[i].Fold, true)
			}
		}
		v.nodes = shown
		v.update()
	}
	v.bringIntoView(v.at())
}

// menuPoint returns the place for a context menu that the keyboard opens.
func (v *tree) menuPoint() image.Point {
	if len(v.nodes) == 0 {
		return v.area.Min
	}
	i := max(v.top, min(v.at(), v.top+v.visible-1))
	return image.Pt(v.arrow(v.nodes[i])+v.px(14+5), v.row(i).Max.Y)
}

// drawIcon draws an icon from an image. A stroke of its path for each row in
// each frame makes the scrolling of a large file slow.
func (v *tree) drawIcon(c *guigui.Context, dst *ebiten.Image, name string, at image.Point, clr color.Color) {
	key := treeIcon{name, v.px(14)}
	icon := v.icons[key]
	if icon == nil {
		if v.icons == nil {
			v.icons = map[treeIcon]*ebiten.Image{}
		}
		icon = ebiten.NewImage(key.size, key.size)
		drawIcon(c, icon, name, image.Point{}, key.size, color.White)
		v.icons[key] = icon
	}
	var op ebiten.DrawImageOptions
	op.GeoM.Translate(float64(at.X), float64(at.Y))
	op.ColorScale.ScaleWithColor(clr)
	dst.DrawImage(icon, &op)
}

func (v *tree) Draw(c *guigui.Context, _ *guigui.WidgetBounds, dst *ebiten.Image) {
	ring := -1
	if v.ring && c.IsFocused(v) && len(v.nodes) > 0 {
		ring = v.at()
	}
	for i := v.top; i < min(len(v.nodes), v.top+v.visible); i++ {
		n, r := v.nodes[i], v.row(i)
		if n.Kind == document.NodeHeading {
			continue
		}
		fill := func(r image.Rectangle, clr color.Color) {
			vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), clr, false)
		}
		surface := theme.chrome
		switch {
		case v.isSelected(n) && v.idle:
			surface = theme.raised
		case v.isSelected(n):
			surface = theme.selection.wash
		case i == v.over:
			surface = theme.rowHover
		}
		inside := r
		if i == ring { // Guigui draws no border with square corners.
			fill(r, theme.selection.fill)
			inside = r.Inset(v.px(2))
		}
		fill(inside, surface)
		ink, mark := v.inks(n)
		size := v.px(14)
		at := image.Pt(v.arrow(n), r.Min.Y+(v.unit-size)/2)
		if n.Folds {
			name := "chevr"
			if n.Open {
				name = "chevd"
			}
			v.drawIcon(c, dst, name, at, mark)
		}
		v.drawIcon(c, dst, nodeIcons[n.Kind], at.Add(image.Pt(v.px(14+5), 0)), ink)
		right := r.Max.X - v.px(8) - size
		for _, s := range v.states(n) {
			v.drawIcon(c, dst, s.icon, image.Pt(right, at.Y), s.clr)
			right -= size + v.px(5)
		}
	}
	if len(v.nodes) > v.visible {
		length := max(v.unit, v.area.Dy()*v.visible/len(v.nodes))
		y := v.area.Min.Y + (v.area.Dy()-length)*v.top/(len(v.nodes)-v.visible)
		x := v.area.Max.X - v.px(2)
		basicwidgetdraw.DrawRoundedRect(c, dst, image.Rect(x-v.px(5), y, x, y+length), theme.edge, v.px(5)/2)
	}
}
