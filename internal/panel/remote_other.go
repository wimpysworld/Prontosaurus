package panel

import (
	"image"
	"math"
)

// The remotes that are not a Pronto or a Pronto NG. A part without the number of a
// key in a file is in Trim. README.md gives the evidence for each key.
var (
	// NEORemote is the TSU500 and RU930.
	NEORemote = neoRemote()
	// RC3200Remote is the Marantz RC3200.
	RC3200Remote = rc3200Remote()
	// TSU501Remote is the TSU501.
	TSU501Remote = tsu501Remote()
	// TSU9200Remote has no keys, because no source gives the number of a key.
	TSU9200Remote = tsu9200Remote()

	ipronto = iprontoRemote()
)

// IProntoRemote returns the TSi6400 around a page. The page size depends on the
// file, and the page is at the right of the screen, beside the bar of the tools.
func IProntoRemote(page image.Point) *Outline {
	o := *ipronto
	o.View = view(page.X, page.Y)
	o.Screen = image.Pt(311+634-page.X, 124+(480-page.Y)/2)
	return &o
}

// disc returns a circle.
func disc(x, y, r float64) Shape { return rounded(x-r, y-r, 2*r, 2*r, r) }

// turn returns the shape after a turn around a point, in degrees clockwise.
func (s Shape) turn(x, y, degrees float64) Shape {
	sin, cos := math.Sincos(degrees * math.Pi / 180)
	t := make(Shape, len(s))
	for i, p := range s {
		t[i] = Point{x + (p.X-x)*cos - (p.Y-y)*sin, y + (p.X-x)*sin + (p.Y-y)*cos}
	}
	return t
}

// sector returns a part of a ring. The angles are in degrees, clockwise from the
// top.
func sector(x, y, inner, outer, from, to float64) Shape {
	const steps = 12
	s := make(Shape, 0, 2*steps+2)
	for i := 0; i <= 2*steps+1; i++ {
		r, n := outer, i
		if i > steps {
			r, n = inner, 2*steps+1-i
		}
		sin, cos := math.Sincos((from + (to-from)*float64(n)/steps) * math.Pi / 180)
		s = append(s, Point{x + r*sin, y - r*cos})
	}
	return s
}

// cut returns the part of a convex shape at the right of the line from a to b, as
// the screen shows it.
func cut(s Shape, a, b Point) Shape {
	side := func(p Point) float64 { return (b.X-a.X)*(p.Y-a.Y) - (b.Y-a.Y)*(p.X-a.X) }
	var part Shape
	last := s[len(s)-1]
	for _, p := range s {
		if from, to := side(last), side(p); (from >= 0) != (to >= 0) {
			t := from / (from - to)
			part = append(part, Point{last.X + (p.X-last.X)*t, last.Y + (p.Y-last.Y)*t})
		}
		if side(p) >= 0 {
			part = append(part, p)
		}
		last = p
	}
	return part
}

// columns divides a convex shape at vertical lines, with a gap at each line.
func columns(s Shape, gap float64, lines ...float64) []Shape {
	parts := make([]Shape, 0, len(lines)+1)
	for _, x := range lines {
		parts = append(parts, cut(s, Point{x - gap/2, 0}, Point{x - gap/2, 1}))
		s = cut(s, Point{x + gap/2, 0}, Point{x + gap/2, -1})
	}
	return append(parts, s)
}

// pad returns a cursor: four parts of a ring around OK. The cursor is one pad, and
// the drawing divides it, because each direction has its own actions.
func pad(x, y, ok, inner, outer float64) []KeyPlace {
	keys := []KeyPlace{{16, disc(x, y, ok), "dotc"}}
	for i, k := range []KeyPlace{{ID: 12, Sign: "tup"}, {ID: 15, Sign: "tright"}, {ID: 13, Sign: "tdown"}, {ID: 14, Sign: "tleft"}} {
		k.Shape = sector(x, y, inner, outer, float64(90*i)-43.5, float64(90*i)+43.5)
		keys = append(keys, k)
	}
	return keys
}

