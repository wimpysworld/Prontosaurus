package panel

import (
	"image"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// Outline is our own drawing of a remote around its screen, in native pixels.
// README.md gives the source of each one.
type Outline struct {
	Size   image.Point
	View   image.Point // What Zoom to Fit shows around the layout.
	Screen image.Point // The corner of the layout.
	Body   Shape
	Trim   []Shape    // The dark parts of the body, from the back to the front.
	Keys   []KeyPlace // Only the keys whose place a source gives.
}

// KeyPlace is a hard key on the drawing.
type KeyPlace struct {
	ID    int // The number that an action uses.
	Shape Shape
	Sign  string // The name of its icon.
}

// The remotes.
var (
	// GreyRemote is the TS1000, TSU2000, RU890 and RU940.
	GreyRemote = greyRemote()
	// ColorRemote is the TSU6000 and RU970.
	ColorRemote = colorRemote()
	// NGRemote is the TSU3000, TSU3500, TSU7000, RU950, RU960 and RU980.
	NGRemote = ngRemote()
	// NGColorRemote is the TSU7500 and RU990.
	NGColorRemote = ngColorRemote()
	// NEORemote has no keys, because no source gives their places.
	NEORemote = plain(image.Pt(140, 260), image.Pt(20, 26))
	// TSU9200Remote has no keys, for the same reason.
	TSU9200Remote = plain(image.Pt(216, 340), image.Pt(20, 26))
)

// PlainRemote returns the body of an iPronto or a Professional remote around a
// page. It has no keys, because no source gives their places. The page size
// depends on the file.
func PlainRemote(page image.Point) *Outline {
	const edge = 24
	return plain(page.Add(image.Pt(2*edge, 2*edge)), image.Pt(edge, edge))
}

// plain returns a box. The sizes and the distances are our own.
func plain(size, screen image.Point, keys ...KeyPlace) *Outline {
	body := rounded(0, 0, float64(size.X), float64(size.Y), 24)
	return &Outline{Size: size, View: size, Screen: screen, Body: body, Keys: keys}
}

// key returns a key of a box.
func key(id int, x, y, width, height float64, sign string) KeyPlace {
	return KeyPlace{id, rounded(x, y, width, height, 5), sign}
}

// round returns a key of the grey Classic remotes.
func round(x, y float64) Shape {
	const r = 15.5
	return rounded(x-r, y-r, 2*r, 2*r, r)
}

// greyRemote has the shapes of a photo of the TSU2000. The layout does not fill
// the screen. The remote draws its own parts above and below it.
func greyRemote() *Outline {
	const axis, front = 190, 189 // The middle of the body, and of the parts on it.
	right := path("M 190.5 441 C 190.5 437 193 434 197 434 L 250 434 C 255 434 257 436 256.5 440 C 250 468 223 487 190.5 489")
	return &Outline{
		Size: image.Pt(380, 570), View: image.Pt(318, 300), Screen: image.Pt(66, 164),
		Body: both(axis, `M 190 10 L 286 10 C 308 9 324 0 342 0 C 360 0 373 6 376 22 C 379 44 380 66 380 90
			C 380 150 377 210 372 269 C 366 336 360 403 351 469 C 348 489 346 509 343 529 C 338 556 322 566 290 568
			C 257 570 223 570 190 570`),
		Trim: []Shape{
			// The infrared window and the screen.
			both(front, "M 189 1 C 220 1 250 2 278 4 C 283 4 286 5 286 9 C 262 32 228 47 189 47"),
			rounded(62, 85, 248, 328, 3),
		},
		Keys: []KeyPlace{
			{ccf.KeyLeft, right.mirror(front), "bar"},
			{ccf.KeyRight, right, "bar"},
			{ccf.KeyMute, round(343.5, 90), "mute"},
			{ccf.KeyChannelUp, round(344, 143), "pgup"},
			{ccf.KeyChannelDown, round(344, 180), "pgdn"},
			{ccf.KeyVolumeUp, round(342.5, 233), "plus"},
			{ccf.KeyVolumeDown, round(340, 270), "minus"},
		},
	}
}

// colorRemote is a box. The manual of the TSU6000 gives the side, the row and the
// order of its keys, but no words for the column, so that order is an inference.
func colorRemote() *Outline {
	return plain(image.Pt(318, 300), image.Pt(26, 28),
		key(ccf.KeyFarLeft, 29, 264, 54, 18, "bar"),
		key(ccf.KeyLeft, 89, 264, 54, 18, "bar"),
		key(ccf.KeyRight, 149, 264, 54, 18, "bar"),
		key(ccf.KeyFarRight, 209, 264, 54, 18, "bar"),
		key(ccf.KeyMute, 275, 30, 34, 27, "mute"),
		key(ccf.KeyChannelUp, 275, 72, 34, 27, "pgup"),
		key(ccf.KeyChannelDown, 275, 101, 34, 27, "pgdn"),
		key(ccf.KeyVolumeUp, 275, 143, 34, 27, "plus"),
		key(ccf.KeyVolumeDown, 275, 172, 34, 27, "minus"),
	)
}

// ngRemote has the shapes of a photo of the TSU3000. The order of the firm keys is
// known from a file of the RU980 only.
func ngRemote() *Outline {
	const axis, front = 190, 194 // The middle of the body, and of the parts on it.
	firm := path("M 65 452 L 128 452 L 128 481 C 112 480 98 479 92 478 C 78 474 69 464 65 452")
	toggle := path("M 106 523 C 114 521 124 521 132 521 C 130 530 129 540 129 548.5 L 97 548.5 C 97 538 99 527 106 523")
	free := path("M 97 561 L 129 561 C 129 570 130 580 133 588.5 C 122 588 112 588 106 586 C 99 582 97 572 97 561")
	left := path("M 192 554.7 L 155.5 529.5 C 149.5 536 147.5 544 147.5 554.7 C 147.5 565 149.5 574 155.5 580")
	return &Outline{
		Size: image.Pt(380, 636), View: image.Pt(344, 500), Screen: image.Pt(68, 106),
		Body: both(axis, `M 190 0 C 240 0 290 1 332 4 C 360 6 376 24 378.5 51 C 380 90 380 140 380 186
			C 380 260 378 325 374 386 C 371 430 368 460 363 486 C 356 530 348 562 329 592
			C 313 619 288 631 258 634 C 234 636 212 636 190 636`),
		Trim: []Shape{
			// The frame of the screen and the plate of the cursor.
			both(193.5, "M 193.5 46 C 240 46 290 47 328 48 C 340 48 345 54 345 64 L 346 440 C 346 472 322 488 280 491 C 250 493 220 493 193.5 493"),
			both(front, "M 194 508 C 230 508 262 510 280 513 C 297 516 304 527 304 545 L 303 570 C 302 588 292 598 274 600 C 250 603 222 603 194 603"),
		},
		Keys: []KeyPlace{
			{4, firm, "bar"},
			{5, path("M 130.5 452 L 193 452 L 193 483 C 172 483 151 482 130.5 481"), "bar"},
			{6, path("M 130.5 452 L 193 452 L 193 483 C 172 483 151 482 130.5 481").mirror(194.25), "bar"},
			{7, firm.mirror(194.25), "bar"},
			{10, path("M 347 91 C 360 92 371 99 373 112 L 374 150 L 347 150"), "pgup"},
			{11, rounded(347, 152, 27, 56.5, 2), "pgdn"},
			{17, rounded(347, 210.5, 27, 51.5, 2), "mute"},
			{8, rounded(347, 264, 27, 61.5, 2), "plus"},
			{9, path("M 347 327.5 L 374 327.5 L 371 368 C 370 380 363 386 354 386 L 347 386"), "minus"},
			// The cursor.
			{12, path("M 194 553.5 L 157 528 C 164 520 172 518.5 180 517.5 C 189 516.6 199 516.6 208 517.5 C 216 518.5 224 520 231 528"), "tup"},
			{13, path("M 194 556 L 231 581.5 C 224 589 216 591 208 592 C 199 593 189 593 180 592 C 172 591 164 589 157 581.5"), "tdown"},
			{14, left, "tleft"},
			{15, left.mirror(front), "tright"},
			{24, toggle.mirror(front), "dotc"}, // OK.
			{25, free.mirror(front), "home"},
			{22, toggle, "restart"},
			{23, free, "star"},
		},
	}
}

// ngColorRemote is a box. The manual of the TSU7500 gives the places of its keys.
func ngColorRemote() *Outline {
	return plain(image.Pt(344, 500), image.Pt(52, 28),
		key(4, 55, 364, 54, 16, "bar"), // The firm keys.
		key(5, 115, 364, 54, 16, "bar"),
		key(6, 175, 364, 54, 16, "bar"),
		key(7, 235, 364, 54, 16, "bar"),
		key(10, 301, 110, 34, 27, "pgup"),
		key(11, 301, 141, 34, 27, "pgdn"),
		key(17, 301, 172, 34, 27, "mute"),
		key(8, 301, 203, 34, 27, "plus"),
		key(9, 301, 234, 34, 27, "minus"),
		key(12, 159, 398, 26, 20, "tup"), // The cursor.
		key(13, 159, 452, 26, 20, "tdown"),
		key(14, 129, 422, 22, 26, "tleft"),
		key(15, 193, 422, 22, 26, "tright"),
		key(24, 245, 410, 34, 22, "dotc"), // OK.
		key(25, 245, 438, 34, 22, "home"),
		key(22, 65, 410, 34, 22, "restart"), // Toggle.
		key(23, 65, 438, 34, 22, "star"),    // The free key.
	)
}
