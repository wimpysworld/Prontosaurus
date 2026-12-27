package desktop

import (
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

// field is a text entry for one value of a control. It commits with Enter and
// when it loses the focus.
type field struct {
	label, problem bw.Text
	input          entry
	owner          any    // What the entry belongs to.
	value          string // The value in the document when the entry last agreed with it.
	failure        string // Why the last commit changed nothing.
	turn           func(again bool)
	leave          func() // Runs when Esc has nothing to restore.
}

// build shows value. It keeps an unfinished or a wrong entry until it gets
// another owner or another value. set puts a new entry in the document.
func (f *field) build(a *guigui.ChildAdder, label string, owner any, value string, set func(text string) error) {
	a.AddWidget(&f.label)
	a.AddWidget(&f.input)
	setText(&f.label, label, theme.ink, 1, false)
	if f.owner != owner || f.value != value {
		f.owner, f.value, f.failure = owner, value, ""
		// Unlike ForceSetValue, this also clears the undo history, which can
		// hold the entry for another owner. No handler is present yet.
		f.input.load(value)
	}
	f.input.OnValueChanged(func(_ *guigui.Context, text string, committed bool) {
		if !committed {
			return
		}
		f.failure = ""
		if text == f.value {
			return // The file can hold a value that set refuses.
		}
		if err := set(text); err != nil {
			f.failure = document.Capital(err.Error()) + "."
		} else {
			f.value = text
		}
	})
	f.input.OnHandleButtonInput(func(c *guigui.Context, _ *guigui.WidgetBounds) guigui.HandleInputResult {
		// Guigui takes these keys even when the entry has nothing to undo.
		if undo, redo := shortcutHistory(c); undo || redo {
			unfinished := f.input.Value() != f.value
			switch {
			case undo && unfinished:
				f.input.Undo()
			case redo && f.input.CanRedo():
				f.input.Redo()
			case !unfinished:
				f.turn(redo)
			}
			return guigui.HandleInputByWidget(&f.input)
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
			if f.failure == "" && f.input.Value() == f.value {
				f.leave()
			}
			f.failure, f.owner = "", nil // The next build loads the kept value.
			return guigui.HandleInputByWidget(&f.input)
		}
		enter := inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter)
		if !enter || ebiten.IsKeyPressed(ebiten.KeyShift) {
			return guigui.HandleInputResult{}
		}
		f.input.CommitWithCurrentInputValue()
		return guigui.HandleInputByWidget(&f.input)
	})
	f.input.SetVerticalAlign(bw.VerticalAlignMiddle)
	f.input.SetError(f.failure != "")
	if f.failure != "" {
		a.AddWidget(&f.problem)
		setNote(&f.problem, f.failure)
		setText(&f.problem, f.failure, theme.failure.text, 1, false)
	}
}

// artwork shows one image of a button.
type artwork struct {
	label          bw.Text
	choose, remove control
}

// form edits what is selected: a control, a panel or a device. Its bounds
// include the room for the focus rings at the sides.
type form struct {
	guigui.DefaultWidget
	doc     *document.Document
	choose  func(button document.ID, pressed bool)
	turn    func(again bool) // Undoes the last edit, or does it again.
	change  func(act func() error)
	command func(c *guigui.Context) bool // Runs a command of the window from an entry.
	remove  func()                       // Deletes the selection, and can ask first.
	scroll  *bw.Panel                    // The panel that contains the form.

	ring bool

	name, x, y, width, height field
	add, move                 picker
	copy, delete, hide        control
	list                      picker // The action list of a device.
	extender                  picker // Only for a colour file.
	route                     bw.Text
	steps                     steps
	size, problems, detail    bw.Text
	images                    [2]artwork    // Normal and pressed.
	focused                   guigui.Widget // The last stop that scroll brought into view.
	seen                      image.Rectangle
	bounds                    map[guigui.Widget]image.Rectangle // From the corner of the form.
}

func (v *form) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteUint64(v.doc.Revision)
	for _, f := range v.fields() {
		k.WriteString(f.failure)
	}
}

func (v *form) fields() []*field {
	var fields []*field
	rights := v.doc.Rights()
	if rights.Rename {
		fields = append(fields, &v.name)
	}
	if rights.Place {
		fields = append(fields, &v.x, &v.y, &v.width, &v.height)
	}
	return append(fields, v.steps.fields()...)
}

func (v *form) controls() []*control {
	return []*control{
		&v.copy, &v.delete, &v.hide,
		&v.images[0].choose, &v.images[0].remove, &v.images[1].choose, &v.images[1].remove,
	}
}