// neoTop returns the parts that the TSU500, the RU930 and the RC3200 share: the
// infrared window, the window of the screen, and the backlight key and the two
// page keys on the left side.
func neoTop() []Shape {
	return []Shape{
		rounded(17.5, 1, 139, 14, 3),
		rounded(34.5, 44.5, 105, 167, 4),
		rounded(0.75, 89, 4.5, 20, 2),
		rounded(0.75, 122, 4.5, 31, 2),
		rounded(0.75, 154, 4.5, 31, 2),
	}
}

// neoRemote has the shapes of a photo of the TSU500. The screen shows a bar above
// the page and the labels of the two middle keys below it.
func neoRemote() *Outline {
	const axis = 87
	row := columns(both(axis, "M 87 230 L 135.5 230 C 138 230 139.5 231.5 139.5 233.5 C 139.5 235.5 138 237.2 134.5 238.3 C 120 242 103 243 87 243"), 1.2, 61, 87, 113)
	volume := rounded(35.75, 257.55, 13, 52.9, 6.5)
	up := cut(volume, Point{0, 283.4}, Point{-1, 283.4}).turn(42.25, 284, -10.35)
	down := cut(volume, Point{0, 284.6}, Point{1, 284.6}).turn(42.25, 284, -10.35)
	return &Outline{
		Size: image.Pt(174, 417), View: image.Pt(140, 260), Screen: image.Pt(37, 69),
		Body: both(axis, `M 87 0 L 164 0 C 170 0 174 4 174 10 L 174 150 C 174 167 173.3 184 172.5 200
			C 171.6 218 170.1 237 168.5 255 C 167.2 270 165.2 285 163.5 300 C 161.6 317 160 333 157.5 350
			C 155 367 152.5 383 147.5 400 C 145.5 407 141 414.5 132 416 C 117 416.8 102 417 87 417`),
		Trim: append(neoTop(), row[0], row[3]), // Mode and Device.
		Keys: append(pad(axis, 283, 13, 14.5, 30),
			KeyPlace{5, row[1], "bar"},
			KeyPlace{6, row[2], "bar"},
			KeyPlace{8, up, "plus"},
			KeyPlace{9, down, "minus"},
			KeyPlace{10, up.mirror(axis), "pgup"},
			KeyPlace{11, down.mirror(axis), "pgdn"},
			KeyPlace{17, disc(66.75, 324, 7.5), "mute"},
			KeyPlace{18, disc(107.25, 324, 7.5), "star"}, // The f key.
		),
	}
}

// rc3200Remote has the lower half of the front picture in the manual of the
// RC3200. That manual has no front picture of the upper half, so it is that of
// the TSU500.
func rc3200Remote() *Outline {
	const axis, left, right = 87, 40.2, 133.8
	row := columns(rounded(33, 228.5, 108, 9, 2), 2, 59, 87, 115)
	return &Outline{
		Size: image.Pt(174, 417), View: image.Pt(140, 260), Screen: image.Pt(37, 69),
		Body: both(axis, "M 87 0 L 164 0 C 170 0 174 4 174 10 L 174 330 C 174 378 135 417 87 417"),
		Trim: append(neoTop(), row[0], row[3], disc(axis, 281, 34)), // Mode, Home and the ring of the cursor.
		Keys: append(pad(axis, 281, 13.8, 15.3, 30),
			KeyPlace{5, row[1], "bar"}, // Back.
			KeyPlace{6, row[2], "bar"}, // Forward.
			KeyPlace{8, disc(left, 269, 7.5), "plus"},
			KeyPlace{9, disc(left, 293, 7.5), "minus"},
			KeyPlace{17, disc(left, 318, 7.5), "mute"},
			KeyPlace{10, disc(right, 269, 7.5), "pgup"},
			KeyPlace{11, disc(right, 293, 7.5), "pgdn"},
			KeyPlace{20, disc(right, 318, 7.5), "info"},   // Status.
			KeyPlace{18, disc(68.6, 325.6, 7.5), "x"},     // Exit.
			KeyPlace{19, disc(105.4, 325.6, 7.5), "more"}, // Menu.
		),
	}
}

