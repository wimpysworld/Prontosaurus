package document

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/gallery"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// galleryFormat is the part of format for the gallery.
type galleryFormat interface {
	screen() gallery.Screen
	points(control ID) int // The size of the label, or 0 when it is hidden.
	// dress gives a new control its images, in the colours of the remote. It needs
	// the colours of the control first. The pressed image can be nil.
	dress(control ID, normal, pressed image.Image) (changes, error)
}

const ownItems = "My items"

var errNoGallery = errors.New("the gallery holds no items for this kind of remote yet")

// GalleryScreen returns the screen of the open file, or an empty value.
func (d *Document) GalleryScreen() gallery.Screen {
	if d.format == nil {
		return ""
	}
	return d.format.screen()
}

// GalleryItem makes an item from the selected control, without its actions. The
// file can be read-only.
func (d *Document) GalleryItem() (gallery.Item, error) {
	control := d.Selected()
	if control.IsZero() {
		return gallery.Item{}, errors.New("select one control first")
	}
	if !d.GalleryScreen().Known() {
		return gallery.Item{}, errNoGallery
	}
	return itemOf(d.format, control)
}

// itemOf makes an item from a control of a file whose screen is known.
func itemOf(f format, control ID) (gallery.Item, error) {
	if f.image(control, false).IsZero() {
		return gallery.Item{}, errors.New("the control has no image. Use Copy or Duplicate for it")
	}
	name := strings.Join(strings.Fields(f.name(control)), " ")
	i := gallery.Item{
		Screen: f.screen(), Category: ownItems, Name: cmp.Or(name, Capital(f.kindWord(control))),
		Button: !f.button(control).IsZero(), Label: f.name(control), Points: f.points(control),
		Looks: looksOf(f, control),
	}
	for state, out := range []*[]byte{&i.Normal, &i.Pressed} {
		pressed := state == 1
		if pressed && !i.Button {
			break
		}
		if f.image(control, pressed).IsZero() {
			continue
		}
		img, err := f.picture(control, pressed)
		if err != nil {
			return gallery.Item{}, err
		}
		if *out, err = encodePNG(img); err != nil {
			return gallery.Item{}, err
		}
	}
	return i, i.Check()
}

// looksOf returns the colours of a control. A frame has no pressed state.
func looksOf(f format, control ID) (looks [2]gallery.Look) {
	for state := range looks {
		if state == 1 && f.button(control).IsZero() {
			break
		}
		_, ink := f.colour(control, state, true)
		_, background := f.colour(control, state, false)
		looks[state] = gallery.Look{Ink: levels(ink), Background: levels(background)}
	}
	return looks
}

func levels(c color.Color) [3]uint8 {
	rgb := color.RGBAModel.Convert(c).(color.RGBA)
	return [3]uint8{rgb.R, rgb.G, rgb.B}
}

func encodePNG(img image.Image) ([]byte, error) {
	var out bytes.Buffer
	err := png.Encode(&out, img)
	return out.Bytes(), err
}

// ImageItem makes a symbol from a PNG or BMP file.
func ImageItem(path string, s gallery.Screen) (gallery.Item, error) {
	data, err := readImageFile(path)
	if err != nil {
		return gallery.Item{}, err
	}
	return imageItem(filepath.Base(path), data, s)
}

// imageItem makes a symbol from the content of a PNG or BMP file.
func imageItem(base string, data []byte, s gallery.Screen) (gallery.Item, error) {
	limit := panel.PageBounds.Size()
	switch {
	case !s.Known():
		return gallery.Item{}, errNoGallery
	case s == gallery.FourGreys:
		limit = panel.Bounds.Size()
	}
	img, err := decodeImage(data, limit)
	if err != nil {
		return gallery.Item{}, err
	}
	white := [3]uint8{255, 255, 255}
	i := gallery.Item{
		Screen: s, Category: ownItems, Name: stem(base),
		Looks: [2]gallery.Look{{Background: white}, {Background: white}},
	}
	if _, err := latin1(i.Name); err == nil { // The remote cannot store every name.
		i.Label = i.Name
	}
	i.Normal, err = encodePNG(img)
	return i, err
}

