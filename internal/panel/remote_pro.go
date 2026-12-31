package panel

import (
	"image"
	"math"
	"slices"
)

// professional holds the drawing of each Professional remote by the type in its
// file. README.md gives the photo, the published size and the source of each key.
var professional = map[string]*Outline{
	"9300": tsu9300(), "9400": tsu9400(), "9600": tsu9600(), "9800": tsu9800(),
	"TSW9500": tsw9500(), "9001": rc9001(),
}

// ProfessionalRemote returns the drawing of a Professional remote for the type in
// its file, such as "9600" or "TSW9500". It returns the box of PlainRemote for a
// type without a drawing, and for a page that is not the screen of the drawing.
func ProfessionalRemote(typ string, page image.Point) *Outline {
	box := PlainRemote(page)
	if o := professional[typ]; o != nil && o.View == box.View {
		return o
	}
	return box
}

// view returns what Zoom to Fit shows for a screen: as much as with the box, so
// that the layout keeps its size.
func view(width, height int) image.Point { return PlainRemote(image.Pt(width, height)).View }

// disc returns a round key.
func disc(x, y, r float64) Shape { return rounded(x-r, y-r, 2*r, 2*r, r) }

// cornered returns a rectangle with its own radius for each corner, from the top
// left clockwise. The two halves of a rocker have round corners at one end only.
func cornered(x, y, width, height, tl, tr, br, bl float64) Shape {
	const k = 0.4477 // As in rounded.
	s := Shape{{x + tl, y}, {x + width - tr, y}}
	s = s.curve(Point{x + width - tr*k, y}, Point{x + width, y + tr*k}, Point{x + width, y + tr})
	s = append(s, Point{x + width, y + height - br})
	s = s.curve(Point{x + width, y + height - br*k}, Point{x + width - br*k, y + height}, Point{x + width - br, y + height})
	s = append(s, Point{x + bl, y + height})
	s = s.curve(Point{x + bl*k, y + height}, Point{x, y + height - bl*k}, Point{x, y + height - bl})
	s = append(s, Point{x, y + tl})
	return s.curve(Point{x, y + tl*k}, Point{x + tl*k, y}, Point{x + tl, y})
}

// wedge returns a quarter of a ring, which is one direction of a cursor. It starts
// at an angle in degrees, clockwise from the right.
func wedge(x, y, inner, outer, from float64) Shape {
	const steps, gap = 12, 1.5 // The gap is in degrees, on each side.
	at := func(r float64, i int) Point {
		a := (from + gap + float64(i)*(90-2*gap)/steps) * math.Pi / 180
		return Point{x + r*math.Cos(a), y + r*math.Sin(a)}
	}
	var s Shape
	for i := 0; i <= steps; i++ {
		s = append(s, at(outer, i))
	}
	for i := steps; i >= 0; i-- {
		s = append(s, at(inner, i))
	}
	return s
}

// cursor returns the four directions and OK. The cursor is one pad, and the
// drawing divides it, because each direction has its own actions.
func cursor(x, y, ok, pad float64) []KeyPlace {
	return []KeyPlace{
		{12, wedge(x, y, ok+3, pad-3, 225), "tup"},
		{13, wedge(x, y, ok+3, pad-3, 45), "tdown"},
		{14, wedge(x, y, ok+3, pad-3, 135), "tleft"},
		{15, wedge(x, y, ok+3, pad-3, 315), "tright"},
		{16, disc(x, y, ok), "dotc"},
	}
}

// firm returns the five firm keys from the left. Their numbers are 4 to 7 and 30.
// The keys at the ends have round corners on the outside.
func firm(y, height, ends, between float64, left ...float64) []KeyPlace {
	keys := make([]KeyPlace, 5)
	for i, id := range []int{4, 5, 6, 7, 30} {
		l, r := between, between
		if i == 0 {
			l = ends
		}
		if i == 4 {
			r = ends
		}
		keys[i] = KeyPlace{id, cornered(left[i], y, left[i+1]-left[i]-1, height, l, r, r, l), "bar"}
	}
	return keys
}

// rocker returns the upper and the lower key of a bar with round ends.
func rocker(up, down int, x, y, width, height float64, signs [2]string) []KeyPlace {
	r, half := width/2, height/2-1
	return []KeyPlace{
		{up, cornered(x, y, width, half, r, r, 0, 0), signs[0]},
		{down, cornered(x, y+height-half, width, half, 0, 0, r, r), signs[1]},
	}
}

