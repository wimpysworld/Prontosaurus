package desktop

import (
	"fmt"
	"image"
	"time"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

// signal draws what an infrared code sends. A brace names the part that the
// remote sends once, and the part that it repeats.
type signal struct {
	guigui.DefaultWidget
	of           document.Signal
	once, repeat bw.Text
}

// lengthOf returns the time of some pulses with their gaps.
func lengthOf(times []time.Duration) time.Duration {
	var sum time.Duration
	for _, t := range times {
		sum += t
	}
	return sum
}

// carrierText returns the carrier of a signal, or a dash when nobody knows it.
func carrierText(s document.Signal) string {
	switch {
	case s.Carrier > 0:
		return fmt.Sprintf("%.1f kHz", s.Carrier/1000)
	case lengthOf(s.Once)+lengthOf(s.Repeat) > 0:
		return "None"
	}
	return "—"
}

func timeText(t time.Duration) string {
	switch ms := float64(t) / float64(time.Millisecond); {
	case ms == 0:
		return "—"
	case ms < 10:
		return fmt.Sprintf("%.1f ms", ms)
	default:
		return fmt.Sprintf("%.0f ms", ms)
	}
}

func (v *signal) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) {
	for _, times := range [][]time.Duration{v.of.Once, v.of.Repeat} {
		k.WriteInt(len(times))
		for _, t := range times {
			k.WriteInt64(int64(t))
		}
	}
}

func (v *signal) Build(_ *guigui.Context, a *guigui.ChildAdder) error {
	setText(&v.once, "Sent once", theme.ink, smallText, false)
	setText(&v.repeat, "Repeats", theme.ink, smallText, false)
	if len(v.of.Once) > 0 {
		a.AddWidget(&v.once)
	}
	if len(v.of.Repeat) > 0 {
		a.AddWidget(&v.repeat)
	}
	return nil
}

func (v *signal) Measure(c *guigui.Context, constraints guigui.Constraints) image.Point {
	width, _ := constraints.FixedWidth()
	return image.Pt(width, 92*bw.UnitSize(c)/27)
}

// split returns the places of the wave and of the line with the braces, and the
// x where the part that repeats starts.
func (v *signal) split(c *guigui.Context, r image.Rectangle) (wave, brace image.Rectangle, x int) {
	u := bw.UnitSize(c)
	wave = r.Inset(8 * u / 27)
	brace = wave
	brace.Min.Y = brace.Max.Y - bw.LineHeight(c)*7/8
	wave.Max.Y = brace.Min.Y - u/9
	once, repeat := lengthOf(v.of.Once), lengthOf(v.of.Repeat)
	x = wave.Min.X + int(float64(wave.Dx())*float64(once)/float64(max(1, once+repeat)))
	return wave, brace, x
}

// names returns the places of the two names. A name can be wider than its part,
// but it never covers the other one.
func (v *signal) names(c *guigui.Context, r image.Rectangle) (once, repeat image.Rectangle) {
	_, brace, x := v.split(c, r)
	gap := 2 * bw.UnitSize(c) / 9
	width := func(t *bw.Text, times []time.Duration) int {
		if len(times) == 0 {
			return 0
		}
		return t.Measure(c, guigui.Constraints{}).X
	}
	first, second := width(&v.once, v.of.Once), width(&v.repeat, v.of.Repeat)
	least := brace.Min.X
	if first > 0 {
		least += first + gap
	}
	at := max(min((x+brace.Max.X-second)/2, brace.Max.X-second), least)
	repeat = image.Rect(at, brace.Min.Y, at+second, brace.Max.Y)
	most := brace.Max.X - first
	if second > 0 {
		most = repeat.Min.X - gap - first
	}
	at = max(min((brace.Min.X+x-first)/2, most), brace.Min.X)
	return image.Rect(at, brace.Min.Y, at+first, brace.Max.Y), repeat
}

func (v *signal) Layout(c *guigui.Context, b *guigui.WidgetBounds, l *guigui.ChildLayouter) {
	once, repeat := v.names(c, b.Bounds())
	l.LayoutWidget(&v.once, once)
	l.LayoutWidget(&v.repeat, repeat)
}

// level is what a signal does in one column of the drawing.
type level struct{ on, off, ends bool } // ends tells whether it is on at the end.

// levels returns the levels of each column. A code can have thousands of times,
// so one column can be on and off.
func levels(s document.Signal, columns int) []level {
	all := make([]level, columns)
	total := max(1, lengthOf(s.Once)+lengthOf(s.Repeat))
	var now time.Duration
	for _, times := range [][]time.Duration{s.Once, s.Repeat} {
		for i, t := range times {
			if t == 0 {
				continue
			}
			from := int(float64(columns) * float64(now) / float64(total))
			now += t
			to := int(float64(columns) * float64(now) / float64(total))
			for x := from; x < min(max(to, from+1), columns); x++ {
				v := &all[x]
				v.ends = i%2 == 0
				v.on, v.off = v.on || v.ends, v.off || !v.ends
			}
		}
	}
	return all
}

func (v *signal) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	u, r, line := bw.UnitSize(c), b.Bounds(), lineWidth(c)
	basicwidgetdraw.DrawRoundedRect(c, dst, r, theme.paper, 2*u/9)
	border(c, dst, r, theme.line, 2*u/9, 1)
	wave, brace, x := v.split(c, r)
	if len(v.of.Repeat) > 0 {
		fillRect(dst, image.Rect(x, wave.Min.Y, wave.Max.X, wave.Max.Y), theme.selection.wash)
	}

	top, bottom := wave.Min.Y+u/3, wave.Max.Y
	was := false // Before the signal.
	for i, now := range levels(v.of, wave.Dx()/line) {
		column := image.Rect(wave.Min.X+i*line, top, wave.Min.X+(i+1)*line, bottom)
		switch {
		case now.on && !now.off && was:
			column.Max.Y = top + line
		case now.off && !now.on && !was:
			column.Min.Y = bottom - line
		}
		was = now.ends
		fillRect(dst, column, theme.ink)
	}

	once, repeat := v.names(c, r)
	v.drawBrace(c, dst, image.Rect(brace.Min.X, brace.Min.Y, x, brace.Max.Y), once)
	v.drawBrace(c, dst, image.Rect(x, brace.Min.Y, brace.Max.X, brace.Max.Y), repeat)
}

// drawBrace draws a line under a part, with a gap for its name.
func (v *signal) drawBrace(c *guigui.Context, dst *ebiten.Image, r, name image.Rectangle) {
	if name.Empty() {
		return
	}
	u, line := bw.UnitSize(c), lineWidth(c)
	r.Max.X = max(r.Min.X+line, r.Max.X-line) // A gap between the two braces.
	y, gap := (r.Min.Y+r.Max.Y)/2, u/9
	for _, x := range []int{r.Min.X, r.Max.X - line} {
		if x+line <= name.Min.X-gap || x >= name.Max.X+gap {
			fillRect(dst, image.Rect(x, y-4*u/27, x+line, y), theme.subtle)
		}
	}
	for _, side := range [][2]int{{r.Min.X, min(r.Max.X, name.Min.X-gap)}, {max(r.Min.X, name.Max.X+gap), r.Max.X}} {
		if side[0] < side[1] {
			fillRect(dst, image.Rect(side[0], y, side[1], y+line), theme.subtle)
		}
	}
}
