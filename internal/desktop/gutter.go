package desktop

import (
	"image"
	"strconv"
	"strings"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/textwidget"
)

// gutter shows the line numbers beside a text. Only those in view are in its own
// text. It gets its layout after the text, whose scroll position it needs.
type gutter struct {
	guigui.DefaultWidget
	view *entryView
	at   int // The line of the caret, from 0.

	numbers     textwidget.Text
	first, last int // The lines in view, from the last layout.
	built       int // The value of first at the last build.
}

func (v *gutter) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	k.WriteInt(v.at)
	k.WriteInt(v.first)
	k.WriteInt(v.last)
	k.WriteInt(int(v.view.y))
}

func (v *gutter) Build(c *guigui.Context, a *guigui.ChildAdder) error {
	a.AddWidget(&v.numbers)
	setMono(c, &v.numbers)
	v.numbers.SetMultiline(true)
	v.numbers.SetHorizontalAlign(textwidget.HorizontalAlignEnd)
	v.numbers.SetTextColor(theme.subtle)
	v.built = v.first
	var out strings.Builder
	var styles textwidget.Styles
	for i := v.first; i < v.last; i++ {
		start := out.Len()
		out.WriteString(strconv.Itoa(i + 1))
		if i == v.at {
			styles.SetColorInRange(start, out.Len(), theme.ink)
		}
		if i+1 < v.last {
			out.WriteByte('\n')
		}
	}
	v.numbers.SetValue(out.String())
	v.numbers.SetOverrideStyles(&styles, false)
	return nil
}

// Measure returns the width for the highest number.
func (v *gutter) Measure(c *guigui.Context, _ guigui.Constraints) image.Point {
	u := bw.UnitSize(c)
	digits := len(strconv.Itoa(v.view.text.LineCount()))
	return image.Pt(max(48*u/27, 2*(u/3)+int(float64(digits)*monoWidth(c))+1), 0)
}

func (v *gutter) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	r, high, y := b.Bounds(), bw.LineHeight(c), int(v.view.y)
	v.first = y / high
	v.last = min((y+r.Dy()+high-1)/high, v.view.text.LineCount())
	r.Max.X -= bw.UnitSize(c) / 3
	r.Min.Y += v.built*high - y
	r.Max.Y = r.Min.Y + max(0, v.last-v.built)*high
	l.LayoutWidget(&v.numbers, r)
}
