package desktop

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/guigui-gui/guigui"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// The icons of the design, on its grid of 16 units. Each one adds its
// outline to line, and the marks that are filled to solid.
var icons = map[string]func(line, solid *vector.Path){
	"file": func(l, _ *vector.Path) { sketch(l, "M4 1.75h5l3 3v9.5H4zM9 1.75v3h3") },
	"new":  func(l, _ *vector.Path) { sketch(l, "M4 1.75h5l3 3v9.5H4zM9 1.75v3h3M8 7.5v4M6 9.5h4") },
	"open": func(l, _ *vector.Path) { sketch(l, "M1.75 4v9h12.5V6h-6L6.75 4z") },
	"save": func(l, _ *vector.Path) { sketch(l, "M2.5 2.5h8.5l2.5 2.5v8.5h-11zM5 2.5V6h5V2.5M5 13.5v-4h6v4") },
	"undo": func(l, _ *vector.Path) { sketch(l, "M6 3 3 6l3 3M3 6h6.5a3.5 3.5 0 0 1 0 7H7") },
	"redo": func(l, _ *vector.Path) { sketch(l, "M10 3l3 3-3 3M13 6H6.5a3.5 3.5 0 0 0 0 7H9") },
	"plus": func(l, _ *vector.Path) { sketch(l, "M8 3v10M3 8h10") },
	"x":    func(l, _ *vector.Path) { sketch(l, "M4 4l8 8M12 4l-8 8") },
	// Each dash of the tray is a line of its own, as in "frame".
	"drop": func(l, _ *vector.Path) {
		sketch(l, "M8 2v7M5 6.5 8 9.5l3-3M2.5 9.5v2M2.5 13.5h2M6.5 13.5h2M10.5 13.5h2M13.5 12.5v-2")
	},

	"minus": func(l, _ *vector.Path) { sketch(l, "M3 8h10") },
	"fit":   func(l, _ *vector.Path) { sketch(l, "M2.5 6V2.5H6M10 2.5h3.5V6M13.5 10v3.5H10M6 13.5H2.5V10") },
	"key":   func(l, _ *vector.Path) { roundRect(l, 2.5, 2.5, 11, 11, 2.5); circle(l, 8, 8, 2.25) },

	"grid": func(l, _ *vector.Path) { sketch(l, "M2 6h12M2 10h12M6 2v12M10 2v12") },
	"snap": func(l, _ *vector.Path) {
		sketch(l, "M4 2.5v6a4 4 0 0 0 8 0v-6H9.5v6a1.5 1.5 0 0 1-3 0v-6zM4 5h2.5M9.5 5H12")
	},
	// The design draws the outer rectangle with dashes.
	"borders": func(l, _ *vector.Path) {
		sketch(l, "M5.5 5.5h5v5h-5z")
		for _, at := range []float32{2.5, 5.25, 8, 10.75, 13.5} {
			for _, p := range [][2]float32{{at, 2.5}, {at, 13.5}, {2.5, at}, {13.5, at}} {
				l.MoveTo(p[0], p[1])
				l.LineTo(p[0]+0.01, p[1]) // The round caps make a dot.
			}
		}
	},
	"alignl": func(l, _ *vector.Path) {
		sketch(l, "M2.5 2v12")
		roundRect(l, 5, 4, 8, 3, 0.5)
		roundRect(l, 5, 9, 5, 3, 0.5)
	},
	"alignc": func(l, _ *vector.Path) {
		sketch(l, "M8 2v2M8 7v2M8 12v2")
		roundRect(l, 3, 4, 10, 3, 0.5)
		roundRect(l, 5, 9, 6, 3, 0.5)
	},
	"alignr": func(l, _ *vector.Path) {
		sketch(l, "M13.5 2v12")
		roundRect(l, 3, 4, 8, 3, 0.5)
		roundRect(l, 6, 9, 5, 3, 0.5)
	},
	"alignt": func(l, _ *vector.Path) {
		sketch(l, "M2 2.5h12")
		roundRect(l, 4, 5, 3, 8, 0.5)
		roundRect(l, 9, 5, 3, 5, 0.5)
	},
	"alignm": func(l, _ *vector.Path) {
		sketch(l, "M2 8h2M7 8h2M12 8h2")
		roundRect(l, 4, 3, 3, 10, 0.5)
		roundRect(l, 9, 5, 3, 6, 0.5)
	},
	"alignb": func(l, _ *vector.Path) {
		sketch(l, "M2 13.5h12")
		roundRect(l, 4, 3, 3, 8, 0.5)
		roundRect(l, 9, 6, 3, 5, 0.5)
	},
	"spaceh": func(l, _ *vector.Path) { sketch(l, "M2.5 2v12M13.5 2v12"); roundRect(l, 6, 4.5, 4, 7, 0.5) },
	"spacev": func(l, _ *vector.Path) { sketch(l, "M2 2.5h12M2 13.5h12"); roundRect(l, 4.5, 6, 7, 4, 0.5) },
	"front":  func(l, s *vector.Path) { sketch(l, "M6 6V2.5H2.5V10H6"); roundRect(s, 6, 6, 7.5, 7.5, 1) },
	"back":   func(l, s *vector.Path) { roundRect(s, 2.5, 2.5, 7.5, 7.5, 1); sketch(l, "M10 6h3.5v7.5H6V10") },

	// The signs of the hard keys. The design draws the bar with a wider line.
	"bar":     func(_, s *vector.Path) { roundRect(s, 2.75, 6.75, 10.5, 2.5, 1.25) },
	"mute":    func(l, _ *vector.Path) { sketch(l, "M2.5 6.25h2.25L8 3.5v9L4.75 9.75H2.5zM10.5 6l3.5 4M14 6l-3.5 4") },
	"pgup":    func(l, _ *vector.Path) { sketch(l, "M4 8l4-4 4 4M4 12.5l4-4 4 4") },
	"pgdn":    func(l, _ *vector.Path) { sketch(l, "M4 3.5l4 4 4-4M4 8l4 4 4-4") },
	"tup":     func(_, s *vector.Path) { sketch(s, "M8 4l5 7.5H3z") },
	"tdown":   func(_, s *vector.Path) { sketch(s, "M8 12 3 4.5h10z") },
	"tleft":   func(_, s *vector.Path) { sketch(s, "M4 8l7.5-5v10z") },
	"tright":  func(_, s *vector.Path) { sketch(s, "M12 8 4.5 13V3z") },
	"dotc":    func(_, s *vector.Path) { circle(s, 8, 8, 3) },
	"play":    func(_, s *vector.Path) { sketch(s, "M5 3l8.5 5L5 13z") },
	"restart": func(l, _ *vector.Path) { sketch(l, "M3 8a5 5 0 1 0 1.6-3.7M3 2.5v3h3") },
	"star": func(l, _ *vector.Path) {
		sketch(l, "M8 2l1.8 3.9 4.2.5-3.1 2.9.8 4.2L8 11.4l-3.7 2.1.8-4.2L2 6.4l4.2-.5z")
	},
	"power": func(l, _ *vector.Path) { sketch(l, "M8 2.5v5M4.9 4.6a5 5 0 1 0 6.2 0") },
	"menu":  func(l, _ *vector.Path) { sketch(l, "M3 4.5h10M3 8h10M3 11.5h10") },

	"chevr":  func(l, _ *vector.Path) { sketch(l, "M6 3.5 10.5 8 6 12.5") },
	"chevd":  func(l, _ *vector.Path) { sketch(l, "M3.5 6 8 10.5 12.5 6") },
	"check":  func(l, _ *vector.Path) { sketch(l, "M3 8.5 6.5 12 13 4.5") },
	"search": func(l, _ *vector.Path) { circle(l, 7, 7, 4.25); sketch(l, "M10.2 10.2 14 14") },
	"eyeoff": func(l, _ *vector.Path) {
		sketch(l, "M1.5 8S4 3.5 8 3.5 14.5 8 14.5 8 12 12.5 8 12.5 1.5 8 1.5 8zM3 13 13 3")
	},

	"home": func(l, _ *vector.Path) { sketch(l, "M2.5 7.5 8 2.5l5.5 5M4 6.5v7h8v-7M7 13.5V10h2v3.5") },
	"device": func(l, s *vector.Path) {
		roundRect(l, 4, 1.5, 8, 13, 2)
		sketch(l, "M6 4h4v3H6z")
		for _, y := range []float32{9.75, 12.25} {
			circle(s, 6.6, y, 0.75)
			circle(s, 9.4, y, 0.75)
		}
	},
	"macro": func(l, _ *vector.Path) { sketch(l, "M8 2l6 3-6 3-6-3zM2 8l6 3 6-3M2 11l6 3 6-3") },
	"timer": func(l, _ *vector.Path) { circle(l, 8, 9, 5); sketch(l, "M8 6v3l2 1.5M6 1.75h4") },
	"panel": func(l, _ *vector.Path) { roundRect(l, 2, 3, 12, 10, 1.5); sketch(l, "M2 6h12") },
	// The design draws a rectangle from 2.5, 3.5 that is 11 wide and 9 high,
	// with corners of radius 1 and dashes of 2 units. A stroke of Ebitengine
	// has no dashes, so each dash is a line of its own.
	"frame": func(l, _ *vector.Path) {
		sketch(l, "M3.5 3.5h2M7.5 3.5h2M11.5 3.5h1A1 1 0 0 1 13.34 3.96M13.5 5.93v2M13.5 9.93V11.5A1 1 0 0 1 13.41 11.92"+
			"M11.64 12.5h-2M7.64 12.5h-2M3.64 12.5H3.5A1 1 0 0 1 2.5 11.5V11.21M2.5 9.21v-2M2.5 5.21V4.5A1 1 0 0 1 3.22 3.54")
	},
	"lock": func(l, _ *vector.Path) {
		roundRect(l, 3.5, 7, 9, 6.5, 1.5)
		sketch(l, "M5.5 7V5a2.5 2.5 0 0 1 5 0v2")
	},
	"button": func(l, _ *vector.Path) { roundRect(l, 2, 4.5, 12, 7, 2.5); sketch(l, "M6 8h4") },

	"ticked":   func(l, _ *vector.Path) { roundRect(l, 2, 2, 12, 12, 2); sketch(l, "M4.75 8.25l2.25 2.25L11.25 5.75") },
	"unticked": func(l, _ *vector.Path) { roundRect(l, 2, 2, 12, 12, 2) },
	"ok":       func(l, _ *vector.Path) { circle(l, 8, 8, 6); sketch(l, "M5.25 8.25l2 2 3.5-4") },
	"warn":     func(l, s *vector.Path) { sketch(l, "M8 2 14.5 13.5h-13zM8 6.5v3.25"); circle(s, 8, 11.6, 0.8) },
	"error":    func(l, s *vector.Path) { circle(l, 8, 8, 6); sketch(l, "M8 4.75v4"); circle(s, 8, 11, 0.8) },

	// The rows and the tools of the inspector.
	"info": func(l, s *vector.Path) { circle(l, 8, 8, 6); sketch(l, "M8 7.25v4"); circle(s, 8, 5, 0.8) },
	"grip": func(_, s *vector.Path) {
		for _, y := range []float32{4, 8, 12} {
			circle(s, 6, y, 0.9)
			circle(s, 10, y, 0.9)
		}
	},
	"more": func(_, s *vector.Path) {
		for _, x := range []float32{3.5, 8, 12.5} {
			circle(s, x, 8, 1.1)
		}
	},
	"copy": func(l, _ *vector.Path) { sketch(l, "M5.5 5.5h8v8h-8zM10.5 5.5v-3h-8v8h3") },
	"trash": func(l, _ *vector.Path) {
		sketch(l, "M2.5 4.5h11M6 4.5v-2h4v2M4 4.5l.7 9.5h6.6l.7-9.5M6.75 7v4.5M9.25 7v4.5")
	},
	"up":     func(l, _ *vector.Path) { sketch(l, "M8 13V3M4 7l4-4 4 4") },
	"down":   func(l, _ *vector.Path) { sketch(l, "M8 3v10M4 9l4 4 4-4") },
	"signal": func(l, _ *vector.Path) { sketch(l, "M1.5 11h2V5H6v6h2V5h1.5v6H12V5h2.5") },
	"jump":   func(l, _ *vector.Path) { sketch(l, "M2.5 8h8.5M8 4.5 11.5 8 8 11.5M13.75 3v10") },
	"link": func(l, _ *vector.Path) {
		sketch(l, "M6.5 9.5l3-3M7 5l1.2-1.2a2.5 2.5 0 0 1 3.5 3.5L10.5 8.5M9 11l-1.2 1.2a2.5 2.5 0 0 1-3.5-3.5L5.5 7.5")
	},
	"wait": func(l, _ *vector.Path) {
		sketch(l, "M4 2h8M4 14h8")
		for _, x := range []float32{4.75, 11.25} {
			l.MoveTo(x, 2)
			l.CubicTo(x, 5, 8, 6, 8, 8)
			l.CubicTo(8, 10, x, 11, x, 14)
		}
	},
	"tree": func(l, _ *vector.Path) {
		roundRect(l, 1.75, 1.75, 5, 3.5, 0.75)
		sketch(l, "M4.25 5.25v6.5h4M4.25 8h4")
		roundRect(l, 8.25, 6.5, 6, 3, 0.75)
		roundRect(l, 8.25, 10.75, 6, 3, 0.75)
	},
	"gallery": func(l, _ *vector.Path) {
		for _, at := range [][2]float32{{2, 2}, {9, 2}, {2, 9}, {9, 9}} {
			roundRect(l, at[0], at[1], 5, 5, 1)
		}
	},
	"merge":  func(l, _ *vector.Path) { sketch(l, "M2.5 4.5h4L9 8h4.5M2.5 11.5h4L9 8M11 5.5 13.5 8 11 10.5") },
	"import": func(l, _ *vector.Path) { sketch(l, "M8 2v8M5 7l3 3 3-3M2.5 11v2.5h11V11") },
	"export": func(l, _ *vector.Path) { sketch(l, "M8 10V2M5 5l3-3 3 3M2.5 11v2.5h11V11") },
	"script": func(l, _ *vector.Path) {
		sketch(l, "M6 2.5A2 2 0 0 0 4 4.5V6.5A1.5 1.5 0 0 1 2.5 8A1.5 1.5 0 0 1 4 9.5V11.5A2 2 0 0 0 6 13.5"+
			"M10 2.5A2 2 0 0 1 12 4.5V6.5A1.5 1.5 0 0 0 13.5 8A1.5 1.5 0 0 0 12 9.5V11.5A2 2 0 0 1 10 13.5")
	},
	"book": func(l, _ *vector.Path) {
		sketch(l, "M2.5 3h4a1.5 1.5 0 0 1 1.5 1.5V13.5a1.5 1.5 0 0 0-1.5-1.5h-4zM13.5 3h-4A1.5 1.5 0 0 0 8 4.5V13.5a1.5 1.5 0 0 1 1.5-1.5h4z")
	},
	"beep": func(l, _ *vector.Path) {
		sketch(l, "M4 11V7.5a4 4 0 0 1 8 0V11l1.25 1.5H2.75zM6.75 14.25h2.5")
	},
}

