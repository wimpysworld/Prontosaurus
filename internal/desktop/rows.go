package desktop

import (
	"image"
	"image/color"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

// smallText is the scale of the notes in the inspector.
const smallText = 0.875

// pool lends widgets of which each build needs another number.
type pool[T guigui.Widget] struct {
	all  guigui.WidgetSlice[T]
	used int
}

func (p *pool[T]) next() T {
	if p.used == p.all.Len() {
		p.all.SetLen(p.used + 1)
	}
	p.used++
	return p.all.At(p.used - 1)
}

// rows collects the rows of the inspector during a build, and places them in the
// layout after it.
type rows struct {
	c       *guigui.Context // Only during a build, as a.
	a       *guigui.ChildAdder
	ring    bool
	command func(c *guigui.Context) bool // Runs a command of the window from an entry.

	texts   pool[*bw.Text]
	facts   pool[*entry]
	remarks pool[*remark]

	places []func(p *column)
	stops  []guigui.Widget // In the order that Tab visits them.
	fields []*field
	tips   []labelTip
}

// labelTip is the tooltip of a label.
type labelTip struct {
	label *bw.Text
	text  string
}

func (r *rows) begin(c *guigui.Context, a *guigui.ChildAdder) {
	r.c, r.a = c, a
	r.texts.used, r.facts.used, r.remarks.used = 0, 0, 0
	r.places, r.stops, r.fields, r.tips = nil, nil, nil, nil
}

func (r *rows) place(put func(p *column)) { r.places = append(r.places, put) }

// column is where the next row goes. Its positions are from the corner of the
// form.
type column struct {
	c           *guigui.Context
	put         func(w guigui.Widget, r image.Rectangle)
	left, right int // Without the space at the sides.
	y, gap      int // The gap comes before the next row.
}

// px returns a length of the design in device pixels.
func (p *column) px(n int) int { return n * bw.UnitSize(p.c) / 27 }

// value returns where the column of the values starts.
func (p *column) value() int { return p.left + p.px(88+6) }

// take returns the top of a row of some height, and goes to the next one.
func (p *column) take(height int) int {
	top := p.y + p.gap
	p.y, p.gap = top+height, p.px(6)
	return top
}

func (p *column) height(t *bw.Text, width int) int {
	return t.Measure(p.c, guigui.FixedWidthConstraints(width)).Y
}

// text adds a text. One that wraps can have many lines.
func (r *rows) text(value string, clr color.Color, scale float64, wraps bool) *bw.Text {
	t := r.texts.next()
	r.a.AddWidget(t)
	t.SetMultiline(wraps) // First, because a single line drops the line ends.
	setText(t, value, clr, scale, false)
	t.SetWrapMode(bw.WrapModeNone)
	t.SetVerticalAlign(bw.VerticalAlignMiddle)
	if wraps {
		t.SetWrapMode(bw.WrapModeNormal)
		t.SetVerticalAlign(bw.VerticalAlignTop)
	}
	return t
}

// row adds a label and what put places beside it. The height is at least that
// of one line. Nil is one line.
func (r *rows) row(name string, height func(p *column) int, put func(p *column, box image.Rectangle)) *bw.Text {
	label := r.text(name, theme.subtle, 1, true)
	r.place(func(p *column) {
		u := p.px(27)
		width := p.px(88)
		words := p.height(label, width)
		pad := (u - bw.LineHeight(p.c)) / 2 // One line is in the middle of the row.
		high := u
		if height != nil {
			high = max(u, height(p))
		}
		top := p.take(max(high, pad+words))
		p.put(label, image.Rect(p.left, top+pad, p.left+width, top+pad+words))
		put(p, image.Rect(p.value(), top, p.right, top+high))
	})
	return label
}

// picker adds a picker, which has the room for its ring in its bounds.
func (r *rows) picker(name string, w *picker) {
	r.a.AddWidget(w)
	w.ring = r.ring
	r.stops = append(r.stops, w)
	r.row(name, nil, func(p *column, box image.Rectangle) { p.put(w, box.Inset(-ringRoom(p.c))) })
}

// note adds small text under a value.
func (r *rows) note(value string, clr color.Color) {
	r.noteAt(value, clr, (*column).value)
}

// noteAt does the same from another place at the left.
func (r *rows) noteAt(value string, clr color.Color, left func(p *column) int) {
	t := r.text(value, clr, smallText, true)
	r.place(func(p *column) {
		p.gap = p.px(3)
		height := p.height(t, p.right-left(p))
		top := p.take(height)
		p.put(t, image.Rect(left(p), top, p.right, top+height))
	})
}

// field adds the entry of a field, and why its last commit failed. The entry
// grows with its text up to some lines. A tool of the field is at its right.
func (r *rows) field(name string, f *field, least, most int) *bw.Text {
	r.fields = append(r.fields, f)
	r.stops = append(r.stops, &f.input)
	if f.tool != nil {
		r.a.AddWidget(f.tool)
		r.stops = append(r.stops, f.tool)
	}
	side := func(p *column) int { // The room for the tool and the gap before it.
		if f.tool == nil {
			return 0
		}
		return f.tool.Measure(p.c, guigui.Constraints{}).X + p.px(6) - 2*ringRoom(p.c)
	}
	label := r.row(name, func(p *column) int {
		height := f.input.Measure(p.c, guigui.FixedWidthConstraints(p.right-p.value()-side(p))).Y
		line := bw.LineHeight(p.c)
		return min(max(height, p.px(27)+(least-1)*line), p.px(27)+(most-1)*line)
	}, func(p *column, box image.Rectangle) {
		tool := image.Rect(box.Max.X-side(p)+p.px(6)-ringRoom(p.c), box.Min.Y-ringRoom(p.c), box.Max.X+ringRoom(p.c), box.Min.Y+p.px(27)+ringRoom(p.c))
		box.Max.X -= side(p)
		p.put(&f.input, box)
		if f.tool != nil {
			p.put(f.tool, tool)
		}
	})
	r.failure(f)
	return label
}

func (r *rows) failure(f *field) {
	f.problem = nil
	if f.failure != "" {
		r.place(func(p *column) { p.gap = p.px(3) })
		f.problem = r.remarkAt("error", f.failure, theme.failure.fill, theme.ink, smallText, (*column).value)
	}
}

// fact adds a value that cannot change here. The person can select and copy it.
// A bare one is in a file where nothing can change, so it has no lock.
func (r *rows) fact(name, value string, bare bool) {
	e := r.facts.next()
	r.a.AddWidget(e)
	e.command = r.command
	e.OnHandleButtonInput(func(*guigui.Context, *guigui.WidgetBounds) guigui.HandleInputResult {
		return guigui.HandleInputResult{}
	})
	e.SetEditable(false)
	e.bare = bare
	e.SetMultiline(true)
	e.SetWrapMode(bw.WrapModeNormal)
	e.SetVerticalAlign(bw.VerticalAlignMiddle)
	if e.Value() != value {
		e.load(value)
	}
	// The icon and the text of an entry start inside its border.
	width := func(p *column) int { return p.right - p.value() + p.px(8) }
	r.row(name, func(p *column) int {
		return e.Measure(p.c, guigui.FixedWidthConstraints(width(p))).Y
	}, func(p *column, box image.Rectangle) {
		box.Min.X = box.Max.X - width(p)
		p.put(e, box)
	})
}

// factsOf adds the facts of one group. Facts one after the other with the same
// reason have it once, under the last one.
func (r *rows) factsOf(d *document.Document, in document.Group) {
	var facts []document.Fact
	for _, f := range d.Facts() {
		if f.In == in {
			facts = append(facts, f)
		}
	}
	for i, f := range facts {
		if f.Label == "" {
			r.remark("info", f.Value, theme.subtle, theme.subtle)
			continue
		}
		r.fact(f.Label, f.Value, d.ReadOnly() != "")
		if f.Why != "" && (i+1 == len(facts) || facts[i+1].Why != f.Why) {
			r.note(f.Why, theme.subtle)
		}
	}
}

// remark adds a sentence that is not about one value.
func (r *rows) remark(icon, value string, mark, ink color.Color) {
	r.remarkAt(icon, value, mark, ink, smallText, func(p *column) int { return p.left })
}

// remarkAt does the same in a text size, from a place at the left.
func (r *rows) remarkAt(icon, value string, mark, ink color.Color, scale float64, left func(p *column) int) *remark {
	w := r.remarks.next()
	r.a.AddWidget(w)
	w.icon, w.mark, w.scale = icon, mark, scale
	setNote(&w.text, value)
	setText(&w.text, value, ink, scale, false)
	r.place(func(p *column) {
		height := w.Measure(p.c, guigui.FixedWidthConstraints(p.right-left(p))).Y
		top := p.take(height)
		p.put(w, image.Rect(left(p), top, p.right, top+height))
	})
	return w
}

// remark is an icon with a sentence.
type remark struct {
	guigui.DefaultWidget
	icon  string
	mark  color.Color
	scale float64 // Of the text.
	text  bw.Text
}

func (v *remark) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteString(v.icon)
	k.WriteFloat64(v.scale)
	r, g, b, _ := v.mark.RGBA()
	k.WriteUint64(uint64(r)<<32 | uint64(g)<<16 | uint64(b))
}

