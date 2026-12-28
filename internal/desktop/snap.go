package desktop

import "image"

// guide is a line across the screen of the remote, where an edge or the centre
// of a control meets that of another one.
type guide struct {
	at      int // In half pixels, because a centre can be between two pixels.
	upright bool
	far     bool // It is a right or a bottom edge, so it is on the pixel before it.
}

// edges returns the near edge, the centre and the far edge of a rectangle on
// each axis, in half pixels.
func edges(r image.Rectangle) [2][3]int {
	return [2][3]int{
		{2 * r.Min.X, r.Min.X + r.Max.X, 2 * r.Max.X},
		{2 * r.Min.Y, r.Min.Y + r.Max.Y, 2 * r.Max.Y},
	}
}

// moves reports whether a handle moves a line of its rectangle. A handle is -1
// at the near edge of an axis, 0 in the middle and 1 at the far edge. The zero
// handle moves the whole rectangle.
func moves(handle image.Point, axis, line int) bool {
	if handle == (image.Point{}) {
		return true
	}
	side := handle.X
	if axis == 1 {
		side = handle.Y
	}
	return side != 0 && line == side+1
}

// snap returns how much further a rectangle goes, so that a line that the handle
// moves meets a line of another rectangle, or else the grid. reach is the
// longest way to another line in half pixels, or -1 for no guides. A step of 0
// means no grid.
func snap(r image.Rectangle, handle image.Point, others []image.Rectangle, step, reach int) image.Point {
	var by [2]int
	for axis, own := range edges(r) {
		best, first, moved := reach+1, 0, false
		for i, line := range own {
			if !moves(handle, axis, i) {
				continue
			}
			if !moved {
				first, moved = line, true
			}
			for _, other := range others {
				for _, to := range edges(other)[axis] {
					// Half a pixel is not a place for a control.
					if way := to - line; way%2 == 0 && max(way, -way) < max(best, -best) {
						best = way
					}
				}
			}
		}
		switch {
		case max(best, -best) <= reach:
			by[axis] = best / 2
		case step > 0 && moved:
			from := ((first/2+step/2)%step + step) % step
			by[axis] = step/2 - from
		}
	}
	return image.Pt(by[0], by[1])
}

// guides returns the lines that the handle moves and that meet another
// rectangle now.
func guides(r image.Rectangle, handle image.Point, others []image.Rectangle) []guide {
	var met []guide
	for axis, own := range edges(r) {
		for i, line := range own {
			if !moves(handle, axis, i) {
				continue
			}
			for _, other := range others {
				if to := edges(other)[axis]; line == to[0] || line == to[1] || line == to[2] {
					met = append(met, guide{at: line, upright: axis == 0, far: i == 2})
					break
				}
			}
		}
	}
	return met
}

// resized returns a rectangle after its handle moves. Each side stays between 1
// and most.
func resized(r image.Rectangle, handle, by image.Point, most int) image.Rectangle {
	side := func(handle, by int, from, to *int) {
		switch handle {
		case -1:
			*from = max(*to-most, min(*from+by, *to-1))
		case 1:
			*to = max(*from+1, min(*to+by, *from+most))
		}
	}
	side(handle.X, by.X, &r.Min.X, &r.Max.X)
	side(handle.Y, by.Y, &r.Min.Y, &r.Max.Y)
	return r
}