// tsu501Remote has the shapes of the drawing in the manual of the Boston
// Acoustics A7RC, which is the TSU501.
func tsu501Remote() *Outline {
	const axis = 85
	soft := func(x, y, size float64) Shape { return rounded(x-size/2, y-size/2, size, size, size/3) }
	return &Outline{
		Size: image.Pt(170, 431), View: image.Pt(140, 260), Screen: image.Pt(35, 95),
		Body: both(axis, `M 85 0 L 164 0 C 167.5 0 170 2.5 170 6 L 170 281 C 170 313 165.9 346 159.5 378
			C 157 391 151.5 412 148.5 424 C 147.5 428 144 431 139 431 L 85 431`),
		Trim: []Shape{
			rounded(30.5, 72, 109, 163, 3), // The window of the screen.
			// The backlight key and the two page keys on the left side.
			rounded(0.75, 114, 4.5, 20, 2),
			rounded(0.75, 147, 4.5, 30.5, 2),
			rounded(0.75, 178.5, 4.5, 30.5, 2),
			soft(37.4, 264.2, 24),  // Mode.
			soft(132.6, 264.2, 24), // Device.
		},
		Keys: append(pad(axis, 310.5, 15, 16.5, 31.5),
			KeyPlace{5, soft(68.8, 264.2, 24), "bar"},  // OSD.
			KeyPlace{6, soft(101.2, 264.2, 24), "bar"}, // Close.
			KeyPlace{8, soft(34.1, 294, 26), "plus"},
			KeyPlace{9, soft(37.7, 325, 26), "minus"},
			KeyPlace{10, soft(135.9, 294, 26), "pgup"},
			KeyPlace{11, soft(132.3, 325, 26), "pgdn"},
			KeyPlace{17, soft(44, 357.8, 24), "mute"},
			KeyPlace{26, soft(37.8, 41.8, 24), "power"},
			KeyPlace{27, soft(132.2, 41.8, 24), "power"}, // TV power.
			KeyPlace{28, soft(126, 357.8, 24), "import"}, // TV source.
		),
	}
}

// tsu9200Remote has the shapes of the front picture in the guide of the TSU9200.
// Its glass is larger than the layout.
func tsu9200Remote() *Outline {
	const axis = 141.5
	oval := func(x, y, width, height float64) Shape {
		return rounded(x-width/2, y-height/2, width, height, height/2)
	}
	bar := func(y, height float64, lines ...float64) []Shape {
		return columns(rounded(30.5, y, 222, height, height/2), 2, lines...)
	}
	trim := []Shape{
		rounded(11.5, 14, 260, 1271, 22),  // The dark front.
		rounded(42.5, 185, 198, 241, 3),   // The glass.
		oval(55.1, 114.2, 50, 24),         // On.
		oval(227.9, 114.2, 50, 24),        // Off.
		oval(56.2, 565.3, 57, 22.6),       // Menu.
		oval(226.8, 565.3, 57, 22.6),      // Exit.
		disc(axis, 678.2, 97.5),           // The wheel around the cursor.
		disc(axis, 678.2, 28.6),           // OK.
		oval(56.2, 792.2, 57, 22.6),       // Guide.
		oval(226.8, 792.2, 57, 22.6),      // Info.
		oval(axis, 816.9, 44.8, 18.6),     // The check mark.
		rounded(31, 823, 49, 98.6, 24.5),  // Volume.
		rounded(203, 823, 49, 98.6, 24.5), // Channel.
		oval(axis, 866.2, 48.8, 24.6),     // Mute.
		oval(axis, 909.3, 48.8, 22.6),     // Back.
	}
	for _, x := range []float64{58.3, 114.6, 168.4, 224.7} { // The four colour keys.
		trim = append(trim, oval(x, 153.4, 45, 6))
	}
	for i := range 4 { // The cursor.
		trim = append(trim, sector(axis, 678.2, 31, 79, float64(90*i)-43.5, float64(90*i)+43.5))
	}
	trim = append(trim, bar(513, 17.5, 85.9, axis, 197.1)...) // Media, More, Fav and Home.
	for _, y := range []float64{956.5, 993.5} {               // The keys of a player.
		trim = append(trim, bar(y, 24.7, 85.9, axis, 197.1)...)
	}
	for _, y := range []float64{1051, 1092.1, 1132.1, 1172.2} { // The digits, Clear and Enter.
		trim = append(trim, bar(y, 28.8, 102.8, 180.2)...)
	}
	return &Outline{
		Size: image.Pt(283, 1342), View: image.Pt(216, 340), Screen: image.Pt(54, 195),
		Body: both(axis, `M 141.5 0 L 243 0 C 265 0 283 18 283 40 L 283 1306 C 283 1322 276 1331 262 1334
			C 225 1340 185 1342 141.5 1342`),
		Trim: trim,
	}
}

