package desktop

import (
	"image"
	"strings"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// statusbar is the line at the bottom of the window. An empty text and its
// divider take no room.
type statusbar struct {
	guigui.DefaultWidget
	open      bool   // A file is open.
	problems  string // For example "2 problems".
	level     int    // 0 for none, 1 for a warning, 2 for an error.
	message   string // The last message.
	selection string // For example "Play · 54, 138 · 40 × 24".
	name      string // The start of selection that shortens, for example "Play", or empty.
	zoom      string // For example "200%".
	model     string // The remote and the used part of its limit.
	list      func() // Shows the list of problems, or hides it.
	choose    func() // Shows the remotes to choose from. Nil when the model cannot change.

	labels   [6]bw.Text
	dividers []int           // The x of each one, from the last Layout.
	count    int             // The width of the number of problems with its icon.
	remote   image.Rectangle // The place of the model with its arrow, from the last Layout.
}

// texts returns the texts in the order of the labels, from the left.
func (v *statusbar) texts() [6]string {
	if !v.open {
		return [6]string{"No file is open", v.message}
	}
	place := strings.TrimPrefix(v.selection[len(v.name):], " ")
	return [6]string{v.problems, v.message, v.name, place, v.zoom, v.model}
}

func (v *statusbar) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteBool(v.open)
	k.WriteInt(v.level)
	k.WriteBool(v.choose != nil)
	for _, text := range v.texts() {
		k.WriteString(text)
	}
}

func (v *statusbar) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	for i, text := range v.texts() {
		t, clr := &v.labels[i], theme.ink
		if !v.open || i == 1 || i == 5 && v.choose == nil {
			clr = theme.subtle
		}
		if text != "" {
			a.AddWidget(t)
		}
		setText(t, text, clr, 0.875, false)
		t.SetEllipsisString("…")
		t.SetVerticalAlign(bw.VerticalAlignMiddle)
	}
	return nil
}

func (v *statusbar) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	u, r, texts := bw.UnitSize(c), b.Bounds(), v.texts()
	gap := u / 2
	left, right := r.Min.X+u/3, r.Max.X-u/3
	v.dividers = v.dividers[:0]
	put := func(i, from, to int) {
		l.LayoutWidget(&v.labels[i], image.Rect(from, r.Min.Y, max(from, to), r.Max.Y))
	}
	width := func(i int) int { return v.labels[i].Measure(c, guigui.Constraints{}).X }

	if v.open {
		left += 19 * u / 27 // The icon and its gap.
	}
	put(0, left, left+width(0))
	left += width(0) + gap
	v.count = left - r.Min.X
	if texts[1] != "" {
		v.dividers = append(v.dividers, left)
	}
	left += gap
	for i := 5; i > 1; i-- {
		if texts[i] == "" {
			continue
		}
		if i == 2 {
			right += 2*gap - 4*u/27 // The place goes on after the name.
		} else if i < 5 {
			v.dividers = append(v.dividers, right+gap)
		}
		end := right
		if i == 5 && v.choose != nil {
			right -= 20 * u / 27 // The arrow and its gap.
		}
		from := max(right-width(i), left) // A long name must not cover the problems.
		put(i, from, right)
		if i == 5 {
			v.remote = image.Rect(from, r.Min.Y, end, r.Max.Y)
		}
		right = from - 2*gap
	}
	if texts[1] != "" {
		put(1, left, right) // It shortens first.
	}
}

// overProblems reports whether the pointer is over the number of problems.
func (v *statusbar) overProblems(b *guigui.WidgetBounds) bool {
	r := b.Bounds()
	r.Max.X = r.Min.X + v.count
	return v.open && b.IsHitAtCursor() && image.Pt(ebiten.CursorPosition()).In(r)
}

// overRemote reports whether the pointer is over a model that can change.
func (v *statusbar) overRemote(b *guigui.WidgetBounds) bool {
	return v.open && v.choose != nil && b.IsHitAtCursor() && image.Pt(ebiten.CursorPosition()).In(v.remote)
}

func (v *statusbar) HandlePointingInput(_ *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	if !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		return guigui.HandleInputResult{}
	}
	switch {
	case v.overProblems(b):
		v.list()
	case v.overRemote(b):
		v.choose()
	default:
		return guigui.HandleInputResult{}
	}
	return guigui.HandleInputByWidget(v)
}

func (v *statusbar) CursorShape(_ *guigui.Context, b *guigui.WidgetBounds) (ebiten.CursorShapeType, bool) {
	return ebiten.CursorShapePointer, v.overProblems(b) || v.overRemote(b)
}

func (v *statusbar) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	u, r := bw.UnitSize(c), b.Bounds()
	dst.Fill(theme.bar)
	for _, x := range v.dividers {
		vector.FillRect(dst, float32(x), float32(r.Min.Y+(r.Dy()-u/2)/2), float32(max(1, int(c.Scale()))), float32(u/2), theme.line, false)
	}
	if !v.open {
		return
	}
	name, clr := "ok", theme.accent.fill
	switch v.level {
	case 1:
		name, clr = "warn", theme.warning.fill
	case 2:
		name, clr = "error", theme.failure.fill
	}
	size := 14 * u / 27
	drawIcon(c, dst, name, image.Pt(r.Min.X+u/3, r.Min.Y+(r.Dy()-size)/2), size, clr)
	if v.choose != nil {
		drawIcon(c, dst, "chevd", image.Pt(v.remote.Max.X-size, r.Min.Y+(r.Dy()-size)/2), size, theme.ink)
	}
}