// partPickers and partControls return what changes the structure of the file.
func (v *form) partPickers() []*picker {
	var pickers []*picker
	if kinds, _ := v.doc.Adds(); len(kinds) > 0 {
		pickers = append(pickers, &v.add)
	}
	if v.doc.Rights().Move {
		pickers = append(pickers, &v.move)
	}
	return pickers
}

func (v *form) partControls() []*control {
	var controls []*control
	rights := v.doc.Rights()
	if rights.Copy {
		controls = append(controls, &v.copy)
	}
	if rights.Delete {
		controls = append(controls, &v.delete)
	}
	if rights.Hide {
		controls = append(controls, &v.hide)
	}
	return controls
}

// stops returns the widgets in the order that Tab visits them.
func (v *form) stops() []guigui.Widget {
	var stops []guigui.Widget
	rights := v.doc.Rights()
	if rights.Rename {
		stops = append(stops, &v.name.input)
	}
	if rights.Place {
		stops = append(stops, &v.x.input, &v.y.input, &v.width.input, &v.height.input)
	}
	for _, w := range v.partPickers() {
		stops = append(stops, w)
	}
	for _, w := range v.partControls() {
		stops = append(stops, w)
	}
	if !v.doc.ShownDevice().IsZero() {
		if v.doc.Traits().HasExtender {
			stops = append(stops, &v.extender)
		}
		stops = append(stops, &v.list)
	}
	if !v.doc.Actions().IsZero() {
		stops = append(stops, v.steps.stops()...)
	}
	button := v.doc.Button()
	if button.IsZero() || !v.doc.Traits().HasImages {
		return stops
	}
	for i := range v.images {
		stops = append(stops, &v.images[i].choose)
		if v.doc.HasImage(button, i == 1) {
			stops = append(stops, &v.images[i].remove)
		}
	}
	return stops
}

func (v *form) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	if v.doc.Actions().IsZero() {
		v.steps.at = stepPosition{}
	} else {
		v.steps.build(c, a, v.ring)
	}
	for _, f := range v.fields() {
		f.turn, f.leave, f.input.command = v.turn, v.steps.drop, v.command
	}
	for _, w := range v.controls() {
		w.ring = v.ring
	}
	part := v.doc.Part()
	rights := v.doc.Rights()
	if rights.Rename {
		record := part.Record()
		v.name.input.SetMultiline(true) // Shift and Enter start a line of the label.
		v.name.build(a, "Label", record, v.doc.Name(record), func(text string) error { return v.doc.Rename(record, text) })
	}
	if rights.Place {
		v.buildPlace(a, part.Control)
	}
	v.buildProblems(a, part.Record())
	v.buildParts(a, part)

	if device := v.doc.ShownDevice(); !device.IsZero() {
		a.AddWidget(&v.list)
		v.list.ring = v.ring
		v.list.set("Actions of", v.doc.Lists(device), v.doc.List, v.doc.SelectList)
		if v.doc.Traits().HasExtender {
			v.buildExtender(a, device)
		}
		route := v.doc.Route(device)
		setNote(&v.route, route)
		if route != "" {
			a.AddWidget(&v.route)
		}
		return nil
	}
	if button := v.doc.Button(); !button.IsZero() && v.doc.Traits().HasImages {
		v.buildImages(c, a, button)
	}
	a.AddWidget(&v.detail)
	if part.Control.IsZero() {
		setNote(&v.detail, v.doc.Traits().SelectHint)
	} else {
		setNote(&v.detail, v.doc.Describe())
		setText(&v.detail, v.detail.Value(), theme.ink, 1, false)
	}
	return nil
}

// buildParts shows what changes the structure of the file.
func (v *form) buildParts(a *guigui.ChildAdder, part document.Part) {
	for _, w := range v.partPickers() {
		a.AddWidget(w)
		w.ring = v.ring
	}
	for _, w := range v.partControls() {
		a.AddWidget(w)
	}
	kinds, names := v.doc.Adds()
	v.add.set("Add", names, -1, func(i int) {
		v.change(func() error { return v.doc.AddPart(kinds[i]) })
	})
	if v.doc.Rights().Move {
		slots, names := v.doc.Slots()
		v.move.set("Move to", names, -1, func(i int) {
			v.change(func() error { return v.doc.MovePart(part, slots[i]) })
		})
	}
	v.copy.text, v.delete.text, v.hide.text = "Copy", "Delete", "Hide"
	v.copy.act = func() {
		v.change(func() error { return v.doc.CopyPart(part, document.Slot{}) })
	}
	v.delete.act = v.remove
	hidden := v.doc.Hidden()
	if hidden {
		v.hide.text = "Show"
	}
	v.hide.act = func() {
		v.change(func() error {
			v.doc.SetHidden(part, !hidden)
			return nil
		})
	}
}