// iprontoRemote has the shapes of a photo of the TSi6400, without the place of a
// page. The glass is larger than the screen, and has the touch strip at its left.
func iprontoRemote() *Outline {
	const top, high = 719, 61.5 // The row of the keys.
	// wave returns a key whose right side narrows to the point where it meets the
	// next part.
	wave := func(x, width, tail float64) Shape {
		end := x + width
		s := Shape{{x, top + 6}}.curve(Point{x, top + 2.7}, Point{x + 2.7, top}, Point{x + 6, top})
		s = append(s, Point{end, top})
		s = s.curve(Point{end + 0.35*tail, top}, Point{end + 0.68*tail, top + high/4}, Point{end + tail, top + high/2})
		s = s.curve(Point{end + 0.68*tail, top + 3*high/4}, Point{end + 0.35*tail, top + high}, Point{end, top + high})
		s = append(s, Point{x + 6, top + high})
		return s.curve(Point{x + 2.7, top + high}, Point{x, top + high - 2.7}, Point{x, top + high - 6})
	}
	trim := []Shape{
		rounded(176, 36, 870, 804, 26), // The plate around the glass and the keys.
		rounded(251, 91, 720, 546, 6),  // The glass.
		path("M 133 26 C 146 26 154 37 154 52 C 154 100 150 150 144 190 C 131 150 112 100 112 52 C 112 37 120 26 133 26"), // The stylus.
		rounded(48, 225, 62, 114, 14), // The scroll wheel.
		rounded(59, 262, 40, 40, 5),
		wave(232, 96, 24).mirror(352), // The status display.
	}
	for i := range 8 { // The buttons of the touch strip.
		trim = append(trim, disc(282.5, 136.5+65.8*float64(i), 7.5))
	}
	for i := range 14 { // The two speakers.
		y := 556 + 21*float64(i)
		trim = append(trim, rounded(17, y-4, 125, 8, 4).turn(79.5, y, -9), rounded(1075, y-4, 93, 8, 4).turn(1121.5, y, 9))
	}
	quieter, lower := wave(501, 62, 49), wave(751, 62, 49)
	return &Outline{
		Size: image.Pt(1181, 876),
		Body: rounded(0, 0, 1181, 876, 28),
		Trim: trim,
		Keys: []KeyPlace{
			{12, wave(251, 62, 39), "mute"},
			{9, quieter, "minus"},
			{8, quieter.mirror(612), "plus"},
			{11, lower, "pgdn"},
			{10, lower.mirror(862), "pgup"},
		},
	}
}
