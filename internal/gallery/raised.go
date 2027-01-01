package gallery

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"sync"
)

// The raised set is for each screen in its own colours. All sizes are in pixels.
// The smallest key has a border of 3, and its shadow falls in it.
const border = 3

type tone int

const (
	light tone = iota
	dark
	red
	green
	yellow
	blue
)

// A style draws the set for one screen.
type style struct {
	screen  Screen
	classic bool
	key     func(size image.Point, t tone, pressed bool) image.Image
	line    func(depth int) color.Color // From the outside of a line to its inside, 5 pixels.
	ink     [6]rgb                      // For each tone.
	inkDown [6]rgb
	behind  color.Color // Between the lines of a box and around its corners.
	page    color.Color // Nil without a background.
	title   [2]color.Color
}

type rgb = [3]uint8

func grey(v uint8) rgb { return rgb{v, v, v} }

func opaque(c rgb) color.NRGBA { return color.NRGBA{c[0], c[1], c[2], 255} }

// grey gives the tone of a key on a screen without colour.
func (t tone) grey() tone {
	if t == red || t == green {
		return dark
	}
	return min(t, dark)
}

// raised returns the set of Prontosaurus for each screen.
func raised() []Set {
	black, white := grey(0), grey(255)
	navy := rgb{24, 30, 40}
	four := palette{lit: [4]rgb{black, grey(80), grey(176), white}, shadow: grey(176)}
	screens := []style{
		{
			screen: FourGreys, classic: true, behind: color.White,
			key: func(size image.Point, t tone, pressed bool) image.Image {
				return crawford(size, (t.grey() == dark) != pressed, four)
			},
			line:    four.line,
			ink:     [6]rgb{black, white, white, white, black, black},
			inkDown: [6]rgb{white, black, black, black, white, white},
			title:   [2]color.Color{opaque(grey(80)), opaque(black)},
		},
		{
			screen: Colour, classic: true, behind: color.White,
			key: func(size image.Point, t tone, pressed bool) image.Image {
				if pressed {
					if t == light || t == yellow {
						t = dark
					} else {
						t = light
					}
				}
				return crawford(size, t != light && t != yellow, websafe[t])
			},
			line:    websafe[light].line,
			ink:     [6]rgb{black, white, white, white, black, white},
			inkDown: [6]rgb{white, black, black, black, white, black},
			title:   [2]color.Color{opaque(websafe[dark].lit[1]), opaque(websafe[dark].lit[0])},
		},
		{
			screen: SixteenGreys, behind: color.Transparent,
			key: func(size image.Point, t tone, pressed bool) image.Image {
				return smooth(size, greyFaces[t.grey()], pressed, true)
			},
			line:    four16.line,
			ink:     [6]rgb{grey(17), white, white, white, grey(17), grey(17)},
			inkDown: [6]rgb{grey(17), white, white, white, grey(17), grey(17)},
			page:    opaque(grey(204)),
			title:   [2]color.Color{opaque(grey(102)), opaque(grey(51))},
		},
		{
			screen: Colour, behind: color.Transparent,
			key: func(size image.Point, t tone, pressed bool) image.Image {
				return smooth(size, faces[t], pressed, false)
			},
			line:    slate.line,
			ink:     [6]rgb{navy, white, white, white, navy, white},
			inkDown: [6]rgb{navy, white, white, white, navy, white},
			page:    color.NRGBA{122, 142, 164, 255},
			title:   [2]color.Color{opaque(faces[dark][0]), opaque(faces[dark][1])},
		},
	}
	sets := make([]Set, len(screens))
	var wait sync.WaitGroup // The window waits for the sets when it opens.
	for n, s := range screens {
		wait.Go(func() { sets[n] = Set{Name: "Prontosaurus", Screen: s.screen, Classic: s.classic, Items: s.items()} })
	}
	wait.Wait()
	return sets
}

// palette holds the colours of a pattern, from # to +.
type palette struct {
	lit    [4]rgb
	shadow rgb
}

// line has a white line between two dark ones, as the frames of Dale Crawford do.
func (p palette) line(depth int) color.Color { return opaque(p.lit[[...]int{0, 3, 2, 1, 0}[depth]]) }

