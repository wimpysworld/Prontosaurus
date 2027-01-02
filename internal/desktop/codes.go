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
	"github.com/hajimehoshi/dialog"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

// codesView lists the infrared codes of the file in the place of the canvas.
type codesView struct {
	guigui.DefaultWidget
	ring bool
	show bool // The inspector must scroll to the actions and the selected one.

	search     entry
	take, give control // Import and export.
	heads      [len(codeHeads)]bw.Text
	view       scroller
	rows       codeRows
	note       bw.Text // In place of the rows.
	add        control // Under note.
	adds       bool    // The selection can get a code.
	empty      string  // What note says in a file without codes.
	reset      control
}

var codeHeads = [...]string{"Name", "Device", "Place", "Kind", "Carrier", "Length"}

const codeKindColumn = 3

// codeSource is all that the rows depend on.
type codeSource struct {
	file  document.ID
	edits uint64
	query string
}

func (v *codesView) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.search)
	v.search.hint, v.search.icon = "Search the codes", "search"
	v.search.SetVerticalAlign(bw.VerticalAlignMiddle)
	v.search.OnHandleButtonInput(func(*guigui.Context, *guigui.WidgetBounds) guigui.HandleInputResult {
		return guigui.HandleInputResult{}
	})
	v.take.text, v.give.text = "Import…", "Export…"
	for _, w := range []*control{&v.take, &v.give} {
		a.AddWidget(w)
		w.ring = v.ring
	}

	v.view.content, v.rows.scroll, v.rows.ring = &v.rows, &v.view, v.ring
	setText(&v.note, "No codes match.", theme.ink, 1, true)
	v.note.SetHorizontalAlign(bw.HorizontalAlignCenter)
	v.reset.text, v.reset.ring = "Clear the search", v.ring
	v.reset.act = func() {
		v.search.view.text.ForceSetValue("")
		c.SetFocused(&v.search, true) // The button goes away.
	}
	if len(v.rows.shown) == 0 {
		a.AddWidget(&v.note)
		v.note.SetMultiline(true)
		v.note.SetWrapMode(bw.WrapModeNormal)
		if len(v.rows.all) == 0 {
			setText(&v.note, v.empty, theme.ink, 1, true)
			if v.adds {
				a.AddWidget(&v.add)
			}
		} else {
			a.AddWidget(&v.reset)
		}
		return nil
	}
	for i := range v.heads {
		t := &v.heads[i]
		a.AddWidget(t)
		setText(t, codeHeads[i], theme.subtle, smallText, true)
		t.SetVerticalAlign(bw.VerticalAlignMiddle)
	}
	a.AddWidget(&v.view)
	return nil
}

// stops returns the widgets in the order that Tab visits them.
func (v *codesView) stops() []guigui.Widget {
	stops := []guigui.Widget{&v.search, &v.take, &v.give}
	switch {
	case len(v.rows.shown) > 0:
		stops = append(stops, &v.rows)
	case len(v.rows.all) > 0:
		stops = append(stops, &v.reset)
	case v.adds:
		stops = append(stops, &v.add)
	}
	return stops
}

// split returns the places of the tools, the column headings and the rows.
func (v *codesView) split(c *guigui.Context, r image.Rectangle) (tools, heads, rows image.Rectangle) {
	u := bw.UnitSize(c)
	tools, heads, rows = r, r, r
	tools.Max.Y = r.Min.Y + 11*u/9
	heads.Min.Y = tools.Max.Y
	heads.Max.Y = heads.Min.Y
	if len(v.rows.shown) > 0 {
		heads.Max.Y += u
	}
	rows.Min.Y = heads.Max.Y
	return tools, heads, rows
}