// drawIcon draws an icon of the design in one colour. size is the side of
// its square in device pixels.
func drawIcon(_ *guigui.Context, dst *ebiten.Image, name string, at image.Point, size int, clr color.Color) {
	draw, ok := icons[name]
	if !ok {
		return
	}
	var line, solid vector.Path
	draw(&line, &solid)

	scale := float64(size) / 16
	var place vector.AddPathOptions
	place.GeoM.Scale(scale, scale)
	place.GeoM.Translate(float64(at.X), float64(at.Y))
	var op vector.DrawPathOptions
	op.AntiAlias = true
	op.ColorScale.ScaleWithColor(clr)

	var path vector.Path
	path.AddPath(&line, &place)
	vector.StrokePath(dst, &path, &vector.StrokeOptions{
		Width:    float32(1.5 * scale),
		LineCap:  vector.LineCapRound,
		LineJoin: vector.LineJoinRound,
	}, &op)
	path.Reset()
	path.AddPath(&solid, &place)
	vector.FillPath(dst, &path, nil, &op)
}

// sketch adds SVG path data to a path. It knows the commands that the icons
// use: M, L, H, V, S, A and Z, and their relative forms in small letters. An
// arc is a part of a circle.
func sketch(p *vector.Path, d string) {
	number := func() float64 {
		d = strings.TrimLeft(d, " ,")
		n, point := 0, false
		for ; n < len(d); n++ {
			c := d[n]
			if (c < '0' || c > '9') && (c != '-' || n > 0) && (c != '.' || point) {
				break
			}
			point = point || c == '.'
		}
		if n == 0 {
			d = "" // Not a number: stop.
		}
		v, _ := strconv.ParseFloat(d[:n], 64)
		d = d[n:]
		return v
	}
	to := func(x, y float64) (float32, float32) { return float32(x), float32(y) }

	var command byte
	var x, y float64   // The pen.
	var sx, sy float64 // The start of this part of the path.
	var cx, cy float64 // The last control point of a curve, or the pen.
	for {
		d = strings.TrimLeft(d, " ,")
		if d == "" {
			return
		}
		if d[0] >= 'A' {
			command, d = d[0], d[1:]
		}
		var ox, oy float64 // What a relative command counts from.
		if command >= 'a' {
			ox, oy = x, y
		}
		switch command | 0x20 {
		case 'm':
			x, y = ox+number(), oy+number()
			sx, sy = x, y
			p.MoveTo(to(x, y))
			command-- // More pairs are lines: L follows M.
		case 'l':
			x, y = ox+number(), oy+number()
			p.LineTo(to(x, y))
		case 'h':
			x = ox + number()
			p.LineTo(to(x, y))
		case 'v':
			y = oy + number()
			p.LineTo(to(x, y))
		case 's':
			// The first control point mirrors the last one.
			x1, y1 := to(2*x-cx, 2*y-cy)
			cx, cy = ox+number(), oy+number()
			x2, y2 := to(cx, cy)
			x, y = ox+number(), oy+number()
			x3, y3 := to(x, y)
			p.CubicTo(x1, y1, x2, y2, x3, y3)
			continue
		case 'a':
			r := number()
			number() // The second radius.
			number() // The rotation.
			large, sweep := number() != 0, number() != 0
			x0, y0 := x, y
			x, y = ox+number(), oy+number()
			// The centre is on the line that halves the chord.
			hx, hy := (x0-x)/2, (y0-y)/2
			half := math.Hypot(hx, hy)
			k := math.Sqrt(max(r*r-half*half, 0)) / half
			if large == sweep {
				k = -k
			}
			ax, ay := (x0+x)/2+k*hy, (y0+y)/2-k*hx
			dir := vector.CounterClockwise
			if sweep {
				dir = vector.Clockwise
			}
			p.Arc(float32(ax), float32(ay), float32(max(r, half)),
				float32(math.Atan2(y0-ay, x0-ax)), float32(math.Atan2(y-ay, x-ax)), dir)
		case 'z':
			x, y = sx, sy
			p.Close()
		default:
			return
		}
		cx, cy = x, y
	}
}

// roundRect adds a rectangle with round corners to a path.
func roundRect(p *vector.Path, x, y, w, h, r float32) {
	p.MoveTo(x+r, y)
	p.ArcTo(x+w, y, x+w, y+h, r)
	p.ArcTo(x+w, y+h, x, y+h, r)
	p.ArcTo(x, y+h, x, y, r)
	p.ArcTo(x, y, x+w, y, r)
	p.Close()
}

func circle(p *vector.Path, x, y, r float32) {
	p.MoveTo(x+r, y)
	p.Arc(x, y, r, 0, 2*math.Pi, vector.Clockwise)
	p.Close()
}