func (v *remark) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.text)
	return nil
}

// indent returns where the text starts.
func (v *remark) indent(c *guigui.Context) int { return 20 * bw.UnitSize(c) / 27 }

func (v *remark) Measure(c *guigui.Context, constraints guigui.Constraints) image.Point {
	width, _ := constraints.FixedWidth()
	return image.Pt(width, v.text.Measure(c, guigui.FixedWidthConstraints(width-v.indent(c))).Y)
}

func (v *remark) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	r := b.Bounds()
	r.Min.X += v.indent(c)
	l.LayoutWidget(&v.text, r)
}

func (v *remark) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	u := bw.UnitSize(c)
	size := 14 * u / 27
	top := (int(float64(bw.LineHeight(c))*v.scale) - size) / 2 // In the middle of the first line.
	drawIcon(c, dst, v.icon, b.Bounds().Min.Add(image.Pt(0, top)), size, v.mark)
}

// rule is the line under the last group.
type rule struct{ guigui.DefaultWidget }

func (v *rule) Draw(_ *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	r := b.Bounds()
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), theme.line, false)
}

// title is the header of the selection.
type title struct {
	guigui.DefaultWidget
	icon        string
	name, place bw.Text
}

func (v *title) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) { k.WriteString(v.icon) }

func (v *title) set(s document.Subject) {
	v.icon = nodeIcons[s.Kind]
	setText(&v.name, s.Name, theme.ink, 1, true)
	setText(&v.place, s.Place, theme.subtle, smallText, false)
}