// columnsOf returns the places of the texts of a row. A narrow view has no room for
// the carrier and the length. The inspector shows them for the selected row.
func columnsOf(c *guigui.Context, r image.Rectangle) [len(codeHeads)]image.Rectangle {
	u := bw.UnitSize(c)
	px := func(n int) int { return n * u / 27 }
	var columns [len(codeHeads)]image.Rectangle
	widths := [...]int{0, 0, 0, px(88), px(68), px(58)}
	left := r.Min.X + u/3
	if r.Dx() < px(520) {
		widths[4], widths[5] = 0, 0
	}
	rest := r.Max.X - left - widths[3] - widths[4] - widths[5]
	widths[0], widths[1] = rest*14/42, rest*11/42
	widths[2] = rest - widths[0] - widths[1]
	for i, width := range widths {
		if width == 0 {
			continue
		}
		columns[i] = image.Rect(left, r.Min.Y, left+width-2*u/9, r.Max.Y)
		left += width
	}
	return columns
}

func (v *codesView) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u, room := bw.UnitSize(c), ringRoom(c)
	tools, heads, rows := v.split(c, b.Bounds())
	y := tools.Min.Y + (tools.Dy()-lineWidth(c)-u)/2
	x := tools.Max.X - u/3
	for _, w := range []*control{&v.give, &v.take} {
		_, _, _, width := w.place(c, image.Rectangle{})
		l.LayoutWidget(w, image.Rect(x-width, y, x, y+u).Inset(-room))
		x -= width + 2*u/9
	}
	left := tools.Min.X + u/3
	l.LayoutWidget(&v.search, image.Rect(left, y, min(x, left+10*u), y+u))
	for i, r := range columnsOf(c, heads) {
		l.LayoutWidget(&v.heads[i], r)
	}
	if n := &v.rows; n.follow {
		n.follow = false
		v.view.room = rows.Dy()
		v.view.show(image.Rect(0, n.at*u, rows.Dx(), (n.at+1)*u), 0)
	}
	l.LayoutWidget(&v.view, rows)

	note := rows.Inset(u / 2)
	note.Max.Y = note.Min.Y + v.note.Measure(c, guigui.FixedWidthConstraints(note.Dx())).Y
	l.LayoutWidget(&v.note, note)
	for _, w := range []*control{&v.reset, &v.add} {
		size := w.Measure(c, guigui.Constraints{})
		at := image.Pt(note.Min.X+(note.Dx()-size.X)/2, note.Max.Y+2*u/9-room)
		l.LayoutWidget(w, image.Rectangle{Min: at, Max: at.Add(size)})
	}
}

func (v *codesView) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteBool(len(v.rows.shown) > 0)
}

func (v *codesView) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	tools, heads, _ := v.split(c, b.Bounds())
	for _, r := range []image.Rectangle{tools, heads} {
		if r.Empty() {
			continue
		}
		fillRect(dst, r, theme.line)
		r.Max.Y -= lineWidth(c)
		fillRect(dst, r, theme.chrome)
	}
}

// codeRows are the rows of the table, which scroll. A file can have thousands of
// codes, so only the rows in view have widgets.
type codeRows struct {
	guigui.DefaultWidget
	all    []document.Code
	shown  []document.Code // Those that match the search.
	from   codeSource      // What shown shows.
	turns  int             // Grows with each change of shown.
	at     int             // The row of the selected action, or -1.
	scroll *scroller
	ring   bool
	pick   func(i int)
	follow bool // The next layout scrolls to the selected row.

	cells       guigui.WidgetSlice[*bw.Text] // One for each column of the rows in view.
	first, last int                          // The rows in view, from the last layout.
	built       int                          // The value of first at the last build.
	over        int                          // The row under the pointer, or -1.
}

// update brings the rows up to date.
func (v *codeRows) update(d *document.Document, query string) {
	query = strings.ToLower(strings.TrimSpace(query))
	now := codeSource{d.File(), d.Edits, query}
	if now != v.from {
		if now.file != v.from.file || now.edits != v.from.edits {
			v.all = d.Codes()
		}
		if now.file != v.from.file || now.query != v.from.query {
			v.scroll.reset()
		}
		v.from, v.shown = now, nil
		v.turns++
		for _, code := range v.all {
			if slices.ContainsFunc([]string{code.Name, code.Device, code.Place}, func(text string) bool {
				return strings.Contains(strings.ToLower(oneLine(text)), query)
			}) {
				v.shown = append(v.shown, code)
			}
		}
	}
	at := slices.IndexFunc(v.shown, d.IsSelectedCode)
	v.follow = v.follow || at >= 0 && at != v.at
	v.at = at
}

func oneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

func (v *codeRows) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteInt(v.turns)
	k.WriteInt(v.at)
	k.WriteInt(v.first)
	k.WriteInt(v.last)
	k.WriteBool(v.ring)
}

func (v *codeRows) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	v.built = min(v.first, len(v.shown))
	v.cells.SetLen(len(codeHeads) * max(0, min(v.last, len(v.shown))-v.built))
	for i, t := range v.cells.All() {
		a.AddWidget(t)
		c.SetPassthrough(t, true)
		code := &v.shown[v.built+i/len(codeHeads)]
		name := oneLine(code.Name)
		if name == "" {
			name = "(no name)"
		}
		length := timeText(lengthOf(code.Signal.Once) + lengthOf(code.Signal.Repeat))
		values := [len(codeHeads)]string{name, code.Device, code.Place, code.Kind, carrierText(code.Signal), length}
		setText(t, values[i%len(codeHeads)], theme.ink, 1, false)
		t.SetEllipsisString("…")
		t.SetVerticalAlign(bw.VerticalAlignMiddle)
	}
	return nil
}

// Measure fills the view, so that a click under the rows gets the focus too.
func (v *codeRows) Measure(c *guigui.Context, constraints guigui.Constraints) image.Point {
	width, _ := constraints.FixedWidth()
	return image.Pt(width, max(len(v.shown)*bw.UnitSize(c), v.scroll.room))
}

func (v *codeRows) row(c *guigui.Context, b *guigui.WidgetBounds, i int) image.Rectangle {
	r, u := b.Bounds(), bw.UnitSize(c)
	r.Min.Y += i * u
	r.Max.Y = r.Min.Y + u
	return r
}

// locked reports whether a row has a lock before its kind.
func (v *codeRows) locked(i int) bool { return v.shown[i].Kind == "Database" }

func (v *codeRows) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u := bw.UnitSize(c)
	for i, t := range v.cells.All() {
		row, column := v.built+i/len(codeHeads), i%len(codeHeads)
		if row >= len(v.shown) {
			break
		}
		r := columnsOf(c, v.row(c, b, row))[column]
		if column == codeKindColumn && v.locked(row) {
			r.Min.X += 18 * u / 27
		}
		l.LayoutWidget(t, r)
	}
	y := int(v.scroll.y)
	v.first = min(y/u, len(v.shown))
	v.last = min((y+v.scroll.room+u-1)/u, len(v.shown))
}

func (v *codeRows) rowAtCursor(c *guigui.Context, b *guigui.WidgetBounds) int {
	y := image.Pt(ebiten.CursorPosition()).Y - b.Bounds().Min.Y
	if i := y / bw.UnitSize(c); b.IsHitAtCursor() && y >= 0 && i < len(v.shown) {
		return i
	}
	return -1
}

func (v *codeRows) Tick(c *guigui.Context, b *guigui.WidgetBounds) error {
	if over := v.rowAtCursor(c, b); over != v.over {
		v.over = over
		guigui.RequestRedraw(v)
	}
	return nil
}

func (v *codeRows) CursorShape(c *guigui.Context, b *guigui.WidgetBounds) (ebiten.CursorShapeType, bool) {
	return ebiten.CursorShapePointer, v.rowAtCursor(c, b) >= 0
}

func (v *codeRows) HandlePointingInput(c *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	if !b.IsHitAtCursor() || !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		return guigui.HandleInputResult{}
	}
	i := v.rowAtCursor(c, b)
	c.SetFocused(v, true)
	if i >= 0 {
		v.pick(i)
	}
	return guigui.HandleInputByWidget(v)
}

