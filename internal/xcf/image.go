package xcf

import (
	"bytes"
	"cmp"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"maps"
	"path"
	"slices"
	"strconv"

	"github.com/wimpysworld/Prontosaurus/internal/archive"
)

// MaxImage is the largest width or height of a new image.
const MaxImage = 640

// NewImage returns an image for SetImage, as a PNG file.
func NewImage(img image.Image) (*Image, error) {
	size := img.Bounds().Size()
	if size.X < 1 || size.Y < 1 || size.X > MaxImage || size.Y > MaxImage {
		return nil, fmt.Errorf("an image can have at most %d x %d pixels", MaxImage, MaxImage)
	}
	flat := image.NewNRGBA(image.Rectangle{Max: size})
	draw.Draw(flat, flat.Rect, img, img.Bounds().Min, draw.Src)
	var out bytes.Buffer
	if err := png.Encode(&out, flat); err != nil {
		return nil, err
	}
	return &Image{Member: &Member{Data: out.Bytes()}}, nil
}

// include puts an image in the table when it is not there. It gets the next id, and
// its file keeps its type.
func (f *File) include(undo *[]func(), i *Image) {
	if slices.Contains(f.Images, i) {
		return
	}
	extension := cmp.Or(path.Ext(i.Member.Name), ".png")
	id := 0
	for _, other := range f.Images {
		n, _ := strconv.Atoi(other.ID)
		id = max(id, n)
	}
	name := ""
	for name == "" || f.Members[archive.Key("Bitmaps/"+name)] != nil {
		id++
		name = fmt.Sprintf("Bitmap_id%d%s", id, extension)
	}
	e := f.part(f.Root, 2, fmt.Sprintf("<Image Id=\"%d\">\n  <FileName>.\\Bitmaps\\%s</FileName>\n</Image>", id, name))
	i.Record = newRecord(e)
	i.FileName = value(&decoder{file: f}, e, "FileName", parseText)
	i.Member.Name = "Bitmaps/" + name
	alter(undo, &f.Members)
	f.Members = maps.Clone(f.Members)
	f.Members[archive.Key(i.Member.Name)] = i.Member
	insert(undo, &f.Images, len(f.Images), i)
}

// SetImage changes the image of an item or a firm key, or removes it when i is nil.
// It never changes a present image, because others can use it, and it keeps the size
// of the item. The removal of the normal image also removes the pressed one.
func (f *File) SetImage(l *Look, pressed bool, i *Image) []func() {
	var undo []func()
	if i != nil {
		f.include(&undo, i)
	}
	if pressed || i == nil {
		alter(&undo, &l.Pressed)
		l.Pressed = Ref[Image]{Target: i}
	}
	if !pressed {
		alter(&undo, &l.Images)
		var images []Ref[Image]
		if i != nil {
			images = []Ref[Image]{{Target: i}}
		}
		l.Images = append(images, l.Images[min(1, len(l.Images)):]...)
	}
	return undo
}
