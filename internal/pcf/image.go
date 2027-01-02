package pcf

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"slices"
	"strings"

	"golang.org/x/image/bmp"

	"github.com/wimpysworld/Prontosaurus/internal/archive"
)

// Grey reports whether the screen of the remote has 16 greys and no colours.
func (v Variant) Grey() bool { return slices.Contains([]string{"003", "005", "011", "012"}, v.Type) }

// greyStep is the distance between two of the 16 greys.
const greyStep = 17

// NewBitmap returns an image record for SetImage. A grey remote gets a BMP image
// with 16 greys, and any other one a PNG image.
func NewBitmap(img image.Image, grey bool) (*Bitmap, error) {
	size := img.Bounds().Size()
	flat := image.NewNRGBA(image.Rectangle{Max: size})
	// clear tells that a pixel is more than half transparent, and solid that none is
	// transparent at all.
	clear, solid := false, true
	for y := range size.Y {
		for x := range size.X {
			c := color.NRGBAModel.Convert(img.At(img.Bounds().Min.X+x, img.Bounds().Min.Y+y)).(color.NRGBA)
			flat.SetNRGBA(x, y, c)
			clear, solid = clear || c.A < 128, solid && c.A == 255
		}
	}
	b := &Bitmap{Transparency: "NoTransparency"}
	var out bytes.Buffer
	if !grey {
		if !solid {
			b.Transparency = "AlphaTransparency"
		}
		err := png.Encode(&out, flat)
		b.Member = &Member{Data: out.Bytes()}
		return b, err
	}

	// The transparent pixels have a level of their own, and it is this one.
	const hidden = 1
	if clear {
		b.Transparency, b.TransparentColorIndex.Value = "TransparentColorIndex", hidden
	}
	var greys color.Palette
	for level := range 16 {
		greys = append(greys, color.Gray{Y: uint8(level * greyStep)}) //nolint:gosec // At most 255.
	}
	levels := image.NewPaletted(flat.Rect, greys)
	for y := range size.Y {
		for x := range size.X {
			c := flat.NRGBAAt(x, y)
			level := uint8(hidden)
			if c.A >= 128 {
				c.A = 255
				level = uint8((int(color.GrayModel.Convert(c).(color.Gray).Y) + greyStep/2) / greyStep) //nolint:gosec // At most 15.
				if clear && level == hidden {
					level = 0
				}
			}
			levels.SetColorIndex(x, y, level)
		}
	}
	err := bmp.Encode(&out, levels)
	b.Member = &Member{Data: out.Bytes()}
	return b, err
}

// SetImage changes the image of a button or a panel, or removes it when b is nil.
// It never changes a present image, because other items can use it. A normal
// image sets the size of the item, and its removal removes the pressed one too.
// The caller checks the sizes.
func (f *File) SetImage(i *Item, pressed bool, b *Bitmap) []func() {
	var undo []func()
	old := map[*Bitmap]bool{}
	set := func(r *Ref[Bitmap], b *Bitmap) {
		if r.Target != nil {
			old[r.Target] = true
		}
		change(&undo, r)
		if r.Target = b; b == nil {
			*r = Ref[Bitmap]{}
		}
	}
	switch {
	case i.Kind == ItemPanel:
		images := slices.Clone(i.Bitmaps)
		if len(images) == 0 {
			images = make([]Ref[Bitmap], 1)
		}
		if images[0].Target != nil {
			old[images[0].Target] = true
		}
		if images[0].Target = b; b == nil {
			images = images[1:]
		}
		change(&undo, &i.Bitmaps)
		i.Bitmaps = images
	case pressed:
		set(&i.BitmapPressed, b)
	default:
		set(&i.BitmapNormal, b)
		if b == nil {
			set(&i.BitmapPressed, nil)
		}
	}
	if b != nil {
		if !slices.Contains(f.Bitmaps, b) {
			grow(&undo, &f.Bitmaps, []*Bitmap{b})
		}
		if img, err := b.Image(); err == nil && (i.Kind == ItemPanel || !pressed) {
			change(&undo, &i.Size)
			i.Size.Value = Size{img.Bounds().Dx(), img.Bounds().Dy()}
		}
	}

	for _, user := range f.Items {
		delete(old, user.BitmapNormal.Target)
		delete(old, user.BitmapPressed.Target)
		for _, r := range user.Bitmaps {
			delete(old, r.Target)
		}
	}
	gone := map[any]bool{}
	for b := range old {
		// An element that the model does not know can use the record too.
		if b.Element == nil || !slices.Contains(f.foreign, b.ID) {
			gone[b] = true
		}
	}
	drop(&undo, &f.Bitmaps, gone)
	return undo
}

func (b *Bitmap) extension() string {
	switch {
	case bytes.HasPrefix(b.Member.Data, pngStart):
		return "png"
	case bytes.HasPrefix(b.Member.Data, jpegStart): // From another iPronto file.
		return "jpg"
	}
	return "bmp"
}

// newImage names a new image record with a free id from the lowest one, and
// returns the id and the text of the record. No member of the original archive
// has the name in any letter case, because Windows ignores the case.
func (w *writer) newImage(b *Bitmap, id int) (int, string) {
	name := func() string { return fmt.Sprintf("Bitmaps/Bitmap_id%d.%s", id, b.extension()) }
	for w.file.members[archive.Key(name())] != nil {
		id++
	}
	w.images = append(w.images, &Member{Name: name(), Data: b.Member.Data})

	mode := "<" + b.Transparency + "/>"
	switch {
	case b.Transparency == "TransparentColorIndex":
		mode = fmt.Sprintf("<%s>%d</%[1]s>", b.Transparency, b.TransparentColorIndex.Value)
	case b.Transparency == "NoTransparency" && w.file.Variant.beforeVersion3():
		mode = ""
	case w.eol == "\r\n": // Real files with these line ends have this form.
		mode = fmt.Sprintf("<%s></%[1]s>", b.Transparency)
	}
	text := w.eol + `<FileName>.\` + strings.ReplaceAll(name(), "/", `\`) + "</FileName>" + w.eol
	if mode != "" {
		text += mode + w.eol
	}
	return id, text
}

// deletedMembers returns the keys of the images that only deleted records use.
func (f *File) deletedMembers() map[string]bool {
	deleted := map[string]bool{}
	for _, images := range [][]*Bitmap{f.images, f.Bitmaps} {
		for _, b := range images {
			if b.Member != nil {
				deleted[archive.Key(b.Member.Name)] = !slices.Contains(f.Bitmaps, b)
			}
		}
	}
	return deleted
}

// tooMany says why the archive with new images could not be opened again, or
// returns nil.
func (f *File) tooMany(text []byte, added []*Member) error {
	deleted := f.deletedMembers()
	count, size := 1+len(added), len(text)
	for key, m := range f.members {
		if key != archive.XMLName && !deleted[key] {
			count, size = count+1, size+len(m.Data)
		}
	}
	for _, m := range added {
		size += len(m.Data)
	}
	switch {
	case count > archive.MaxMembers:
		return fmt.Errorf("the file has no space for it, because it can have only %d images", archive.MaxMembers-1)
	case size > archive.MaxTotalSize:
		return fmt.Errorf("the file has no space for it, because its content can have only %d MiB", archive.MaxTotalSize>>20)
	}
	return nil
}