// InsertItem puts an item on the shown panel with its corner at a point, and
// selects it. Without a point, it goes in the middle of the selected Classic
// frame, when that is larger, or of the panel.
func (d *Document) InsertItem(i gallery.Item, at *image.Point) error {
	switch {
	case d.Shown.IsZero():
		return errors.New("show a panel first")
	case d.ReadOnly() != "":
		return errors.New("the file is read-only, because " + d.ReadOnly())
	case i.Screen != d.format.screen():
		return fmt.Errorf("it is for a screen with %s, and the screen of this file has %s", i.Screen, d.format.screen())
	}
	normal, err := png.Decode(bytes.NewReader(i.Normal))
	if err != nil {
		return fmt.Errorf("%w: %w", errNotImage, err)
	}
	size := normal.Bounds().Size()
	if err := fits(size, d.Screen.Rect.Size()); err != nil {
		return err
	}
	var pressed image.Image
	if i.Button && len(i.Pressed) > 0 {
		if pressed, err = png.Decode(bytes.NewReader(i.Pressed)); err != nil {
			return fmt.Errorf("%w: %w", errNotImage, err)
		}
	}

	in, room := d.panel(), d.Screen.Rect
	var to image.Point
	if at != nil {
		to = *at
	} else {
		// A frame that the item would cover, such as a symbol, is not a container.
		if c := d.placed(); c != nil && c.Child != nil && c.Child.Frame != nil &&
			fits(size, c.Bounds.Size()) == nil && size != c.Bounds.Size() {
			in.Control, room = idOf(c.Child), c.Bounds
		}
		taken := map[image.Point]bool{}
		for _, c := range d.Controls {
			taken[c.Bounds.Min] = true
		}
		to = fit(room.Size().Sub(size).Div(2), size, room.Size())
		for taken[room.Min.Add(to)] {
			to = to.Add(image.Pt(copyOffset, copyOffset))
		}
	}
	to = fit(to, size, room.Size())

	err = d.alter(func() (Part, changes, error) {
		kind := PartFrame
		if i.Button {
			kind = PartButton
		}
		part, undo, err := d.format.addPart(kind, in)
		if err != nil {
			return part, undo, err
		}
		control := part.Control
		renamed, err := d.format.rename(control, i.Label)
		undo = append(undo, renamed...)
		if err != nil {
			return part, undo, err
		}
		undo = append(undo, d.format.setFont(control, nearestFont(d.format.fonts(), i.Points))...)
		palette := d.format.palette()
		for state := range d.format.states(control) {
			look := i.Looks[state%2] // The odd ones are pressed.
			for n, c := range [][3]uint8{look.Background, look.Ink} {
				undo = append(undo, d.format.setColour(control, state, n == 1, palette.Index(color.RGBA{c[0], c[1], c[2], 255}))...)
			}
		}
		dressed, err := d.format.dress(control, normal, pressed)
		undo = append(undo, dressed...)
		if err != nil {
			return part, undo, err
		}
		return part, append(undo, d.format.put(control, to, size)...), nil
	})
	if err == nil {
		d.Message = "Added " + label(i.Name)
	}
	return err
}

// nearestFont returns an index in the names from format.fonts. The first one
// hides the label.
func nearestFont(names []string, points int) int {
	if points <= 0 {
		return 0
	}
	best, least := 0, 0
	for i, name := range names[1:] {
		var size int
		_, _ = fmt.Sscan(name, &size) // Each name starts with its size.
		if off := max(size-points, points-size); best == 0 || off < least {
			best, least = i+1, off
		}
	}
	return best
}

func (f *classic) screen() gallery.Screen {
	if f.file.HasColor() {
		return gallery.Colour
	}
	return gallery.FourGreys
}

func (f *classic) points(control ID) int { return panel.Points(*fontOf(control)) }

// dress sets the states with and without actions. The images would otherwise go
// away when the button gets its first action.
func (f *classic) dress(control ID, normal, pressed image.Image) (changes, error) {
	c, inColor := control.record.(*ccf.Child), f.file.HasColor()
	if c.Frame != nil {
		return replace(&c.Frame.Icon, f.stored(newIcon(normal, c.Frame.Colors.Background(), inColor))), nil
	}
	states := &c.Button.States
	undo := changes{keep(states)}
	set := func(img image.Image, inactive, active int) {
		icon := f.stored(newIcon(img, states[inactive].Colors.Background(), inColor))
		states[inactive].Icon, states[active].Icon = icon, icon
	}
	set(normal, ccf.InactiveUnselected, ccf.ActiveUnselected)
	if pressed != nil {
		set(pressed, ccf.InactiveSelected, ccf.ActiveSelected)
	}
	return undo, nil
}

// stored returns an equal image of the file, or the new one. A page of equal
// keys then takes the space of one key.
func (f *classic) stored(icon *ccf.Icon) *ccf.Icon {
	for i := range f.uses.icons {
		if i.Width == icon.Width && i.Height == icon.Height && i.Type == icon.Type && bytes.Equal(i.Data, icon.Data) {
			return i
		}
	}
	return icon
}

func (f *ng) screen() gallery.Screen {
	switch {
	case f.ipronto():
		return iprontoScreen
	case f.neo():
		return neoScreen
	case f.pro41():
		return f.pro41Screen()
	case f.file.Variant.Grey():
		return gallery.SixteenGreys
	}
	return gallery.Colour
}

func (f *ng) points(control ID) int { return control.record.(*pcf.Item).Font.Value.Size }

func (f *ng) dress(control ID, normal, pressed image.Image) (changes, error) {
	var undo changes
	for n, img := range []image.Image{normal, pressed} {
		if img == nil {
			continue
		}
		b, err := f.newBitmap(img)
		if err != nil {
			return undo, err
		}
		mode := func(b *pcf.Bitmap) string { return cmp.Or(b.Transparency, "NoTransparency") } // An old file leaves it out.
		for _, old := range f.file.Bitmaps {                                                   // As in classic.stored.
			if old.Member != nil && mode(old) == mode(b) && bytes.Equal(old.Member.Data, b.Member.Data) &&
				old.TransparentColorIndex.Value == b.TransparentColorIndex.Value {
				b = old
				break
			}
		}
		set, err := f.setImage(control, n == 1, idOf(b))
		undo = append(undo, set...)
		if err != nil {
			return undo, err
		}
	}
	return undo, nil
}
