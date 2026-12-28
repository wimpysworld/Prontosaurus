package document

import (
	"crypto/sha256"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// Replace a shared image on one button to catch unintended changes to another
// button. Power and Play share both images. The digests are Tonto's, from
// ru940-example.expected.txt.
func TestReplaceSharedImage(t *testing.T) {
	const (
		normal  = "3d87ac065caf908eaaef2a83426f6acbe13fa8ea4c5ac9ebe0f41f5e64930521"
		pressed = "420e01d66f08ffc8c1ea919fd5665894aa5552e3d24106afc4b31573eb4c1cb2"
	)
	c, err := Load("../ccf/testdata/ru940-example.ccf")
	if err != nil {
		t.Fatal(err)
	}
	var d Document
	d.Open(c)

	// A width that is not a multiple of 8 has padding in each row.
	want := []uint8{
		0, 1, 2, 3, 0, 1, 2, 3, 3, 0,
		3, 2, 1, 0, 3, 2, 1, 0, 0, 3,
		1, 1, 2, 2, 3, 3, 0, 0, 2, 1,
	}
	source := image.NewGray(image.Rect(0, 0, 10, 3))
	for i, level := range want {
		source.SetGray(i%10, i/10, color.Gray{Y: [4]uint8{0, 80, 176, 255}[level]})
	}
	path := filepath.Join(t.TempDir(), "new.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, source); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	button := d.format.(*classic).file.Header.FirstDevice.FirstPanel.Children[0].Button
	use, err := d.ImportImage(idOf(button), false)(path)
	if err != nil {
		t.Fatal(err)
	}

	use()
	data, err := d.Encode()
	if err != nil {
		t.Fatal(err)
	}
	saved, err := ccf.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	pixels := func(b *ccf.Button, state int) []uint8 {
		p, err := b.States[state].Icon.Pixels()
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	tv := saved.Header.FirstDevice
	power, play := tv.FirstPanel.Children[0].Button, tv.Next.FirstPanel.Children[0].Button
	if got := pixels(power, ccf.ActiveUnselected); !slices.Equal(got, want) {
		t.Errorf("the normal image of Power is %v, want %v", got, want)
	}
	for _, c := range []struct {
		name   string
		button *ccf.Button
		state  int
		want   string
	}{
		{"pressed image of Power", power, ccf.ActiveSelected, pressed},
		{"normal image of Play", play, ccf.ActiveUnselected, normal},
		{"pressed image of Play", play, ccf.ActiveSelected, pressed},
	} {
		if got := fmt.Sprintf("%x", sha256.Sum256(pixels(c.button, c.state))); got != c.want {
			t.Errorf("the %s changed: got %s, want %s", c.name, got, c.want)
		}
	}
}
