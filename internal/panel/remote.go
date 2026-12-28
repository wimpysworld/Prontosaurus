package panel

import (
	"image"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// Outline is our own drawing of a remote around its screen, in native pixels.
type Outline struct {
	Size   image.Point
	Screen image.Point // The corner of the screen.
	Radius int
	Keys   []KeyPlace // Only the keys whose place a source gives.
}

// KeyPlace is a hard key on the drawing.
type KeyPlace struct {
	ID     int // The number that an action uses.
	Bounds image.Rectangle
	Sign   string // The name of its icon.
}

// The remotes. The manuals give the side, the row and the order of the keys. The
// sizes and the distances are our own.
var (
	GreyRemote = classicRemote(
		key(ccf.KeyLeft, 26, 264, 62, 18, "bar"),
		key(ccf.KeyRight, 204, 264, 62, 18, "bar"),
	)
	ColorRemote = classicRemote(
		key(ccf.KeyFarLeft, 29, 264, 54, 18, "bar"),
		key(ccf.KeyLeft, 89, 264, 54, 18, "bar"),
		key(ccf.KeyRight, 149, 264, 54, 18, "bar"),
		key(ccf.KeyFarRight, 209, 264, 54, 18, "bar"),
	)
	// NG003Remote is the TSU3000. Its volume keys are above its channel keys.
	NG003Remote = ngRemote(
		column(8, 110, "plus"), column(9, 141, "minus"), column(17, 172, "mute"),
		column(10, 203, "pgup"), column(11, 234, "pgdn"),
	)
	// NGRemote is every other Pronto NG remote.
	NGRemote = ngRemote(
		column(10, 110, "pgup"), column(11, 141, "pgdn"), column(17, 172, "mute"),
		column(8, 203, "plus"), column(9, 234, "minus"),
	)
	// NEORemote has no keys, because no source gives their places.
	NEORemote = &Outline{Size: image.Pt(140, 260), Screen: image.Pt(20, 26), Radius: 24}
	// TSU9200Remote has no keys, for the same reason.
	TSU9200Remote = &Outline{Size: image.Pt(216, 340), Screen: image.Pt(20, 26), Radius: 24}
)

// PlainRemote returns the body of an iPronto or a Professional remote around a
// page. It has no keys, because no source gives their places. The page size
// depends on the file.
func PlainRemote(page image.Point) *Outline {
	const edge = 24
	return &Outline{Size: page.Add(image.Pt(2*edge, 2*edge)), Screen: image.Pt(edge, edge), Radius: 24}
}

func key(id, x, y, width, height int, sign string) KeyPlace {
	return KeyPlace{id, image.Rect(x, y, x+width, y+height), sign}
}

// column returns a key at the right of the screen of a Pronto NG remote.
func column(id, y int, sign string) KeyPlace { return key(id, 301, y, 34, 27, sign) }

// classicRemote takes the keys under the screen. The column at the right comes
// from the front view in the manual of the TS1000. The manual of the TSU6000
// shows the same column without words, so its order is an inference.
func classicRemote(under ...KeyPlace) *Outline {
	return &Outline{Size: image.Pt(318, 300), Screen: image.Pt(26, 28), Radius: 24, Keys: append(under,
		key(ccf.KeyMute, 275, 30, 34, 27, "mute"),
		key(ccf.KeyChannelUp, 275, 72, 34, 27, "pgup"),
		key(ccf.KeyChannelDown, 275, 101, 34, 27, "pgdn"),
		key(ccf.KeyVolumeUp, 275, 143, 34, 27, "plus"),
		key(ccf.KeyVolumeDown, 275, 172, 34, 27, "minus"),
	)}
}

// ngRemote takes the keys at the right of the screen. The manuals of the TSU3000,
// RU950, TSU3500, TSU7000 and TSU7500 give the places. The order of the firm keys
// is known from a file of the RU980 only.
func ngRemote(right ...KeyPlace) *Outline {
	keys := []KeyPlace{
		key(4, 55, 364, 54, 16, "bar"), // The firm keys.
		key(5, 115, 364, 54, 16, "bar"),
		key(6, 175, 364, 54, 16, "bar"),
		key(7, 235, 364, 54, 16, "bar"),
	}
	keys = append(keys, right...)
	return &Outline{Size: image.Pt(344, 500), Screen: image.Pt(52, 28), Radius: 24, Keys: append(keys,
		key(12, 159, 398, 26, 20, "tup"), // The cursor.
		key(13, 159, 452, 26, 20, "tdown"),
		key(14, 129, 422, 22, 26, "tleft"),
		key(15, 193, 422, 22, 26, "tright"),
		key(24, 245, 410, 34, 22, "dotc"), // OK.
		key(25, 245, 438, 34, 22, "home"),
		key(22, 65, 410, 34, 22, "restart"), // Toggle.
		key(23, 65, 438, 34, 22, "star"),    // The free key.
	)}
}