func (v *codeRows) HandleButtonInput(c *guigui.Context, _ *guigui.WidgetBounds) guigui.HandleInputResult {
	// With a modifier, an arrow key belongs to a command.
	if len(v.shown) == 0 || ebiten.IsKeyPressed(ebiten.KeyAlt) || ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta) {
		return guigui.HandleInputResult{}
	}
	last, page := len(v.shown)-1, max(1, v.scroll.room/bw.UnitSize(c)-1)
	for key, to := range map[ebiten.Key]int{
		ebiten.KeyUp: v.at - 1, ebiten.KeyDown: v.at + 1, ebiten.KeyPageUp: v.at - page, ebiten.KeyPageDown: v.at + page,
		ebiten.KeyHome: 0, ebiten.KeyEnd: last,
	} {
		if repeats(key) {
			if to = max(0, min(to, last)); to != v.at {
				v.pick(to)
			}
			return guigui.HandleInputByWidget(v)
		}
	}
	return guigui.HandleInputResult{}
}

func (v *codeRows) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	u, ring := bw.UnitSize(c), v.ring && c.IsFocused(v)
	for i := v.first; i < min(v.last, len(v.shown)); i++ {
		r := v.row(c, b, i)
		switch {
		case i == v.at && ring: // Guigui draws no border with square corners.
			fillRect(dst, r, theme.selection.fill)
			fillRect(dst, r.Inset(2*u/27), theme.selection.wash)
		case i == v.at:
			fillRect(dst, r, theme.selection.wash)
		case i == v.over:
			fillRect(dst, r, theme.rowHover)
		}
		if v.locked(i) {
			kind := columnsOf(c, r)[codeKindColumn]
			drawIconIn(c, dst, "lock", image.Rect(kind.Min.X, r.Min.Y, kind.Min.X+14*u/27, r.Max.Y), theme.ink)
		}
	}
	if ring && v.at < 0 {
		outline(dst, b.VisibleBounds(), theme.selection.fill, 2*lineWidth(c))
	}
}

// buildCodes connects the view to the window.
func (w *window) buildCodes(c *guigui.Context) {
	v := &w.codes
	v.ring, v.search.command, v.rows.scroll = w.ring, w.command, &v.view
	w.properties.codes = w.inCodes
	if w.inCodes {
		v.rows.update(&w.doc, v.search.Value())
	}
	v.rows.pick = w.pickCode
	form := &w.properties.form
	v.empty, v.adds = cmp.Or(w.doc.CannotListCodes(false), "This configuration has no infrared codes."), false
	if devices, _ := w.doc.Devices(); slices.ContainsFunc(devices, w.doc.CanImportCodes) {
		if v.adds = form.steps.doc != nil && form.steps.canInsertCode(); !v.adds {
			v.empty += " Select a button or a key to add one."
		}
	}
	v.add.text, v.add.icon, v.add.ring = "Add IR code", "signal", w.ring
	v.add.act = func() {
		_, actions := form.titles()
		form.unfold(actions)
		w.rightOff = false
		form.steps.insert(document.KindIRCode)
	}
	for id, t := range map[commandID]*control{cmdImportCodes: &v.take, cmdExportCodes: &v.give} {
		s := w.state(c, id)
		t.off, t.act = s.off, func() { w.run(c, id) }
		t.hint, t.keys = s.hint(c, id)
	}
}

// showsCanvas reports whether the canvas is in view and has something to draw.
func (w *window) showsCanvas() bool { return !w.inCodes && !w.inScript && showsRemote(&w.doc) }