var (
	four16 = palette{lit: [4]rgb{grey(17), grey(102), grey(187), grey(255)}}
	slate  = palette{lit: [4]rgb{{24, 30, 40}, {92, 108, 128}, {176, 182, 190}, {246, 246, 242}}}
	// A Classic colour remote has only multiples of 51.
	websafe = [6]palette{
		light:  {[4]rgb{{51, 51, 51}, {102, 102, 102}, {204, 204, 204}, {255, 255, 255}}, grey(204)},
		dark:   {[4]rgb{{0, 0, 51}, {51, 51, 102}, {153, 153, 204}, {255, 255, 255}}, grey(204)},
		red:    {[4]rgb{{102, 0, 0}, {204, 0, 0}, {255, 153, 153}, {255, 255, 255}}, grey(204)},
		green:  {[4]rgb{{0, 51, 0}, {0, 102, 51}, {102, 204, 153}, {255, 255, 255}}, grey(204)},
		yellow: {[4]rgb{{102, 51, 0}, {153, 102, 0}, {255, 204, 51}, {255, 255, 204}}, grey(204)},
		blue:   {[4]rgb{{0, 0, 102}, {0, 51, 153}, {102, 153, 255}, {255, 255, 255}}, grey(204)},
	}
	// The top and the bottom of a face.
	greyFaces = [2][2]rgb{light: {grey(238), grey(170)}, dark: {grey(102), grey(51)}}
	faces     = [6][2]rgb{
		light:  {{246, 246, 242}, {176, 182, 190}},
		dark:   {{92, 108, 128}, {44, 54, 70}},
		red:    {{232, 84, 70}, {150, 28, 30}},
		green:  {{96, 176, 112}, {34, 106, 62}},
		yellow: {{250, 214, 96}, {204, 148, 30}},
		blue:   {{96, 146, 216}, {38, 78, 152}},
	}
)

// stretch returns the place in a pattern of each pixel of an edge. The dots need
// two pixels, so a longer edge repeats a pair in its middle. An odd length repeats
// one more pixel.
func stretch(length, odd int) []int {
	const centre = 17
	more := length - keySize
	places := make([]int, 0, length)
	for n := range keySize {
		if n == centre {
			for range more / 2 {
				places = append(places, centre, centre+1)
			}
		}
		places = append(places, n)
		if n == odd && more%2 == 1 {
			places = append(places, n)
		}
	}
	return places
}

// crawford draws a key from its pattern. Dale Crawford placed the odd pixel of some
// dotted lines nearer to a corner.
func crawford(size image.Point, down bool, p palette) image.Image {
	pattern := &lightKey
	if down {
		pattern = &darkKey
	}
	img := image.NewNRGBA(image.Rectangle{Max: size})
	places, left := stretch(size.Y, 21), stretch(size.Y, 24)
	for y := range size.Y {
		odd := 17
		switch y {
		case 4:
			odd = 8
		case 5:
			odd = 7
			if down {
				odd = 8
			}
		case 32:
			odd = 12
		}
		for x, from := range stretch(size.X, odd) {
			row := places[y]
			if x == 5 {
				row = left[y]
			}
			c := grey(255)
			switch pattern[row][from] {
			case '#':
				c = p.lit[0]
			case 'o':
				c = p.lit[1]
			case '.':
				c = p.lit[2]
			case '+':
				c = p.lit[3]
			case ',':
				c = p.shadow
			}
			img.SetNRGBA(x, y, opaque(c))
		}
	}
	return img
}

// distance is negative in a box with one sharper corner at the top left.
func distance(x, y, w, h, radius, sharp float64) float64 {
	if x < w/2 && y < h/2 {
		radius = sharp
	}
	x, y = math.Abs(x-w/2)-w/2+radius, math.Abs(y-h/2)-h/2+radius
	return math.Hypot(max(x, 0), max(y, 0)) + min(max(x, y), 0) - radius
}

