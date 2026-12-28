package document

import (
	"errors"
	"fmt"
	"image"

	"github.com/wimpysworld/Prontosaurus/internal/gallery"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
	"github.com/wimpysworld/Prontosaurus/internal/xcf"
)

// hasImages reports whether the image of a control can change. A system item has
// one image for each of its states.
func hasImages(control ID) bool {
	i, ok := control.record.(*xcf.Item)
	return lookIn(control) != nil && (!ok || i.Kind == xcf.ItemButton || i.Kind == xcf.ItemPanel)
}

func imageOf(control ID, pressed bool) *xcf.Image {
	if !hasImages(control) {
		return nil
	}
	l := lookIn(control)
	if i, ok := control.record.(*xcf.Item); pressed && (!ok || i.Kind == xcf.ItemButton) {
		return l.Pressed.Target
	}
	if len(l.Images) > 0 {
		return l.Images[0].Target
	}
	return nil
}

func (f *professional) image(control ID, pressed bool) ID { return idOf(imageOf(control, pressed)) }

func (f *professional) imageText(control ID, pressed bool) string {
	if !hasImages(control) {
		return ""
	}
	return f.pictureText(imageOf(control, pressed))
}

func (f *professional) pictureText(i *xcf.Image) string {
	if i == nil {
		return "None"
	}
	img, err := panel.ProfessionalPicture(i)
	if err != nil {
		return "An image that Prontosaurus cannot read"
	}
	size := img.Bounds().Size()
	return fmt.Sprintf("%d × %d", size.X, size.Y)
}

func (f *professional) picture(control ID, pressed bool) (image.Image, error) {
	i := imageOf(control, pressed)
	if i == nil {
		return nil, errNoImage
	}
	return panel.ProfessionalPicture(i)
}

var errNoNormal = errors.New("the button has no normal image. Import a normal image first")

func (f *professional) imageReader(control ID, pressed bool) func(path string) (ID, error) {
	// No image needs to be larger than the screen.
	limit, lacks := f.area(nil).Size(), pressed && imageOf(control, false) == nil
	return func(path string) (ID, error) {
		img, err := openImage(path, limit)
		if err != nil {
			return ID{}, err
		}
		if lacks {
			return ID{}, errNoNormal
		}
		i, err := xcf.NewImage(img)
		if err != nil {
			return ID{}, err
		}
		return idOf(i), nil
	}
}

// setImage keeps the size of the control. The remote then shows the image in that
// size.
func (f *professional) setImage(control ID, pressed bool, img ID) (changes, error) {
	i, _ := img.record.(*xcf.Image)
	if i != nil && pressed && imageOf(control, false) == nil { // It can go while the file is read.
		return nil, errNoNormal
	}
	return f.checked(f.file.SetImage(lookIn(control), pressed, i))
}

// screen names one that no gallery item has.
func (f *professional) screen() gallery.Screen { return gallery.Screen(f.screenText()) }

func (f *professional) dress(ID, image.Image, image.Image) (changes, error) {
	return nil, errNoGallery
}
