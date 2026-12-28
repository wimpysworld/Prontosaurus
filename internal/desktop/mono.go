package desktop

import (
	"bytes"
	_ "embed"
	"sync"

	"github.com/guigui-gui/guigui"
	bw "github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/textwidget"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// The variable font of the JetBrains Mono release 2.304. Its licence is in
// packaging/notices/jetbrains-mono.
//
//go:embed JetBrainsMono.ttf
var monoFont []byte

// monoFamily returns the font for Pronto Hex and scripts.
var monoFamily = sync.OnceValue(func() *textwidget.FontFamily {
	source, err := text.NewGoTextFaceSource(bytes.NewReader(monoFont))
	if err != nil {
		panic(err) // The font is a part of the program.
	}
	return textwidget.NewFontFamily([]textwidget.FaceSourceEntry{{FaceSource: source}}, nil)
})

func monoSize(c *guigui.Context) float64 { return bw.FontSize(c) * 12.5 / 13.5 }

// monoWidth returns the width of a character. Each one of the font is 0.6 em wide.
func monoWidth(c *guigui.Context) float64 { return 0.6 * monoSize(c) }

var contextualAlternates = text.MustParseTag("calt")

// setMono gives a text the font for Pronto Hex and scripts. The font joins some
// characters, such as != and =>, and that would hide what the person types.
func setMono(c *guigui.Context, t *textwidget.Text) {
	var style textwidget.Style
	style.SetWeight(text.WeightNormal)
	style.SetFeature(contextualAlternates, 0)
	t.SetBaseStyle(&style)
	t.SetFontFamily(monoFamily())
	t.SetFontSize(monoSize(c))
	t.SetLineHeight(float64(bw.LineHeight(c)))
	t.SetTabWidth(4 * monoWidth(c))
}
