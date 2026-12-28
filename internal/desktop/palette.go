package desktop

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
)

// A tone is one accent in the three forms the window draws it.
type tone struct {
	fill color.RGBA // Graphics and edges.
	text color.RGBA // Small text on paper or chrome.
	wash color.RGBA // Shading behind ink, such as a selection.
}

// A palette holds the colour of each role. It never colours the screen of
// the remote.
type palette struct {
	bar, chrome, paper, raised color.RGBA // Surfaces: bars, panes, work area and entries, controls.
	line, edge                 color.RGBA // Dividers. The boundary of a control.
	ink, subtle, faint         color.RGBA // Text: main, secondary, disabled.
	hover, rowHover            color.RGBA // A button and a row under the pointer.
	onTone                     color.RGBA // Text and marks on a filled tone.

	accent    tone // The primary action and success.
	selection tone // The keyboard focus too.
	warning   tone
	failure   tone
	guide     tone // Guide lines and the mark of a changed file.
	mode      tone // The borders of the controls.

	scrim color.NRGBA // Over the window behind a dialog.
}

// The official Catppuccin colours, named beside each role.
var (
	mocha = catppuccin(palette{
		bar:       rgb(0x11111b),             // Crust
		chrome:    rgb(0x181825),             // Mantle
		paper:     rgb(0x1e1e2e),             // Base
		raised:    rgb(0x313244),             // Surface 0
		line:      rgb(0x313244),             // Surface 0
		edge:      rgb(0x6c7086),             // Overlay 0
		ink:       rgb(0xcdd6f4),             // Text
		subtle:    rgb(0xa6adc8),             // Subtext 0
		faint:     rgb(0x6c7086),             // Overlay 0
		onTone:    rgb(0x11111b),             // Crust
		accent:    tone{fill: rgb(0xa6e3a1)}, // Green
		selection: tone{fill: rgb(0x89b4fa)}, // Blue
		warning:   tone{fill: rgb(0xf9e2af)}, // Yellow
		failure:   tone{fill: rgb(0xf38ba8)}, // Red
		guide:     tone{fill: rgb(0xfab387)}, // Peach
		mode:      tone{fill: rgb(0xcba6f7)}, // Mauve

		scrim: color.NRGBA{0x11, 0x11, 0x1b, 153}, // Crust at 60%
	})
	latte = catppuccin(palette{
		bar:       rgb(0xdce0e8),             // Crust
		chrome:    rgb(0xe6e9ef),             // Mantle
		paper:     rgb(0xeff1f5),             // Base
		raised:    rgb(0xccd0da),             // Surface 0
		line:      rgb(0xbcc0cc),             // Surface 1
		edge:      rgb(0x7c7f93),             // Overlay 2
		ink:       rgb(0x4c4f69),             // Text
		subtle:    rgb(0x5c5f77),             // Subtext 1
		faint:     rgb(0x9ca0b0),             // Overlay 0
		onTone:    rgb(0xeff1f5),             // Base
		accent:    tone{fill: rgb(0x40a02b)}, // Green
		selection: tone{fill: rgb(0x1e66f5)}, // Blue
		warning:   tone{fill: rgb(0xdf8e1d)}, // Yellow
		failure:   tone{fill: rgb(0xd20f39)}, // Red
		guide:     tone{fill: rgb(0xfe640b)}, // Peach
		mode:      tone{fill: rgb(0x8839ef)}, // Mauve

		scrim: color.NRGBA{0x4c, 0x4f, 0x69, 77}, // Text at 30%
	})
	theme = &mocha
)

// Guigui rebuilds and redraws the whole tree when the colour mode changes.
// The root widget calls this before any other widget reads the palette.
func usePalette(mode ebiten.ColorMode) {
	theme = &mocha
	if mode == ebiten.ColorModeLight {
		theme = &latte
	}
}

// Many Latte accents are too pale to read on a light background. Derive
// every shade the same way: darken the official colour until graphics reach
// 3:1 on every surface that carries them, and small text reaches 4.5:1.
// Mocha's accents already pass, so they stay official.
func catppuccin(p palette) palette {
	p.hover = blend(p.raised, p.ink, 0.08)
	p.rowHover = blend(p.chrome, p.ink, 0.06)
	tones := []*tone{&p.accent, &p.selection, &p.warning, &p.failure, &p.guide, &p.mode}
	text := []color.RGBA{p.bar, p.chrome, p.paper, p.rowHover}
	graphics := []color.RGBA{p.bar, p.chrome, p.paper, p.raised, p.hover, p.rowHover}
	for _, t := range tones {
		// Ink keeps 4.5:1 on a quarter of any accent in either flavour.
		t.wash = blend(p.paper, t.fill, 0.25)
		graphics = append(graphics, t.wash)
	}
	p.edge = darken(p.edge, text, 3)
	for _, t := range tones {
		official := t.fill
		t.fill = darken(official, graphics, 3)
		t.text = darken(official, text, 4.5)
	}
	return p
}

func rgb(n uint32) color.RGBA {
	return color.RGBA{byte(n >> 16 & 255), byte(n >> 8 & 255), byte(n & 255), 255}
}

func blend(a, b color.RGBA, f float64) color.RGBA {
	mix := func(a, b uint8) uint8 { return uint8(float64(a)*(1-f) + float64(b)*f) }
	return color.RGBA{mix(a.R, b.R), mix(a.G, b.G), mix(a.B, b.B), 255}
}

func luminance(c color.RGBA) float64 {
	linear := func(v uint8) float64 {
		if s := float64(v) / 255; s > 0.04045 {
			return math.Pow((s+0.055)/1.055, 2.4)
		}
		return float64(v) / 255 / 12.92
	}
	return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
}

// The WCAG 2 contrast ratio between two opaque colours.
func contrast(a, b color.RGBA) float64 {
	hi, lo := luminance(a), luminance(b)
	if hi < lo {
		hi, lo = lo, hi
	}
	return (hi + 0.05) / (lo + 0.05)
}

// Scaling all three channels alike keeps the hue and saturation. A ground
// darker than the colour does not count, because darkening cannot help there.
func darken(c color.RGBA, grounds []color.RGBA, ratio float64) color.RGBA {
	out := c
	passes := func() bool {
		for _, g := range grounds {
			if luminance(c) < luminance(g) && contrast(out, g) < ratio {
				return false
			}
		}
		return true
	}
	for k := 1; k <= 255 && !passes(); k++ {
		out = blend(c, rgb(0), float64(k)/255)
	}
	return out
}