// buildExtender shows the stored values, because no source from Philips says
// which extender each one selects.
func (v *form) buildExtender(a *guigui.ChildAdder, device document.ID) {
	const highest = 16
	names := []string{"0, no extender"}
	for i := 1; i <= highest; i++ {
		names = append(names, strconv.Itoa(i))
	}
	current := int(v.doc.Extender(device))
	if current > highest {
		names, current = append(names, strconv.Itoa(current)), len(names)
	}
	a.AddWidget(&v.extender)
	v.extender.ring = v.ring
	v.extender.set("RF extender, stored value", names, current, func(i int) {
		if v.doc.Settled() {
			v.doc.SetExtender(device, uint8(i)) //nolint:gosec // The list is short.
		}
	})
}

func (v *form) buildProblems(a *guigui.ChildAdder, object document.ID) {
	list, fault := v.doc.ProblemsOf(object)
	setNote(&v.problems, list)
	if list != "" {
		a.AddWidget(&v.problems)
		clr := theme.warning.text
		if fault {
			clr = theme.failure.text
		}
		setText(&v.problems, list, clr, 1, false)
	}
}

// buildImages shows the two images of a button.
func (v *form) buildImages(c *guigui.Context, a *guigui.ChildAdder, button document.ID) {
	for i, state := range []string{"Normal", "Pressed"} {
		image, pressed := &v.images[i], i == 1
		a.AddWidget(&image.label)
		setNote(&image.label, state+" image: "+v.doc.ImageText(button, pressed))
		setText(&image.label, image.label.Value(), theme.ink, 1, false)
		a.AddWidget(&image.choose)
		image.choose.text = "Import"
		image.choose.act = func() { v.choose(button, pressed) }
		image.remove.text = "Remove"
		image.remove.act = func() {
			if v.doc.Settled() {
				c.SetFocused(&image.choose, true) // Remove goes away.
				v.doc.RemoveImage(button, pressed)
			}
		}
		if v.doc.HasImage(button, pressed) {
			a.AddWidget(&image.remove)
		}
	}
}

// buildPlace shows the position and the size of a control.
func (v *form) buildPlace(a *guigui.ChildAdder, control document.ID) {
	at, size := v.doc.Bounds(control)
	number := func(low, high int, set func(n int)) func(string) error {
		return func(text string) error {
			n, err := wholeNumber(text, low, high)
			if err == nil {
				set(n)
			}
			return err
		}
	}
	move := func(f *field, name string, n int, set func(n int)) {
		f.build(a, name, control, strconv.Itoa(n), number(math.MinInt16, math.MaxInt16, set))
	}
	resize := func(f *field, name string, n int, set func(n int)) {
		f.build(a, name, control, strconv.Itoa(n), number(1, v.doc.Traits().MaxSize, set))
	}
	// Two entries can change before the next build, so each one reads the other
	// value again.
	now := func() (at, size image.Point) { return v.doc.Bounds(control) }
	move(&v.x, "X", at.X, func(n int) { at, _ := now(); v.doc.MoveTo(control, image.Pt(n, at.Y)) })
	move(&v.y, "Y", at.Y, func(n int) { at, _ := now(); v.doc.MoveTo(control, image.Pt(at.X, n)) })
	resize(&v.width, "Width", size.X, func(n int) { _, size := now(); v.doc.Resize(control, image.Pt(n, size.Y)) })
	resize(&v.height, "Height", size.Y, func(n int) { _, size := now(); v.doc.Resize(control, image.Pt(size.X, n)) })

	for _, f := range []*field{&v.width, &v.height} {
		f.input.SetEditable(!v.doc.SizeFixed(control))
	}
	note := v.doc.SizeNote(control)
	setNote(&v.size, note)
	if note != "" {
		a.AddWidget(&v.size)
	}
}

func wholeNumber(text string, low, high int) (int, error) {
	n, err := strconv.ParseInt(strings.TrimSpace(text), 10, 32)
	if err != nil || int(n) < low || int(n) > high {
		return 0, fmt.Errorf("enter a whole number from %d to %d", low, high)
	}
	return int(n), nil
}

// column places the widgets of the form from the top down.
type column struct {
	c              *guigui.Context
	put            func(w guigui.Widget, r image.Rectangle)
	width, room, y int // The room is for the focus rings at the sides.
}

func (p *column) text(t *bw.Text) {
	height := t.Measure(p.c, guigui.FixedWidthConstraints(p.width-2*p.room)).Y
	p.put(t, image.Rect(p.room, p.y, p.width-p.room, p.y+height))
	p.y += height
}

