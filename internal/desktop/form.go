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
)

// field is a text entry for one value of a control. It commits with Enter and
// when it loses the focus.
type field struct {
	label, problem bw.Text
	input          bw.TextInput
	child          *ccf.Child // The control that the entry belongs to.
	value          string     // The value in the document when the entry last agreed with it.
	failure        string     // Why the last commit changed nothing.
}

// build shows value. It keeps an unfinished or a wrong entry until the document
// has another control or another value. set puts a new entry in the document.
func (f *field) build(a *guigui.ChildAdder, label string, child *ccf.Child, value string, set func(text string) error) {
	a.AddWidget(&f.label)
	a.AddWidget(&f.input)
	setText(&f.label, label, theme.ink, 1, false)
	if f.child != child || f.value != value {
		f.child, f.value, f.failure = child, value, ""
		// Unlike ForceSetValue, this also clears the undo history, which can
		// hold the entry for another control. No handler is present yet.
		_, _ = f.input.ReadValueFrom(strings.NewReader(value))
	}
	f.input.OnValueChanged(func(_ *guigui.Context, text string, committed bool) {
		if !committed {
			return
		}
		f.failure = ""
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

// form edits the selected button. Its bounds include the room for the focus
// rings at the sides.
type form struct {
	guigui.DefaultWidget
	doc    *document
	choose func(b *ccf.Button, pressed bool)
	scroll *bw.Panel // The panel that contains the form.

	name, x, y, width, height field
	size, problems, detail    bw.Text
	images                    [2]artwork    // Normal and pressed.
	focused                   guigui.Widget // The last stop that scroll brought into view.
}

func (v *form) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteUint64(v.doc.revision)
	for _, f := range v.fields() {
		k.WriteString(f.failure)
	}
}

func (v *form) fields() []*field { return []*field{&v.name, &v.x, &v.y, &v.width, &v.height} }

func (v *form) controls() []*control {
	return []*control{&v.images[0].choose, &v.images[0].remove, &v.images[1].choose, &v.images[1].remove}
}

// icon returns the image that the button shows now.
func (v *form) icon(pressed bool) *ccf.Icon {
	b := v.doc.selected().Button
	return b.States[panel.State(b, pressed)].Icon
}

// stops returns the widgets in the order that Tab visits them.
func (v *form) stops() []guigui.Widget {
	var stops []guigui.Widget
	for _, f := range v.fields() {
		stops = append(stops, &f.input)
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
	child := v.doc.selected()
	button := child.Button
	position := func(set func(n int16)) func(string) error {
		return func(text string) error {
			n, err := wholeNumber(text, math.MinInt16, math.MaxInt16)
			if err == nil {
				set(int16(n)) //nolint:gosec // wholeNumber limits n.
			}
			return err
		}
	}
	size := func(side *uint16) func(string) error {
		return func(text string) error {
			n, err := wholeNumber(text, 1, math.MaxUint16)
			if err == nil {
				v.doc.resize(side, uint16(n)) //nolint:gosec // wholeNumber limits n.
			}
			return err
		}
	}
	v.name.input.SetMultiline(true) // Shift and Enter start a line of the label.
	v.name.build(a, "Label", child, textOf(button.Name), func(text string) error { return v.doc.rename(button, text) })
	v.x.build(a, "X", child, strconv.Itoa(int(child.X)), position(func(n int16) { v.doc.move(child, n, child.Y) }))
	v.y.build(a, "Y", child, strconv.Itoa(int(child.Y)), position(func(n int16) { v.doc.move(child, child.X, n) }))
	v.width.build(a, "Width", child, strconv.Itoa(int(button.Width)), size(&button.Width))
	v.height.build(a, "Height", child, strconv.Itoa(int(button.Height)), size(&button.Height))

	if icon := v.icon(false); icon != nil {
		a.AddWidget(&v.size)
		setNote(&v.size, fmt.Sprintf("The normal image sets the size on the screen, %d x %d. The width and height above have no visible effect until you remove it.", icon.Width, icon.Height))
	}
	if list, worst := v.doc.problemsOf(button); list != "" {
		a.AddWidget(&v.problems)
		setNote(&v.problems, list)
		clr := theme.warning.text
		if worst == ccf.Fault {
			clr = theme.failure.text
		}
		setText(&v.problems, list, clr, 1, false)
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
	a.AddWidget(&v.detail)
	setNote(&v.detail, v.doc.describe())
	setText(&v.detail, v.detail.Value(), theme.ink, 1, false)
	return nil
}

// place gives put the bounds of each widget and returns the height.
func (v *form) place(c *guigui.Context, width int, put func(w guigui.Widget, r image.Rectangle)) int {
	u, room, y := bw.UnitSize(c), ringRoom(c), 0
	left, right := room, width-room
	text := func(t *bw.Text) {
		height := t.Measure(c, guigui.FixedWidthConstraints(right-left)).Y
		put(t, image.Rect(left, y, right, y+height))
		y += height
	}
	row := func(height int, fields ...*field) {
		step := (right - left + u/2) / len(fields)
		label := fields[0].label.Measure(c, guigui.Constraints{}).Y
		for i, f := range fields {
			x := left + i*step
			put(&f.label, image.Rect(x, y, x+step-u/2, y+label))
			put(&f.input, image.Rect(x, y+label, x+step-u/2, y+label+height))
		}
		y += label + height + room // The room is for the focus ring too.
		for _, f := range fields {
			if f.failure != "" {
				text(&f.problem)
			}
		}
		y += u / 4
	}
	row(2*u, &v.name)
	row(u, &v.x, &v.y)
	row(u, &v.width, &v.height)
	if v.icon(false) != nil {
		text(&v.size)
		y += u / 2
	}
	if list, _ := v.doc.problemsOf(v.doc.selected().Button); list != "" {
		text(&v.problems)
		y += u / 2
	}
	for i := range v.images {
		w := &v.images[i]
		text(&w.label)
		height := w.choose.Measure(c, guigui.Constraints{}).Y
		put(&w.choose, image.Rect(0, y, width/2, y+height))
		if v.icon(i == 1) != nil {
			put(&w.remove, image.Rect(width/2, y, width, y+height))
		}
		y += height + u/4
	}
	text(&v.detail)
	return y
}

func (v *form) Measure(c *guigui.Context, constraints guigui.Constraints) image.Point {
	width, _ := constraints.FixedWidth()
	return image.Pt(width, v.place(c, width, func(guigui.Widget, image.Rectangle) {}))
}

func (v *form) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	v.place(c, b.Bounds().Dx(), func(w guigui.Widget, r image.Rectangle) { l.LayoutWidget(w, r.Add(b.Bounds().Min)) })
}

// Tick scrolls to a widget that gets the focus, because Tab can reach one that
// is out of view.
func (v *form) Tick(c *guigui.Context, b *guigui.WidgetBounds) error {
	if child := v.doc.selected(); child == nil || child.Button == nil {
		return nil // The window opened another file in this tick.
	}
	var focused guigui.Widget
	for _, w := range v.stops() {
		if c.IsFocusedOrHasFocusedDescendant(w) {
			focused = w
		}
	}
	if focused != v.focused {
		v.focused = focused
		v.place(c, b.Bounds().Dx(), func(w guigui.Widget, r image.Rectangle) {
			if w == focused {
				r.Min.Y -= bw.UnitSize(c) // The label.
				v.scroll.EnsureRectangleVisible(r)
			}
		})
	}
	return nil
}