// turnView shows the canvas, or the script or the codes in its place. The command
// for the script or the codes also goes back to the canvas.
func (w *window) turnView(id commandID) {
	if !w.settle() {
		return
	}
	w.canvas.screen.end()
	w.inScript, w.inCodes = id == cmdScript && !w.inScript, id == cmdCodes && !w.inCodes
	switch {
	case w.inScript:
		w.script.library = document.ID{}
		w.focus = &w.structure.tree
		if text := w.script.shown(); text != nil {
			w.focus = text
		}
	case w.inCodes:
		v := &w.codes
		v.rows.update(&w.doc, v.search.Value())
		v.rows.follow = v.rows.at >= 0
		v.show = v.rows.follow
		w.focus = &v.search
		if len(v.rows.shown) > 0 {
			w.focus = &v.rows
		}
	case w.showsCanvas():
		w.focus = &w.canvas.screen
	default:
		w.focus = &w.structure.tree
	}
}

// pickCode selects the button or the key of a row, and its action.
func (w *window) pickCode(i int) {
	if !w.doc.SelectAction(w.codes.rows.shown[i].ActionPlace) {
		return
	}
	w.structure.tree.reveal()
	form := &w.properties.form
	_, actions := form.titles()
	form.unfold(actions)
	w.codes.show = true
}

// actionsTop returns the place of the group with the actions in the form, or 0.
func (v *form) actionsTop() int {
	_, actions := v.titles()
	for i := range v.groups.used {
		if g := v.groups.all.At(i); g.title == actions {
			return v.bounds[g].Min.Y
		}
	}
	return 0
}

// showCode scrolls the inspector to the actions, and to the one of the row that the
// person chose.
func (w *window) showCode(c *guigui.Context) {
	if !w.codes.show {
		return
	}
	w.codes.show = false
	form := &w.properties.form
	list := &form.steps.list
	if r, ok := form.bounds[list]; ok && list.at >= 0 {
		view := &w.properties.view
		view.head = form.actionsTop()
		view.y = float64(view.head)
		view.limit()
		view.show(list.row(c, list.at).Add(r.Min), bw.UnitSize(c)/3)
	}
}

// codeListState returns whether a list can go in the selected device, or come
// from it.
func (w *window) codeListState(imports bool) commandState {
	d := &w.doc
	switch {
	case d.File().IsZero():
		return commandState{off: true, why: w.whyNot("")}
	case imports && d.ReadOnly() != "":
		return commandState{off: true, why: w.whyNot("")}
	case !imports:
		return commandState{off: d.CannotExportCodes() != "", why: d.CannotExportCodes()}
	case d.CannotListCodes(true) != "":
		return commandState{off: true, why: d.CannotListCodes(true)}
	case d.Device.IsZero() || d.IsTimer():
		return commandState{off: true, why: "Select a device first."}
	}
	return commandState{}
}

func codeLists(title string) *dialog.FileBuilder {
	return dialog.File().Title(title).Filter("Code lists (*.csv)", "csv", "CSV").Filter("All files", "*")
}

// importCodes adds the codes of a list to the selected device.
func (w *window) importCodes() {
	if !w.settle() {
		return
	}
	read := w.doc.ImportCodes(w.doc.Device)
	w.load("import", choose(codeLists("Import a code list").Load), func(path string) (func(), error) {
		put, err := read(path)
		return func() {
			note, err := put()
			if err != nil {
				w.notice = failure("import", filepath.Base(path), document.Explain(err, false))
				return
			}
			w.edit(func() { w.notice = notice{} })
			if note != "" {
				w.notice = notice{level: 1, title: w.doc.Message + ".", text: note}
			}
		}, err
	})
}

// exportCodes writes the codes of the selected device to a list.
func (w *window) exportCodes() {
	if !w.settle() {
		return
	}
	write, left := w.doc.ExportCodes(w.doc.Device)
	chooser := codeLists("Export a code list").SetStartFile(fileName(w.doc.Name(w.doc.Device), "codes") + ".csv")
	w.exportFile(chooser, write, func(file string) string {
		switch {
		case left == 1:
			return "Exported " + file + " without 1 code that a list cannot hold"
		case left > 1:
			return fmt.Sprintf("Exported %s without %d codes that a list cannot hold", file, left)
		}
		return "Exported " + file
	})
}