func (p *column) row(height int, fields ...*field) {
	u := bw.UnitSize(p.c)
	step := (p.width - 2*p.room + u/2) / len(fields)
	label := fields[0].label.Measure(p.c, guigui.Constraints{}).Y
	for i, f := range fields {
		x := p.room + i*step
		p.put(&f.label, image.Rect(x, p.y, x+step-u/2, p.y+label))
		p.put(&f.input, image.Rect(x, p.y+label, x+step-u/2, p.y+label+height))
	}
	p.y += label + height + p.room // The room is for the focus ring too.
	for _, f := range fields {
		if f.failure != "" {
			p.text(&f.problem)
		}
	}
	p.y += u / 4
}

// full places a widget with its own room for a focus ring.
func (p *column) full(w guigui.Widget) {
	height := w.Measure(p.c, guigui.FixedWidthConstraints(p.width)).Y
	p.put(w, image.Rect(0, p.y, p.width, p.y+height))
	p.y += height
}

// pair places two controls beside each other. The second one can be nil.
func (p *column) pair(a, b *control) {
	height := a.Measure(p.c, guigui.Constraints{}).Y
	p.put(a, image.Rect(0, p.y, p.width/2, p.y+height))
	if b != nil {
		p.put(b, image.Rect(p.width/2, p.y, p.width, p.y+height))
	}
	p.y += height
}

// place gives put the bounds of each widget and returns the height.
func (v *form) place(c *guigui.Context, width int, put func(w guigui.Widget, r image.Rectangle)) int {
	u := bw.UnitSize(c)
	p := &column{c: c, put: put, width: width, room: ringRoom(c)}
	rights := v.doc.Rights()
	if rights.Rename {
		p.row(2*u, &v.name)
	}
	if rights.Place {
		p.row(u, &v.x, &v.y)
		p.row(u, &v.width, &v.height)
		if v.size.Value() != "" {
			p.text(&v.size)
			p.y += u / 2
		}
	}
	if v.problems.Value() != "" {
		p.text(&v.problems)
		p.y += u / 2
	}
	for _, w := range v.partPickers() {
		p.full(w)
	}
	parts := append(v.partControls(), nil)
	for i := 0; i+1 < len(parts); i += 2 {
		p.pair(parts[i], parts[i+1])
	}
	if len(parts) > 1 {
		p.y += u / 2
	}
	device := v.doc.ShownDevice()
	if !device.IsZero() {
		if v.doc.Traits().HasExtender {
			p.full(&v.extender)
		}
		if v.route.Value() != "" {
			p.text(&v.route)
			p.y += u / 2
		}
		p.full(&v.list)
	}
	if !v.doc.Actions().IsZero() {
		v.steps.place(p)
		p.y += u / 2
	}
	if !device.IsZero() {
		return p.y
	}
	button := v.doc.Button()
	for i := range v.images {
		if button.IsZero() || !v.doc.Traits().HasImages {
			break
		}
		w := &v.images[i]
		p.text(&w.label)
		var remove *control
		if v.doc.HasImage(button, i == 1) {
			remove = &w.remove
		}
		p.pair(&w.choose, remove)
		p.y += u / 4
	}
	p.text(&v.detail)
	return p.y
}

func (v *form) Measure(c *guigui.Context, constraints guigui.Constraints) image.Point {
	width, _ := constraints.FixedWidth()
	return image.Pt(width, v.place(c, width, func(guigui.Widget, image.Rectangle) {}))
}

func (v *form) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	v.bounds = map[guigui.Widget]image.Rectangle{}
	v.place(c, b.Bounds().Dx(), func(w guigui.Widget, r image.Rectangle) {
		v.bounds[w] = r
		l.LayoutWidget(w, r.Add(b.Bounds().Min))
	})
}

// Tick scrolls to a widget that gets the focus, because Tab can reach one that
// is out of view. It does so again when that widget moves or gets an error.
func (v *form) Tick(c *guigui.Context, _ *guigui.WidgetBounds) error {
	if v.doc.Actions() != v.steps.at.list {
		return nil // The window opened another file in this tick.
	}
	var focused guigui.Widget
	for _, w := range v.stops() {
		if c.IsFocusedOrHasFocusedDescendant(w) {
			focused = w
		}
	}
	r := v.bounds[focused]
	if focused == &v.steps.list {
		r = v.steps.list.row(c, r.Dx(), v.doc.Step).Add(r.Min)
	}
	for _, f := range v.fields() {
		if focused == &f.input && f.failure != "" {
			r = r.Union(v.bounds[&f.problem])
		}
	}
	if focused != v.focused || r != v.seen {
		v.focused, v.seen = focused, r
		if focused != nil {
			r.Min.Y -= bw.UnitSize(c) // The label.
			v.scroll.EnsureRectangleVisible(r)
		}
	}
	return nil
}