// smooth draws the same key with a shaded face.
func smooth(size image.Point, face [2]rgb, pressed, greys bool) image.Image {
	// Each column in the middle is the same.
	narrow := image.Pt(keySize, size.Y)
	w, h := float64(narrow.X-2*border), float64(narrow.Y-2*border)
	radius := 0.44 * w
	away := func(x, y float64) float64 { return distance(x, y, w, h, radius, radius/3) }
	mix := func(a, b [3]float64, by float64) [3]float64 {
		by = max(0, min(by, 1))
		for n := range a {
			a[n] += (b[n] - a[n]) * by
		}
		return a
	}
	floats := func(c rgb) [3]float64 { return [3]float64{float64(c[0]), float64(c[1]), float64(c[2])} }
	top, bottom, black, white := floats(face[0]), floats(face[1]), [3]float64{}, floats(grey(255))
	// at returns a colour and its alpha.
	at := func(x, y float64) ([3]float64, float64) {
		d := away(x, y)
		if d > 0 {
			under := away(x-border, y-border)
			switch {
			case under > 0:
				return black, 0
			case greys:
				return floats(grey(136)), 1
			}
			return black, 0.32 * min(1, -under/1.5)
		}
		lit := (away(x-.5, y) - away(x+.5, y) + away(x, y-.5) - away(x, y+.5)) / 1.42
		down := y / h
		if pressed {
			lit, down = -lit, 1-down
		}
		c := mix(top, bottom, down)
		fade := 1 - (-d-1)/2.6
		switch {
		case d > -1 && lit > 0:
			return mix(bottom, black, .72), 1
		case d > -1:
			return mix(bottom, black, .86), 1
		case d > -3 && lit > 0:
			return mix(c, white, .85*lit*fade), 1
		case d > -3:
			return mix(c, black, -.62*lit*fade), 1
		}
		return c, 1
	}
	parts := 4 // The edge is smooth, but 16 greys have no alpha.
	if greys {
		parts = 1
	}
	key := image.NewNRGBA(image.Rectangle{Max: narrow})
	for y := range narrow.Y {
		for x := range narrow.X {
			var sum [3]float64
			var alpha float64
			for n := range parts * parts {
				part := func(n int) float64 { return (float64(n) + .5) / float64(parts) }
				c, a := at(float64(x-border)+part(n%parts), float64(y-border)+part(n/parts))
				for i := range sum {
					sum[i] += c[i] * a
				}
				alpha += a
			}
			if alpha == 0 {
				continue
			}
			level := func(v float64) uint8 {
				if greys {
					return uint8(math.Round(v/17) * 17)
				}
				return uint8(math.Round(v))
			}
			key.SetNRGBA(x, y, color.NRGBA{
				level(sum[0] / alpha), level(sum[1] / alpha), level(sum[2] / alpha),
				uint8(math.Round(alpha / float64(parts*parts) * 255)),
			})
		}
	}
	img := image.NewNRGBA(image.Rectangle{Max: size})
	for x := range size.X {
		from := x
		if x > keySize/2 {
			from = max(keySize/2, x-size.X+keySize)
		}
		draw.Draw(img, image.Rect(x, 0, x+1, size.Y), key, image.Pt(from, 0), draw.Src)
	}
	return img
}

// box draws the lines around a group of keys.
func (s *style) box(size image.Point) image.Image {
	img := image.NewNRGBA(image.Rectangle{Max: size})
	for y := range size.Y {
		for x := range size.X {
			d := distance(float64(x)+.5, float64(y)+.5, float64(size.X), float64(size.Y), 6, 6)
			c := s.behind
			if d <= 0 && d > -5 {
				c = s.line(int(-d))
			}
			img.Set(x, y, c)
		}
	}
	return img
}

// bar draws a divider, or the rows of a title from its top to its bottom.
func bar(size image.Point, across func(x, y int) color.Color) image.Image {
	img := image.NewNRGBA(image.Rectangle{Max: size})
	for y := range size.Y {
		for x := range size.X {
			img.Set(x, y, across(x, y))
		}
	}
	return img
}

func encode(img image.Image) []byte {
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		panic(err) // A buffer takes every write, and the sizes are ours.
	}
	return out.Bytes()
}

