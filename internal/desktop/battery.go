package desktop

import (
	"fmt"
	"image"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/wimpysworld/Prontosaurus/internal/ng"
)

// batteryFact is the label of the fact that has the meter.
const batteryFact = "Battery level"

// batteryText returns the text beside the meter, so that the level does not
// depend on colour alone. Nobody knows what charge a level stands for.
func batteryText(level int) string {
	text := fmt.Sprintf("%d of %d", level, ng.MaxBattery)
	if level < ng.MinBattery {
		text += ". Charge before a backup."
	}
	return text
}

// battery shows the level of a USB remote as a battery with segments.
type battery struct {
	guigui.DefaultWidget
	level int
}

func (v *battery) WriteStateKey(_ *guigui.Context, k *guigui.StateKeyWriter) { k.WriteInt(v.level) }

func (v *battery) Measure(c *guigui.Context, _ guigui.Constraints) image.Point {
	u := bw.UnitSize(c)
	return image.Pt(55*u/27, 18*u/27)
}

func (v *battery) Draw(c *guigui.Context, b *guigui.WidgetBounds, dst *ebiten.Image) {
	u, r := bw.UnitSize(c), b.Bounds()
	px := func(n int) int { return n * u / 27 }
	tip := r.Inset(px(6))
	tip.Min.X, tip.Max.X = r.Max.X-px(3), r.Max.X
	edge, fill := theme.subtle, theme.accent.fill
	if v.level < ng.MinBattery {
		edge, fill = theme.warning.fill, theme.warning.fill
	}
	fillRect(dst, tip, edge)
	r.Max.X -= px(3)
	border(c, dst, r, edge, px(4), 1)
	in, gap := r.Inset(px(3)), px(2)
	for i := range ng.MaxBattery {
		clr := theme.line
		if i < v.level {
			clr = fill
		}
		left := in.Min.X + i*(in.Dx()+gap)/ng.MaxBattery
		right := in.Min.X + (i+1)*(in.Dx()+gap)/ng.MaxBattery - gap
		fillRect(dst, image.Rect(left, in.Min.Y, right, in.Max.Y), clr)
	}
}
