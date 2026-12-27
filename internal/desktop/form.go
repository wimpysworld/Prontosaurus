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

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// field is a text entry for one value of a control. It commits with Enter and
// when it loses the focus.
type field struct {
	label, problem bw.Text
	input          bw.TextInput
	owner          any    // What the entry belongs to.
	value          string // The value in the document when the entry last agreed with it.
	failure        string // Why the last commit changed nothing.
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
		_, _ = f.input.ReadValueFrom(strings.NewReader(value))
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
			f.failure = capital(err.Error()) + "."
		} else {
			f.value = text
		}
	})
	f.input.OnHandleButtonInput(func(*guigui.Context, *guigui.WidgetBounds) guigui.HandleInputResult {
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

// form edits the selected button, or the actions of the selected device. Its
// bounds include the room for the focus rings at the sides.
type form struct {
	guigui.DefaultWidget
	doc    *document
	choose func(b *ccf.Button, pressed bool)
	scroll *bw.Panel // The panel that contains the form.

	ring bool

	name, x, y, width, height field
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
	k.WriteUint64(v.doc.revision)
	for _, f := range v.fields() {
		k.WriteString(f.failure)
	}
}

// button returns the selected button, or nil when the form shows a device.
func (v *form) button() any { return v.doc.button() }

// hasExtender reports whether the file is for a colour remote with CCF files.
func (v *form) hasExtender() bool { return v.doc.file != nil && v.doc.file.HasColor() }

func (v *form) fields() []*field {
	if v.button() == nil {
		return v.steps.fields()
	}
	return append([]*field{&v.name, &v.x, &v.y, &v.width, &v.height}, v.steps.fields()...)
}

func (v *form) controls() []*control {
	return []*control{&v.images[0].choose, &v.images[0].remove, &v.images[1].choose, &v.images[1].remove}
}

// icon returns the image that the button of a CCF file shows now.
func (v *form) icon(pressed bool) *ccf.Icon {
	b, ok := v.button().(*ccf.Button)
	if !ok {
		return nil
	}
	return b.States[panel.State(b, pressed)].Icon
}

// stops returns the widgets in the order that Tab visits them.
func (v *form) stops() []guigui.Widget {
	if v.button() == nil {
		stops := append([]guigui.Widget{&v.list}, v.steps.stops()...)
		if v.hasExtender() {
			stops = append([]guigui.Widget{&v.extender}, stops...)
		}
		return stops
	}
	stops := []guigui.Widget{&v.name.input, &v.x.input, &v.y.input, &v.width.input, &v.height.input}
	stops = append(stops, v.steps.stops()...)
	if v.doc.ng != nil {
		return stops
	}
	for i := range v.images {
		stops = append(stops, &v.images[i].choose)
		if v.icon(i == 1) != nil {
			stops = append(stops, &v.images[i].remove)
		}
	}
	return stops
}

func (v *form) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	v.steps.doc = v.doc
	v.steps.build(c, a, v.ring)
	if button := v.button(); button != nil {
		v.buildButton(a, v.doc.selected(), button)
		if b, ok := button.(*ccf.Button); ok {
			v.buildImages(c, a, b)
		}
		a.AddWidget(&v.detail)
		setNote(&v.detail, v.doc.describe())
		setText(&v.detail, v.detail.Value(), theme.ink, 1, false)
		v.buildProblems(a, button)
		return nil
	}
	device := v.doc.shownDevice()
	a.AddWidget(&v.list)
	v.list.ring = v.ring
	v.list.set("Actions of", v.doc.listsOf(device), v.doc.list, v.doc.selectList)
	switch device := device.(type) {
	case *ccf.Device:
		if v.hasExtender() {
			v.buildRoute(a, device)
		}
	case *pcf.Device:
		a.AddWidget(&v.route)
		setNote(&v.route, storedRoute(device))
	}
	v.buildProblems(a, device)
	return nil
}

// buildRoute shows the stored values, because no source from Philips says which
// extender or channel each one selects.
func (v *form) buildRoute(a *guigui.ChildAdder, device *ccf.Device) {
	const highest = 16
	names := []string{"0, no extender"}
	for i := 1; i <= highest; i++ {
		names = append(names, strconv.Itoa(i))
	}
	current := int(device.RFExtender)
	if current > highest {
		names, current = append(names, strconv.Itoa(current)), len(names)
	}
	a.AddWidget(&v.extender)
	v.extender.ring = v.ring
	v.extender.set("RF extender, stored value", names, current, func(i int) {
		v.doc.setExtender(device, uint8(i)) //nolint:gosec // The list is short.
	})
	channel := "unknown"
	if n, ok := v.doc.file.RFChannel(); ok {
		channel = strconv.Itoa(int(n))
	}
	a.AddWidget(&v.route)
	setNote(&v.route, "The value 0 sends infrared with no extender.\n\nRF channel of the file, stored value: "+channel+". You cannot change it here.")
}

func (v *form) buildProblems(a *guigui.ChildAdder, object any) {
	list, worst := v.doc.problemsOf(object)
	setNote(&v.problems, list)
	if list != "" {
		a.AddWidget(&v.problems)
		clr := theme.warning.text
		if worst == ccf.Fault {
			clr = theme.failure.text
		}
		setText(&v.problems, list, clr, 1, false)
	}
}

// buildImages shows the two images of a button, which can change only in a CCF
// file.
func (v *form) buildImages(c *guigui.Context, a *guigui.ChildAdder, button *ccf.Button) {
	for _, w := range v.controls() {
		w.ring = v.ring
	}
	for i, state := range []string{"Normal", "Pressed"} {
		image, pressed := &v.images[i], i == 1
		icon := v.icon(pressed)
		a.AddWidget(&image.label)
		setNote(&image.label, state+" image: "+v.doc.image(icon))
		setText(&image.label, image.label.Value(), theme.ink, 1, false)
		a.AddWidget(&image.choose)
		image.choose.text = "Import"
		image.choose.act = func() { v.choose(button, pressed) }
		image.remove.text = "Remove"
		image.remove.act = func() {
			c.SetFocused(&image.choose, true) // Remove goes away.
			v.doc.setImage(button, pressed, nil)
		}
		if icon != nil {
			a.AddWidget(&image.remove)
		}
	}
}

func (v *form) buildButton(a *guigui.ChildAdder, control, button any) {
	at, size := boundsOf(control)
	number := func(low, high int, set func(n int)) func(string) error {
		return func(text string) error {
			n, err := wholeNumber(text, low, high)
			if err == nil {
				set(n)
			}
			return err
		}
	}
	highest := math.MaxUint16
	if v.doc.ng != nil {
		highest = math.MaxInt16
	}
	move := func(f *field, name string, n int, set func(n int)) {
		f.build(a, name, control, strconv.Itoa(n), number(math.MinInt16, math.MaxInt16, set))
	}
	resize := func(f *field, name string, n int, set func(n int)) {
		f.build(a, name, control, strconv.Itoa(n), number(1, highest, set))
	}
	v.name.input.SetMultiline(true) // Shift and Enter start a line of the label.
	v.name.build(a, "Label", control, nameOf(button), func(text string) error { return v.doc.rename(button, text) })
	// Two entries can change before the next build, so each one reads the other
	// value again.
	now := func() (at, size image.Point) { return boundsOf(control) }
	move(&v.x, "X", at.X, func(n int) { at, _ := now(); v.doc.moveTo(control, image.Pt(n, at.Y)) })
	move(&v.y, "Y", at.Y, func(n int) { at, _ := now(); v.doc.moveTo(control, image.Pt(at.X, n)) })
	resize(&v.width, "Width", size.X, func(n int) { _, size := now(); v.doc.resize(control, image.Pt(n, size.Y)) })
	resize(&v.height, "Height", size.Y, func(n int) { _, size := now(); v.doc.resize(control, image.Pt(size.X, n)) })

	note := ""
	if icon := v.icon(false); icon != nil {
		note = fmt.Sprintf("The normal image sets the size on the screen, %d x %d. The width and height above have no visible effect until you remove it.", icon.Width, icon.Height)
	} else if v.doc.ng != nil {
		note = v.doc.sharedNote(button)
	}
	setNote(&v.size, note)
	if note != "" {
		a.AddWidget(&v.size)
	}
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
	button := v.button()
	if button != nil {
		p.row(2*u, &v.name)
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
	if button == nil {
		if v.hasExtender() {
			p.full(&v.extender)
		}
		if v.hasExtender() || v.doc.ng != nil {
			p.text(&v.route)
			p.y += u / 2
		}
		p.full(&v.list)
	}
	v.steps.place(p)
	p.y += u / 2
	if button == nil {
		return p.y
	}
	for i := range v.images {
		if v.doc.ng != nil {
			break
		}
		w := &v.images[i]
		p.text(&w.label)
		var remove *control
		if v.icon(i == 1) != nil {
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
	if list := v.doc.actions(); list == nil || list != v.steps.at.list {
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
		r = v.steps.list.row(c, r.Dx(), v.doc.step).Add(r.Min)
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