// The sizes of the keys of Dale Crawford.
var (
	small   = image.Pt(38, 38)
	middle  = image.Pt(53, 38)
	tall    = image.Pt(38, 53)
	wide    = image.Pt(70, 38)
	wider   = image.Pt(89, 38)
	plain   = []image.Point{small, middle, wide, wider, image.Pt(105, 38), image.Pt(147, 38), image.Pt(187, 38), tall}
	symbols = 14 // In points, as on the keys of Dale Crawford.
	words   = 10
)

// The symbols of the Philips screen font. Each one has a letter of its own.
const (
	power, source, mute               = "\u00a5", "\u00cd", "\u00f0"
	up, down, left, right             = "\u00ac", "\u00a7", "\u0095", "\u0097"
	enter, info, help, guide          = "\u00c9", "\u00e0", "\u00ca", "\u00cc"
	text, previousChannel             = "\u009e", "\u0096"
	play, pause, stop, record         = "\u0087", "\u0085", "\u0086", "\u00a9"
	rewind, forward, back, next, take = "\u00a0", "\u00b3", "\u00aa", "\u00ba", "\u00ab"
)

// A cap is a key with a label.
type cap struct {
	name, label string
	size        image.Point
	tone        tone
	points      int
}

var caps = []struct {
	category string
	caps     []cap
}{
	{"Power and source", []cap{
		{"Power", power, middle, red, symbols},
		{"Small power", power, small, red, symbols},
		{"Source", source, middle, light, symbols},
		{"On", "On", middle, light, symbols},
		{"Off", "Off", middle, light, symbols},
		{"All on", "All on", wide, light, words},
		{"All off", "All off", wide, red, words},
	}},
	{"Volume and channel", []cap{
		{"Volume up", "+", tall, light, symbols},
		{"Volume down", "-", tall, light, symbols},
		{"Mute", mute, middle, light, symbols},
		{"Small mute", mute, small, light, symbols},
		{"Channel up", up, tall, light, symbols},
		{"Channel down", down, tall, light, symbols},
		{"Previous channel", previousChannel, middle, light, symbols},
	}},
	{"Navigation", []cap{
		{"Up", up, tall, light, symbols},
		{"Down", down, tall, light, symbols},
		{"Left", left, middle, light, symbols},
		{"Right", right, middle, light, symbols},
		{"OK", "OK", small, dark, words},
		{"Wide up", up, middle, light, symbols},
		{"Wide down", down, middle, light, symbols},
		{"Wide OK", "OK", middle, dark, symbols},
		{"Enter", enter, middle, light, symbols},
		{"Guide", guide, middle, light, symbols},
		{"Information", info, middle, light, symbols},
		{"Help", help, middle, light, symbols},
		{"Home", "Home", wide, light, words},
		{"Menu", "Menu", wide, light, words},
		{"Back", "Back", wide, light, words},
		{"Exit", "Exit", wide, light, words},
		{"Page up", "Page +", wide, light, words},
		{"Page down", "Page -", wide, light, words},
	}},
	{"Numbers", numbers("", small)},
	{"Wide numbers", numbers("Wide ", middle)},
	{"Playback", []cap{
		{"Previous", back, small, light, symbols},
		{"Rewind", rewind, small, light, symbols},
		{"Play", play, small, green, symbols},
		{"Fast forward", forward, small, light, symbols},
		{"Next", next, small, light, symbols},
		{"Pause", pause, small, light, symbols},
		{"Stop", stop, small, light, symbols},
		{"Record", record, small, red, symbols},
		{"Eject", take, small, light, symbols},
		{"Wide play", play, wide, green, symbols},
	}},
	{"Text", []cap{
		{"Text", text, middle, light, symbols},
		{"Red", "Red", middle, red, 8},
		{"Green", "Green", middle, green, 8},
		{"Yellow", "Yellow", middle, yellow, 8},
		{"Blue", "Blue", middle, blue, 8},
		{"Hold", "Hold", middle, light, words},
		{"Subtitle", "Subtitle", wide, light, words},
	}},
	{"Picture", []cap{
		{"Aspect", "Aspect", wide, light, words},
		{"Zoom", "Zoom", wide, light, words},
		{"4:3", "4:3", middle, light, words},
		{"16:9", "16:9", middle, light, words},
		{"Picture", "Picture", wide, light, words},
		{"Brighter", "Bright +", wide, light, words},
		{"Darker", "Bright -", wide, light, words},
	}},
	{"Lighting", []cap{
		{"Lights on", "Lights on", wider, light, words},
		{"Lights off", "Lights off", wider, light, words},
		{"Brighter lights", "Lights +", wider, light, words},
		{"Dimmer lights", "Lights -", wider, light, words},
		{"Scene 1", "Scene 1", wide, light, words},
		{"Scene 2", "Scene 2", wide, light, words},
		{"Scene 3", "Scene 3", wide, light, words},
	}},
	{"Devices", devices("TV", "Amplifier", "Blu-ray", "DVD", "Satellite", "Cable", "Recorder", "Music", "Radio", "Games")},
	{"Light keys", blank(light)},
	{"Dark keys", blank(dark)},
}