// The signs of the rockers.
var (
	pageSigns    = [2]string{"up", "down"}
	volumeSigns  = [2]string{"plus", "minus"}
	channelSigns = [2]string{"pgup", "pgdn"}
)

// tsu9300 is a wand. Its page keys and its backlight key are on the left side,
// so the drawing does not have them.
func tsu9300() *Outline {
	return &Outline{
		Size: image.Pt(338, 1209), View: view(240, 320), Screen: image.Pt(49, 116),
		Body: cornered(0, 0, 338, 1209, 14, 14, 100, 100),
		Trim: []Shape{
			cornered(12, 4, 314, 1195, 10, 10, 90, 90), // The black front.
			disc(170, 657, 95), disc(170, 657, 80),     // The rotary wheel.
		},
		Keys: slices.Concat(
			[]KeyPlace{{33, rounded(131, 8, 76, 31, 12), "power"}},
			firm(509, 23, 8, 8, 44, 95, 145, 195, 245, 295),
			[]KeyPlace{
				{25, rounded(45, 554, 46, 18, 9), "home"},
				{31, rounded(247, 554, 46, 18, 9), "menu"},
				{35, rounded(46, 740, 46, 18, 9), "undo"},  // Back.
				{32, rounded(247, 740, 46, 18, 9), "book"}, // Guide.
				{17, rounded(148, 807, 46, 18, 9), "mute"},
				{34, rounded(148, 882, 46, 18, 9), "info"},
			},
			cursor(170, 657, 31, 80),
			rocker(8, 9, 72, 784, 52, 141, volumeSigns),
			rocker(10, 11, 218, 784, 52, 141, channelSigns),
		),
	}
}

// tsu9400 is a wand that gets narrower below its keys. Its page keys and its
// backlight key are on the left side, so the drawing does not have them.
func tsu9400() *Outline {
	const axis = 176
	return &Outline{
		Size: image.Pt(352, 897), View: view(240, 320), Screen: image.Pt(56, 79),
		Body: both(axis, `M 176 0 L 340 0 C 348 0 352 4 352 12 L 352 300 C 351 470 340 640 319 740
			C 311 790 305 835 298 866 C 293 888 275 897 250 897 L 176 897`),
		Trim: []Shape{
			// The black front.
			both(axis, "M 176 6 L 322 6 C 327 6 330 9 330 14 L 327 449 C 325 560 316 680 300 765 C 296 781 290 789 276 789 L 176 789"),
			disc(176.5, 574, 78), disc(176.5, 574, 65), // The rotary wheel.
		},
		Keys: slices.Concat(
			firm(430, 17, 8, 1, 49.5, 100.5, 151.5, 202.5, 253.5, 304.5),
			[]KeyPlace{
				{33, disc(67.5, 488.5, 18.5), "power"},
				{25, disc(286.5, 488.5, 18.5), "home"},
			},
			rocker(8, 9, 49, 520, 35, 112, volumeSigns),
			rocker(10, 11, 269, 520, 35, 112, channelSigns),
			cursor(176.5, 574, 27, 65),
			[]KeyPlace{
				{17, disc(74.5, 659, 18.5), "mute"},
				{32, disc(279.5, 659, 18.5), "book"}, // Guide.
				{31, disc(176.5, 696, 19), "menu"},
				{34, disc(134.5, 738, 19), "info"},
				{35, disc(220, 738, 19), "undo"}, // Back.
			},
		),
	}
}

// tsu9600 has no Info key and no Back key. Its backlight key is on the top.
func tsu9600() *Outline {
	return &Outline{
		Size: image.Pt(1336, 851), View: view(640, 480), Screen: image.Pt(260, 137),
		Body: rounded(0, 0, 1336, 851, 18),
		Trim: []Shape{
			rounded(39, 86, 1258, 669, 21),                 // The black front.
			disc(1122, 569.5, 142), disc(1122, 569.5, 119), // The rotary wheel.
		},
		Keys: slices.Concat(
			[]KeyPlace{{33, disc(158.5, 150.5, 34), "power"}},
			rocker(2, 3, 122.5, 276.5, 67, 211.5, pageSigns),
			firm(675, 33, 7.5, 1, 250, 383, 516, 648.5, 781, 913.5),
			rocker(8, 9, 975, 125.5, 64.5, 202, volumeSigns),
			rocker(10, 11, 1203, 125.5, 64.5, 202, channelSigns),
			[]KeyPlace{
				{17, disc(1122, 158.5, 36.5), "mute"},
				{31, disc(1121, 294, 36.5), "menu"},
				{25, disc(1007.5, 388.5, 34), "home"},
				{32, disc(1236, 389.5, 34), "book"}, // Guide.
			},
			cursor(1122, 569.5, 43, 119),
		),
	}
}

