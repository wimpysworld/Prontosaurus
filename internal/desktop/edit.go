package desktop

import (
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// Every edit replaces records and never changes their bytes, because other
// controls can use the same record. An edit that changes nothing leaves the
// document unmarked.

// edited brings up to date what follows from the configuration.
func (d *document) edited() {
	d.changed = true
	d.edits++
	if d.ng != nil {
		d.diagnostics = d.ng.Validate()
	} else {
		d.diagnostics = d.file.Validate()
		d.uses, _ = survey(d.file) // It fails only for a file that load refuses.
	}
	d.controls = placed(d.panel)
	d.draw()
}

func (d *document) rename(button any, name string) error {
	if name == nameOf(button) {
		return nil
	}
	switch b := button.(type) {
	case *ccf.Button:
		s, err := newString(name)
		if err != nil {
			return err
		}
		b.Name = s
	case *pcf.Item:
		// The file has both characters for the end of a line.
		raw, err := latin1(strings.NewReplacer("\r\n", "\r\n", "\n", "\r\n").Replace(name))
		if err != nil {
			return err
		}
		d.ng.SetLabel(b, raw)
	}
	d.edited()
	return nil
}

// nameOf returns the name of a button, a device or a panel.
func nameOf(record any) string {
	switch r := record.(type) {
	case *ccf.Button:
		return textOf(r.Name)
	case *ccf.Device:
		return textOf(r.Name)
	case *ccf.Panel:
		return textOf(r.Name)
	case *pcf.Item:
		return labelOf(r.Label)
	case *pcf.Device:
		return labelOf(r.Name)
	case *pcf.Page:
		return labelOf(r.Name)
	}
	return ""
}

// boundsOf returns the stored position and size of a button.
func boundsOf(control any) (at, size image.Point) {
	switch c := control.(type) {
	case *ccf.Child:
		return image.Pt(int(c.X), int(c.Y)), image.Pt(int(c.Button.Width), int(c.Button.Height))
	case *pcf.Item:
		return image.Point(c.Position.Value), image.Pt(c.Size.Value.Width, c.Size.Value.Height)
	}
	return at, size
}

// moveTo places a control in its container. The position can be too far away to
// store.
func (d *document) moveTo(control any, to image.Point) {
	limit := func(n int) int { return max(math.MinInt16, min(n, math.MaxInt16)) }
	to = image.Pt(limit(to.X), limit(to.Y))
	if at, _ := boundsOf(control); at == to {
		return
	}
	switch c := control.(type) {
	case *ccf.Child:
		c.X, c.Y = int16(to.X), int16(to.Y) //nolint:gosec // limit does this.
	case *pcf.Item:
		c.Position.Value = pcf.Point(to)
	}
	d.edited()
}

// resize changes the stored size of a button. The form limits it.
func (d *document) resize(control any, size image.Point) {
	if _, old := boundsOf(control); old == size {
		return
	}
	switch c := control.(type) {
	case *ccf.Child:
		c.Button.Width, c.Button.Height = uint16(size.X), uint16(size.Y) //nolint:gosec // The form limits it.
	case *pcf.Item:
		c.Size.Value = pcf.Size{Width: size.X, Height: size.Y}
	}
	d.edited()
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
	raw, err := latin1(text)
	if err != nil {
		return nil, err
	}
	if len(raw) > limit {
		return nil, fmt.Errorf("this has %d characters, and the limit is %d. Shorten it", len(raw), limit)
	}
	if raw == nil {
		return nil, nil
	}
	return &ccf.String{Raw: raw}, nil
}

func latin1(text string) ([]byte, error) {
	var raw []byte
	for _, r := range text {
		if r > 0xff {
			return nil, fmt.Errorf("the remote has no character %q. Use another one", r)
		}
		raw = append(raw, byte(r)) //nolint:gosec // The check above limits r.
	}
	return raw, nil
}

func wholeNumber(text string, low, high int) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || n < low || n > high {
		return 0, fmt.Errorf("enter a whole number from %d to %d", low, high)
	}
	return n, nil
}