func numbers(prefix string, size image.Point) []cap {
	all := make([]cap, 0, 12)
	for _, n := range []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "0"} {
		all = append(all, cap{prefix + n, n, size, light, symbols})
	}
	return append(all, cap{prefix + "+10", "+10", size, light, words}, cap{prefix + "two digits", "-/--", size, light, words})
}

func devices(names ...string) []cap {
	all := make([]cap, len(names))
	for n, name := range names {
		all[n] = cap{name, name, wider, light, words}
	}
	return all
}

func blank(t tone) []cap {
	all := make([]cap, len(plain))
	for n, size := range plain {
		label := "Button"
		if size.X < wide.X {
			label = "Key"
		}
		all[n] = cap{fmt.Sprintf("Key %d × %d", size.X, size.Y), label, size, t, words}
	}
	return all
}

func (s *style) items() []Item {
	type look struct {
		size    image.Point
		tone    tone
		pressed bool
	}
	images := map[look][]byte{}
	draws := func(l look) []byte {
		if images[l] == nil {
			images[l] = encode(s.key(l.size, l.tone, l.pressed))
		}
		return images[l]
	}
	white, black := grey(255), grey(0)
	var all []Item
	for _, group := range caps {
		for _, c := range group.caps {
			if s.screen != Colour && group.category == "Text" {
				c.tone = light // A red key in grey is only a dark one.
			}
			all = append(all, Item{
				Screen: s.screen, Category: group.category, Name: c.name, Button: true, Label: c.label, Points: c.points,
				Looks:   [2]Look{{Ink: s.ink[c.tone], Background: white}, {Ink: s.inkDown[c.tone], Background: white}},
				Normal:  draws(look{c.size, c.tone, false}),
				Pressed: draws(look{c.size, c.tone, true}),
			})
		}
	}
	frame := func(name, label string, points int, ink rgb, img image.Image) {
		l := Look{Ink: ink, Background: white}
		all = append(all, Item{
			Screen: s.screen, Category: "Frames", Name: name, Label: label, Points: points, Looks: [2]Look{l, l}, Normal: encode(img),
		})
	}
	for _, size := range []image.Point{{126, 88}, {171, 88}, {190, 168}, {238, 88}} {
		frame(fmt.Sprintf("Group box %d × %d", size.X, size.Y), "", 0, black, s.box(size))
	}
	frame("Divider", "", 0, black, bar(image.Pt(228, 5), func(_, y int) color.Color { return s.line(y) }))
	frame("Upright divider", "", 0, black, bar(image.Pt(5, 158), func(x, _ int) color.Color { return s.line(x) }))
	frame("Title bar", "Title", symbols, white, bar(image.Pt(240, 26), func(_, y int) color.Color {
		if y > 23 {
			return s.title[1]
		}
		return s.title[0]
	}))
	for _, name := range []string{"VOL", "CH"} {
		frame("Caption "+name, name, words, s.ink[light], bar(image.Pt(38, 16), func(int, int) color.Color { return s.behind }))
	}
	if s.page != nil {
		frame("Background", "", 0, black, bar(image.Pt(240, 320), func(int, int) color.Color { return s.page }))
	}
	return all
}
