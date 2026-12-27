package desktop

import (
	"image"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// splitter is the pointer area of the line between two panes. The window
// draws the line, in the middle of the area.
type splitter struct {
	guigui.DefaultWidget
	move  func(x int) // The pointer drags the line to this x.
	reset func()      // A double-click.

	held  bool
	grip  int   // From the line to the pointer.
	last  int   // The x of the pointer.
	until int64 // A press up to this tick is a double-click.
}

func (v *splitter) Measure(c *guigui.Context, _ guigui.Constraints) image.Point {
	u := bw.UnitSize(c)
	return image.Pt(5*u/27, u)
}

func (v *splitter) HandlePointingInput(_ *guigui.Context, b *guigui.WidgetBounds) guigui.HandleInputResult {
	x, _ := ebiten.CursorPosition()
	if b.IsHitAtCursor() && inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		if ebiten.Tick() <= v.until {
			v.until = 0
			v.reset() // Hold nothing: a drag would undo this.
			return guigui.HandleInputByWidget(v)
		}
		r := b.Bounds()
		v.held, v.grip, v.last = true, x-(r.Min.X+r.Dx()/2), x
		v.until = ebiten.Tick() + 30
		return guigui.HandleInputByWidget(v)
	}
	if !v.held {
		return guigui.HandleInputResult{}
	}
	if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		v.held = false
		return guigui.HandleInputResult{}
	}
	if x != v.last { // A click that is still must not change the width.
		v.last, v.until = x, 0
		v.move(x - v.grip)
	}
	return guigui.HandleInputByWidget(v)
}

func (v *splitter) CursorShape(*guigui.Context, *guigui.WidgetBounds) (ebiten.CursorShapeType, bool) {
	return ebiten.CursorShapeEWResize, true
}

// paneWidths returns the widths that the panes get in a body of this width.
// left and right are the widths that the person wants, or 0 for a hidden pane.
func paneWidths(c *guigui.Context, total, left, right int) (l, r int) {
	u := bw.UnitSize(c)
	short := 400*u/27 - (total - left - right) // What the centre needs from the panes.
	give := func(width, least int) int {
		by := max(0, min(short, width-least*u/27))
		short -= by
		return width - by
	}
	r = give(right, 320) // The right pane gives first.
	return give(left, 220), r
}
