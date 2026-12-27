package desktop

import (
	"fmt"
	"image"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
)

const (
	// A real file has a few hundred rows. A hostile one can share a long list
	// of panels between thousands of devices.
	maxRows = 10000
	// A real file nests about five deep. The names of all the parents are in
	// each path that Validate reports.
	maxNesting = 32
)

// document is the open configuration and the selection. The widgets hold no
// configuration data. Only the goroutine of the window uses it.
type document struct {
	file        *ccf.File // Nil before the first open.
	path        string
	changed     bool
	edits       uint64 // Grows with each change to the configuration.
	diagnostics []ccf.Diagnostic
	revision    uint64 // Grows with each change that a widget can show.

	device  *ccf.Device // Nil for the panels of the macro editor.
	panel   *ccf.Panel  // Nil when the selection is the device itself.
	list    int         // The action list of the device: 0 for its own, or a hard key plus 1.
	step    int         // An index in the action list of the selection.
	control int         // An index in controls, or -1. It names one placed control.
	pressed bool

	// The rest follows from the fields above.
	rows     []row
	controls []panel.Control
	screen   *image.Paletted
	uses     uses
}

// row is a line of the navigation. A row without a panel and a device is a
// heading.
type row struct {
	text   string
	device *ccf.Device
	panel  *ccf.Panel
}

func (r row) selectable() bool { return r.panel != nil || r.device != nil }

// configuration is a file that loaded without a fault in its structure.
type configuration struct {
	file        *ccf.File
	path        string
	diagnostics []ccf.Diagnostic
	uses        uses
}

// uses holds what the records do not tell about their place in the file.
type uses struct {
	icons   map[*ccf.Icon]int // The number of frames and buttons with the icon.
	buttons map[*ccf.Button]place
}

// place is the first place of a button.
type place struct {
	panel *ccf.Panel
	at    image.Point
}

// open replaces the document and shows its first panel.
func (d *document) open(c configuration) {
	*d = document{file: c.file, path: c.path, diagnostics: c.diagnostics, uses: c.uses, revision: d.revision, rows: rows(c.file)}
	for _, r := range d.rows {
		if r.panel != nil {
			d.show(r.device, r.panel)
			return
		}
	}
	d.show(nil, nil)
}

func (d *document) show(device *ccf.Device, p *ccf.Panel) {
	d.device, d.panel, d.control = device, p, -1
	d.list, d.step = 0, 0
	d.controls = nil
	if p != nil {
		d.controls = panel.Place(p)
	}
	d.draw()
}

func (d *document) setPressed(pressed bool) {
	d.pressed = pressed
	d.draw()
}

func (d *document) draw() {
	d.screen = panel.Draw(d.controls, d.pressed, d.file != nil && d.file.HasColor())
	d.revision++
}

// selected returns the selected control, or nil.
func (d *document) selected() *ccf.Child {
	if d.control < 0 || d.control >= len(d.controls) {
		return nil
	}
	return d.controls[d.control].Child
}

func (d *document) selectControl(i int) {
	if i != d.control {
		d.control, d.step = i, 0
	}
	d.revision++
}

// saved takes the path of the file on the disk. The document stays changed when
// it has edits that the save did not hold.
func (d *document) saved(path string, edits uint64) {
	d.path, d.changed = path, d.edits != edits
	d.revision++
}

// reveal selects the device, panel, frame or button that a diagnostic names.
// It returns the row of the navigation that shows it, or -1.
func (d *document) reveal(object any) int {
	for i, r := range d.rows {
		if r.panel == nil {
			if r.device != nil && object == r.device {
				d.show(r.device, nil)
				return i
			}
			continue
		}
		if object == r.panel {
			d.show(r.device, r.panel)
			return i
		}
		for j, c := range panel.Place(r.panel) {
			if c.Child.Frame != nil && object == c.Child.Frame || c.Child.Button != nil && object == c.Child.Button {
				d.show(r.device, r.panel)
				d.selectControl(j)
				return i
			}
		}
	}
	return -1
}

func rows(f *ccf.File) []row {
	var out []row
	panels := func(device *ccf.Device, p *ccf.Panel) {
		for ; p != nil && len(out) < maxRows; p = p.Next {
			out = append(out, row{text: label(p.Name), device: device, panel: p})
		}
	}
	section := func(title string, d *ccf.Device) {
		if d != nil {
			out = append(out, row{text: title})
		}
		for ; d != nil && len(out) < maxRows; d = d.Next {
			out = append(out, row{text: label(d.Name), device: d})
			panels(d, d.FirstPanel)
		}
	}
	section("Homes", f.Header.FirstHome)
	section("Devices", f.Header.FirstDevice)
	section("Macro groups", f.Header.FirstMacro)
	if f.Header.MacroPanel != nil {
		out = append(out, row{text: "Macro editor"})
		panels(nil, f.Header.MacroPanel)
	}
	if len(out) >= maxRows {
		out = append(out, row{text: "The list is too long to show in full."})
	}
	return out
}

// survey visits each frame and button once.
func survey(f *ccf.File) (uses, error) {
	found := uses{map[*ccf.Icon]int{}, map[*ccf.Button]place{}}
	seen := map[any]bool{}
	var walk func(children []ccf.Child, in place, depth int) error
	walk = func(children []ccf.Child, in place, depth int) error {
		if depth > maxNesting {
			return fmt.Errorf("its frames nest more than %d deep", maxNesting)
		}
		for i := range children {
			at := place{in.panel, in.at.Add(image.Pt(int(children[i].X), int(children[i].Y)))}
			switch frame, button := children[i].Frame, children[i].Button; {
			case frame != nil && !seen[frame]:
				seen[frame] = true
				if frame.Icon != nil {
					found.icons[frame.Icon]++
				}
				if err := walk(frame.Children, at, depth+1); err != nil {
					return err
				}
			case button != nil && !seen[button]:
				seen[button] = true
				found.buttons[button] = at
				for icon := range iconsOf(button) {
					found.icons[icon]++
				}
			}
		}
		return nil
	}
	panels := func(p *ccf.Panel) error {
		for ; p != nil && !seen[p]; p = p.Next {
			seen[p] = true
			if err := walk(p.Children, place{panel: p}, 0); err != nil {
				return err
			}
		}
		return nil
	}
	for _, list := range []*ccf.Device{f.Header.FirstHome, f.Header.FirstDevice, f.Header.FirstMacro} {
		for d := list; d != nil && !seen[d]; d = d.Next {
			seen[d] = true
			if err := panels(d.FirstPanel); err != nil {
				return uses{}, err
			}
		}
	}
	return found, panels(f.Header.MacroPanel)
}

func iconsOf(b *ccf.Button) map[*ccf.Icon]bool {
	icons := map[*ccf.Icon]bool{}
	for _, s := range b.States {
		if s.Icon != nil {
			icons[s.Icon] = true
		}
	}
	return icons
}