func (v *title) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	for _, t := range []*bw.Text{&v.name, &v.place} {
		a.AddWidget(t)
		t.SetEllipsisString("…")
	}
	return nil
}

func (v *title) Measure(c *guigui.Context, constraints guigui.Constraints) image.Point {
	width, _ := constraints.FixedWidth()
	none := guigui.Constraints{}
	return image.Pt(width, v.name.Measure(c, none).Y+v.place.Measure(c, none).Y+2*(9*bw.UnitSize(c)/27))
}

// box returns the place of the box with the icon.
func (v *title) box(c *guigui.Context, r image.Rectangle) image.Rectangle {
	u := bw.UnitSize(c)
	size := 11 * u / 9
	at := r.Min.Add(image.Pt(u/2, (r.Dy()-size)/2))
	return image.Rectangle{Min: at, Max: at.Add(image.Pt(size, size))}
}

func (v *title) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u, r := bw.UnitSize(c), b.Bounds()
	name := image.Rect(v.box(c, r).Max.X+u/3, r.Min.Y+9*u/27, r.Max.X-u/2, r.Max.Y)
	name.Max.Y = name.Min.Y + v.name.Measure(c, guigui.Constraints{}).Y
	l.LayoutWidget(&v.name, name)
	l.LayoutWidget(&v.place, image.Rect(name.Min.X, name.Max.Y, name.Max.X, r.Max.Y-9*u/27))
}

func (v *title) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	r, u := v.box(c, b.Bounds()), bw.UnitSize(c)
	basicwidgetdraw.DrawRoundedRect(c, dst, r, theme.raised, 6*u/27)
	size := 18 * u / 27
	drawIcon(c, dst, v.icon, r.Min.Add(image.Pt((r.Dx()-size)/2, (r.Dy()-size)/2)), size, theme.ink)
}
