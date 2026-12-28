package document

import (
	"errors"
	"fmt"
	"image"

	"github.com/wimpysworld/Prontosaurus/internal/panel"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// imageRef returns the image of a button in one state, or that of a panel.
func imageRef(control ID, pressed bool) pcf.Ref[pcf.Bitmap] {
	i, _ := control.record.(*pcf.Item)
	switch {
	case i == nil:
	case i.Kind == pcf.ItemButton && pressed:
		return i.BitmapPressed
	case i.Kind == pcf.ItemButton:
		return i.BitmapNormal
	case i.Kind == pcf.ItemPanel && len(i.Bitmaps) > 0:
		return i.Bitmaps[0]
	}
	return pcf.Ref[pcf.Bitmap]{}
}

func (f *ng) image(control ID, pressed bool) ID { return idOf(imageRef(control, pressed).Target) }

func (f *ng) imageText(control ID, pressed bool) string {
	if i, ok := control.record.(*pcf.Item); !ok || i.Kind != pcf.ItemButton && i.Kind != pcf.ItemPanel {
		return ""
	}
	return pageImage(imageRef(control, pressed))
}

func (f *ng) picture(control ID, pressed bool) (image.Image, error) {
	b := imageRef(control, pressed).Target
	if b == nil {
		return nil, errNoImage
	}
	return panel.Picture(b, f.file.Variant.Grey())
}

func (f *ng) imageReader(control ID, pressed bool) func(path string) (ID, error) {
	grey, check := f.file.Variant.Grey(), imageRule(control, pressed)
	return func(path string) (ID, error) {
		img, err := openImage(path, panel.PageBounds.Size())
		if err != nil {
			return ID{}, err
		}
		if err := check(img.Bounds().Size()); err != nil {
			return ID{}, err
		}
		b, err := pcf.NewBitmap(img, grey)
		if err != nil {
			return ID{}, err
		}
		return idOf(b), nil
	}
}

// imageRule returns the check of the size of a new image. As in ProntoProEdit
// NG, a pressed image needs a normal one and is not larger. An image that cannot
// be read sets no limit. The check does not use the item.
func imageRule(control ID, pressed bool) func(size image.Point) error {
	i := control.record.(*pcf.Item)
	switch i.Kind {
	case pcf.ItemPanel:
		return func(image.Point) error { return nil }
	case pcf.ItemButton:
	default:
		return func(image.Point) error { return errors.ErrUnsupported }
	}
	if pressed && i.BitmapNormal.Target == nil {
		return func(image.Point) error {
			return errors.New("the button has no normal image. Import a normal image first")
		}
	}
	var other image.Point
	known := false
	if b := imageRef(control, !pressed).Target; b != nil {
		if img, err := b.Image(); err == nil {
			other, known = img.Bounds().Size(), true
		}
	}
	return func(size image.Point) error {
		switch {
		case known && pressed && (size.X > other.X || size.Y > other.Y):
			return fmt.Errorf("it has %d × %d pixels, and the normal image has %d × %d. Use a smaller image", size.X, size.Y, other.X, other.Y)
		case known && !pressed && (size.X < other.X || size.Y < other.Y):
			return fmt.Errorf("it has %d × %d pixels, and the pressed image has %d × %d. Use a larger image, or remove the pressed image first", size.X, size.Y, other.X, other.Y)
		}
		return nil
	}
}

func (f *ng) setImage(control ID, pressed bool, img ID) (changes, error) {
	b, _ := img.record.(*pcf.Bitmap)
	if b != nil {
		// The other image can change while the file of this one is read.
		stored, err := b.Image()
		if err == nil {
			err = imageRule(control, pressed)(stored.Bounds().Size())
		}
		if err != nil {
			return nil, err
		}
	}
	var undo changes = f.file.SetImage(control.record.(*pcf.Item), pressed, b)
	if err := f.file.Full(); b != nil && err != nil {
		undo.back()
		return nil, err
	}
	return undo, nil
}
