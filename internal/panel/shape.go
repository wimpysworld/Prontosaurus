package panel

import (
	"image"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Point is a place on the drawing of a remote, in native pixels.
type Point struct{ X, Y float64 }

// Shape is a closed line around a part of a remote. Its curves are short straight
// lines.
type Shape []Point

// Bounds returns the smallest rectangle around the shape.
func (s Shape) Bounds() image.Rectangle {
	low, high := s[0], s[0]
	for _, p := range s {
		low = Point{min(low.X, p.X), min(low.Y, p.Y)}
		high = Point{max(high.X, p.X), max(high.Y, p.Y)}
	}
	return image.Rect(int(math.Floor(low.X)), int(math.Floor(low.Y)), int(math.Ceil(high.X)), int(math.Ceil(high.Y)))
}

// Contains reports whether a point is inside the shape.
func (s Shape) Contains(p Point) bool {
	in := false
	last := s[len(s)-1]
	for _, q := range s {
		if (q.Y > p.Y) != (last.Y > p.Y) && p.X < q.X+(last.X-q.X)*(p.Y-q.Y)/(last.Y-q.Y) {
			in = !in
		}
		last = q
	}
	return in
}

// Mark returns the place of the dot of a key: at the top right, but inside the
// shape.
func (s Shape) Mark() Point {
	r := s.Bounds()
	at := Point{float64(r.Max.X) - 4.5, float64(r.Min.Y) + 4.5}
	middle := Point{float64(r.Min.X+r.Max.X) / 2, float64(r.Min.Y+r.Max.Y) / 2}
	const steps = 16
	step := Point{(middle.X - at.X) / steps, (middle.Y - at.Y) / steps}
	for i := range steps {
		if s.Contains(at) {
			if i > 0 { // Clear of the edge.
				at = Point{at.X + 2*step.X, at.Y + 2*step.Y}
			}
			break
		}
		at = Point{at.X + step.X, at.Y + step.Y}
	}
	return at
}

// path returns the shape of SVG path data with a space between all its parts. It
// knows the commands M, L and C.
func path(d string) Shape {
	var s Shape
	var command string
	var n []float64
	for _, word := range strings.Fields(d) {
		if v, err := strconv.ParseFloat(word, 64); err == nil {
			n = append(n, v)
		} else {
			command = word
		}
		switch {
		case command == "C" && len(n) == 6:
			s = s.curve(Point{n[0], n[1]}, Point{n[2], n[3]}, Point{n[4], n[5]})
			n = n[:0]
		case command != "C" && len(n) == 2:
			s = append(s, Point{n[0], n[1]})
			n = n[:0]
		}
	}
	return s
}

// curve adds a cubic Bézier curve.
func (s Shape) curve(a, b, end Point) Shape {
	const steps = 16
	from := s[len(s)-1]
	for i := 1; i <= steps; i++ {
		t := float64(i) / steps
		u := 1 - t
		at := func(p, a, b, q float64) float64 { return u*u*u*p + 3*u*u*t*a + 3*u*t*t*b + t*t*t*q }
		s = append(s, Point{at(from.X, a.X, b.X, end.X), at(from.Y, a.Y, b.Y, end.Y)})
	}
	return s
}

// mirror returns the shape on the other side of a vertical line.
func (s Shape) mirror(axis float64) Shape {
	m := make(Shape, len(s))
	for i, p := range s {
		m[len(s)-1-i] = Point{2*axis - p.X, p.Y}
	}
	return m
}

// both joins the half of a shape at the right of a vertical line to its mirror.
func both(axis float64, right string) Shape {
	s := path(right)
	return slices.Concat(s, s.mirror(axis))
}

// rounded returns a rectangle with round corners.
func rounded(x, y, width, height, r float64) Shape {
	k := r * 0.4477 // For a curve that is a quarter of a circle.
	s := Shape{{x + r, y}, {x + width - r, y}}
	s = s.curve(Point{x + width - k, y}, Point{x + width, y + k}, Point{x + width, y + r})
	s = append(s, Point{x + width, y + height - r})
	s = s.curve(Point{x + width, y + height - k}, Point{x + width - k, y + height}, Point{x + width - r, y + height})
	s = append(s, Point{x + r, y + height})
	s = s.curve(Point{x + k, y + height}, Point{x, y + height - k}, Point{x, y + height - r})
	s = append(s, Point{x, y + r})
	return s.curve(Point{x, y + k}, Point{x + k, y}, Point{x + r, y})
}
