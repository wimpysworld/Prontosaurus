package desktop

import (
	"image"
	"image/color"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/ebiten/v2"
)

func setText(t *bw.Text, value string, clr color.Color, scale float64, bold bool) {
	var style bw.TextStyle
	style.SetBold(bold)
	style.SetColor(clr)
	t.SetBaseStyle(&style)
	t.SetScale(scale)
	t.SetValue(value)
}

// setNote says in an empty area what goes there.
func setNote(t *bw.Text, value string) {
	setText(t, value, theme.subtle, 1, false)
	t.SetMultiline(true)
	t.SetWrapMode(bw.WrapModeNormal)
}

func border(c *guigui.Context, dst *ebiten.Image, r image.Rectangle, clr color.Color, radius int, width float64) {
	basicwidgetdraw.DrawRoundedRectBorder(c, dst, r, clr, clr, radius, float32(width*c.Scale()), basicwidgetdraw.RoundedRectBorderTypeRegular)
}