// tsu9800 has the keys of the TSU9600, and Info and Back below the cursor.
func tsu9800() *Outline {
	return &Outline{
		Size: image.Pt(1102, 694), View: view(640, 480), Screen: image.Pt(174, 76),
		Body: rounded(0, 0, 1102, 694, 26),
		Trim: []Shape{
			rounded(17, 46, 1068, 600, 16),                 // The black front.
			disc(974.5, 383.5, 85), disc(974.5, 383.5, 70), // The rotary wheel.
		},
		Keys: slices.Concat(
			[]KeyPlace{{33, disc(78, 146, 20), "power"}},
			rocker(2, 3, 59.5, 224, 41.5, 116.5, pageSigns),
			[]KeyPlace{ // Each firm key is a bar of its own.
				{4, rounded(182, 607, 99, 19, 9.5), "bar"},
				{5, rounded(311.5, 607, 99, 19, 9.5), "bar"},
				{6, rounded(440, 607, 101, 19, 9.5), "bar"},
				{7, rounded(571.5, 607, 99, 19, 9.5), "bar"},
				{30, rounded(702, 607, 100.5, 19, 9.5), "bar"},
			},
			rocker(8, 9, 888.5, 120, 41.5, 123, volumeSigns),
			rocker(10, 11, 1024, 120, 41.5, 123, channelSigns),
			[]KeyPlace{
				{17, disc(976, 142, 22.5), "mute"},
				{31, disc(975, 220, 22.5), "menu"},
				{25, disc(908.5, 278.5, 22), "home"},
				{32, disc(1041.5, 278, 22), "book"}, // Guide.
			},
			cursor(974.5, 383.5, 30, 70),
			[]KeyPlace{
				{34, disc(906.5, 487.5, 22), "info"},
				{35, disc(1038.5, 487.5, 22), "undo"}, // Back.
			},
		),
	}
}

// tsw9500 is a wall panel. It has the five firm keys only.
func tsw9500() *Outline {
	return &Outline{
		Size: image.Pt(585, 495), View: view(320, 240), Screen: image.Pt(133, 103),
		Body: rounded(0, 0, 585, 495, 7),
		Trim: []Shape{rounded(110, 84.5, 367, 324, 5)}, // The hollow around the screen.
		Keys: firm(373, 17.5, 2, 2, 130, 194.5, 259.5, 324, 388, 452.5),
	}
}

// rc9001 has the key places of the TSU9600 with round keys, in a wider body.
func rc9001() *Outline {
	return &Outline{
		Size: image.Pt(1416, 851), View: view(640, 480), Screen: image.Pt(270, 130),
		Body: rounded(0, 0, 1416, 851, 22),
		Trim: []Shape{
			rounded(6, 11, 1404, 819, 16), rounded(112, 11, 1192, 819, 2), // The black sides, and the front between them.
			disc(1131.5, 562, 143), disc(1131.5, 562, 121.5), // The rotary wheel.
		},
		Keys: slices.Concat(
			[]KeyPlace{
				{33, disc(169.5, 155, 30), "power"},
				{2, disc(168, 319, 38.5), "up"}, // Page up.
				{3, disc(168, 452, 38.5), "down"},
			},
			firm(668.5, 34.5, 8, 1, 262, 394, 526, 657.5, 789.5, 921.5),
			[]KeyPlace{
				{8, disc(1017, 153, 39), "plus"},
				{9, disc(1017, 286.5, 39), "minus"},
				{17, disc(1130.5, 154.5, 33.5), "mute"},
				{31, disc(1130.5, 288, 33.5), "menu"},
				{10, disc(1244.5, 153, 39), "pgup"},
				{11, disc(1244.5, 286.5, 39), "pgdn"},
				{25, disc(1018, 384.5, 33.5), "home"},
				{32, disc(1245, 384.5, 33.5), "book"}, // Guide.
			},
			cursor(1131.5, 562, 48, 121.5),
		),
	}
}
