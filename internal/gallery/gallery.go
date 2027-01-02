// Package gallery holds ready-made controls, and reads and writes gallery files.
package gallery

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// Screen is a kind of screen that an item is for.
type Screen string

// The screens.
const (
	FourGreys    Screen = "4 greys"
	SixteenGreys Screen = "16 greys"
	Colour       Screen = "colour"
	NEO          Screen = "4 greys and 100 × 129 pixels"
	IPronto      Screen = "24-bit colour"
	Wall         Screen = "colour and 320 × 240 pixels"
	Large        Screen = "colour and 640 × 480 pixels"
)

// limits holds the size of the largest page of each screen. A page image of the
// iPronto editor has one more pixel.
var limits = map[Screen]image.Point{
	FourGreys: {240, 220}, SixteenGreys: {240, 320}, Colour: {240, 320},
	NEO: {100, 129}, IPronto: {629, 468}, Wall: {320, 240}, Large: {640, 480},
}

// Limit returns the size of the largest image that a person can add for the
// screen, or a zero point for an unknown one.
func (s Screen) Limit() image.Point { return limits[s] }

// Look holds the colours of one state, as red, green and blue.
type Look struct{ Ink, Background [3]uint8 }

// Item is a control without actions.
type Item struct {
	Screen   Screen  `json:"screen"`
	Category string  `json:"category"`
	Name     string  `json:"name"`
	Button   bool    `json:"button"` // False for a frame or a symbol.
	Label    string  `json:"label,omitempty"`
	Points   int     `json:"points,omitempty"` // 0 hides the label.
	Looks    [2]Look `json:"looks"`            // Normal and pressed.
	Normal   []byte  `json:"normal"`           // PNG.
	Pressed  []byte  `json:"pressed,omitempty"`
}

// The limits of a gallery file.
const (
	MaxFile  = 64 << 20
	MaxItems = 10000
	// The largest image of a control in a file of any remote.
	maxWidth, maxHeight = 640, 640
)

// Load reads a gallery file, which can come from another person. A missing file
// gives no items. After any error, do not write over the file.
func Load(path string) ([]Item, error) {
	data, err := ccf.ReadRegular(path, MaxFile+1)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return decode(data)
}

// Save writes a gallery file and makes its folder. It changes nothing when Load
// would refuse the result.
func Save(path string, items []Item) error {
	data, err := json.Marshal(items)
	if err != nil {
		return err
	}
	if _, err := decode(data); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return ccf.WriteChecked(path, data, nil, func(data []byte) error {
		_, err := decode(data)
		return err
	})
}

// Merge adds the items that are not equal to a present one.
func Merge(old, more []Item) []Item {
	type key struct {
		screen                                 Screen
		category, name, label, normal, pressed string
		button                                 bool
		points                                 int
		looks                                  [2]Look
	}
	keyOf := func(i Item) key {
		return key{i.Screen, i.Category, i.Name, i.Label, string(i.Normal), string(i.Pressed), i.Button, i.Points, i.Looks}
	}
	all, seen := slices.Clone(old), map[key]bool{}
	for _, i := range old {
		seen[keyOf(i)] = true
	}
	for _, i := range more {
		if k := keyOf(i); !seen[k] {
			seen[k] = true
			all = append(all, i)
		}
	}
	return all
}

func decode(data []byte) ([]Item, error) {
	if len(data) > MaxFile {
		return nil, fmt.Errorf("the gallery file is larger than %d MiB", MaxFile>>20)
	}
	// An array drops the elements after its end, so a hostile list takes no memory.
	var read [MaxItems + 1]*Item
	if json.Unmarshal(data, &read) != nil {
		return nil, errors.New("the file is damaged, or it is not a gallery. Try a backup copy of your gallery")
	}
	if read[MaxItems] != nil {
		return nil, fmt.Errorf("the gallery file has more than %d items", MaxItems)
	}
	var items []Item
	for n, i := range read {
		if i == nil {
			continue
		}
		if err := i.Check(); err != nil {
			return nil, fmt.Errorf("item %d of the gallery file cannot be used: %w", n+1, err)
		}
		items = append(items, *i)
	}
	return items, nil
}

// Known reports whether items can be for the screen.
func (s Screen) Known() bool { return s.Limit() != image.Point{} }

// Check returns why a gallery file cannot hold the item, or nil.
func (i *Item) Check() error {
	if !i.Screen.Known() {
		return errors.New("its screen is unknown")
	}
	if i.Name == "" {
		return errors.New("it has no name")
	}
	if len(i.Normal) == 0 {
		return errors.New("it has no normal image")
	}
	width, height, err := size(i.Normal)
	if err != nil || len(i.Pressed) == 0 {
		return err
	}
	w, h, err := size(i.Pressed)
	if err == nil && (w > width || h > height) {
		err = errors.New("its pressed image is larger than its normal image")
	}
	return err
}

// size decodes an image completely, to find any damage.
func size(data []byte) (width, height int, err error) {
	damaged := errors.New("one of its images is damaged")
	// A small file can hold a huge image, so check the size first.
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, damaged
	}
	if config.Width > maxWidth || config.Height > maxHeight {
		return 0, 0, fmt.Errorf("one of its images has %d × %d pixels, and the limit is %d × %d", config.Width, config.Height, maxWidth, maxHeight)
	}
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		return 0, 0, damaged
	}
	return config.Width, config.Height, nil
}
