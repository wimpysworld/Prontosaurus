package desktop

import (
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
)

// Every edit replaces records and never changes their bytes, because other
// controls can use the same record. An edit that changes nothing leaves the
// document unmarked.

// edited brings up to date what follows from the configuration.
func (d *document) edited() {
	d.changed = true
	d.edits++
	d.diagnostics = d.file.Validate()
	d.uses, _ = survey(d.file) // It fails only for a file that load refuses.
	if d.panel != nil {
		d.controls = panel.Place(d.panel)
	}
	d.draw()
}

func (d *document) rename(b *ccf.Button, name string) error {
	if name == textOf(b.Name) {
		return nil
	}
	s, err := newString(name)
	if err != nil {
		return err
	}
	b.Name = s
	d.edited()
	return nil
}

// move places a control in its container.
func (d *document) move(c *ccf.Child, x, y int16) {
	if c.X != x || c.Y != y {
		c.X, c.Y = x, y
		d.edited()
	}
}

// moveTo is move for a position that can be too far away to store.
func (d *document) moveTo(c *ccf.Child, to image.Point) {
	limit := func(n int) int16 { return int16(max(math.MinInt16, min(n, math.MaxInt16))) }
	d.move(c, limit(to.X), limit(to.Y))
}

// resize changes the stored width or height that side points to.
func (d *document) resize(side *uint16, size uint16) {
	if *side != size {
		*side = size
		d.edited()
	}
}

// setImage replaces the image that a button shows now, or removes it when
// icon is nil.
func (d *document) setImage(b *ccf.Button, pressed bool, icon *ccf.Icon) {
	state := &b.States[panel.State(b, pressed)]
	if state.Icon != icon {
		state.Icon = icon
		d.edited()
	}
}

// setExtender changes the route of one device in a colour file.
func (d *document) setExtender(device *ccf.Device, value uint8) {
	if device.RFExtender != value {
		device.RFExtender = value
		d.edited()
	}
}

func textOf(s *ccf.String) string {
	if s == nil {
		return ""
	}
	return s.Text()
}

// newString returns nil for an empty text, as ProntoEdit stores it.
func newString(text string) (*ccf.String, error) {
	const limit = 255 // The length has one byte.
	var raw []byte
	for _, r := range text {
		if r > 0xff {
			return nil, fmt.Errorf("the remote has no character %q. Use another one", r)
		}
		raw = append(raw, byte(r)) //nolint:gosec // The check above limits r.
	}
	if len(raw) > limit {
		return nil, fmt.Errorf("this has %d characters, and the limit is %d. Shorten it", len(raw), limit)
	}
	if raw == nil {
		return nil, nil
	}
	return &ccf.String{Raw: raw}, nil
}

func wholeNumber(text string, low, high int) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || n < low || n > high {
		return 0, fmt.Errorf("enter a whole number from %d to %d", low, high)
	}
	return n, nil
}
