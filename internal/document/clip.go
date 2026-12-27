package document

import (
	"errors"
	"image"
	"math"
	"slices"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
)

// The person can then see that there are two.
const copyOffset = 10

// clipboard holds copies of controls that are in no file.
type clipboard struct {
	content any               // From format.clip.
	bounds  []image.Rectangle // The place of each original on the screen.
	// The frames among the originals and among the last pasted controls. A paste
	// goes beside them, not in them.
	copied, pasted []*ccf.Frame
}

func framesAt(controls []panel.Control, indexes []int) []*ccf.Frame {
	var frames []*ccf.Frame
	for _, i := range indexes {
		if c := controls[i].Child; c != nil && c.Frame != nil {
			frames = append(frames, c.Frame)
		}
	}
	return frames
}

// Copy keeps copies of the selected controls for Paste.
func (d *Document) Copy() error {
	roots, err := d.rootsFor(1, func(r Rights) bool { return r.Copy })
	if err != nil {
		return err
	}
	d.clip = d.clipOf(roots)
	d.Revision++
	return d.sayDone("Copied", nil)
}

func (d *Document) clipOf(roots []int) *clipboard {
	return &clipboard{content: d.format.clip(d.records(roots)), bounds: d.boundsAt(roots), copied: framesAt(d.Controls, roots)}
}

// Cut copies the selected controls, and deletes them as DeleteControls does.
func (d *Document) Cut() error {
	roots, err := d.rootsFor(1, func(r Rights) bool { return r.Copy && r.Delete })
	if err != nil {
		return err
	}
	clip := d.clipOf(roots)
	if err := d.DeleteControls(); err != nil {
		return err
	}
	d.clip, d.Message = clip, "Cut"+strings.TrimPrefix(d.Message, "Deleted")
	return nil
}

// DeleteControls deletes the selected controls and each action in ControlUses,
// and selects the panel.
func (d *Document) DeleteControls() error {
	roots, err := d.rootsFor(1, func(r Rights) bool { return r.Delete })
	if err != nil {
		return err
	}
	text := d.saidSelected("Deleted")
	err = d.alterControls(func() (Part, []ID, changes, error) {
		undo, _ := d.format.remove(d.panel(), d.records(roots))
		return d.panel(), nil, undo, nil
	})
	d.Message = text
	return err
}

// ControlUses names each action outside the selected controls that
// DeleteControls and Cut remove with them.
func (d *Document) ControlUses() []string {
	roots := d.Roots()
	if len(roots) == 0 {
		return nil
	}
	undo, uses := d.format.remove(d.panel(), d.records(roots))
	undo.back()
	return uses
}

// CanPaste reports whether Paste has something to paste, and a panel for it.
func (d *Document) CanPaste() bool {
	return d.clip != nil && !d.Shown.IsZero() && d.ReadOnly() == ""
}

// Paste puts the copied controls in the selected frame of a Classic file, or on
// the shown panel, and selects them. It leaves out each action whose target is
// no longer in the file, and returns the number of them.
func (d *Document) Paste() (left int, err error) {
	if !d.CanPaste() {
		return 0, errors.New("copy a control first, and show a panel")
	}
	to, room := d.panel(), d.Screen.Rect
	if c := d.placed(); c != nil && c.Child != nil && c.Child.Frame != nil &&
		!slices.Contains(d.clip.copied, c.Child.Frame) && !slices.Contains(d.clip.pasted, c.Child.Frame) {
		to.Control, room = idOf(c.Child), c.Bounds
	}

	taken := map[image.Point]bool{}
	for _, c := range d.Controls {
		taken[c.Bounds.Min] = true
	}
	var by image.Point
	for slices.ContainsFunc(d.clip.bounds, func(r image.Rectangle) bool { return taken[r.Min.Add(by)] }) {
		by = by.Add(image.Pt(copyOffset, copyOffset))
	}
	all := boundsOf(d.clip.bounds).Add(by)
	by = by.Add(fit(all.Min.Sub(room.Min), all.Size(), room.Size()).Sub(all.Min)) // From the screen to the room.
	at := make([]image.Point, len(d.clip.bounds))
	for n, r := range d.clip.bounds {
		at[n] = r.Min.Add(by)
		if at[n] != limit(at[n], math.MinInt16, d.Traits().MaxPlace) {
			return 0, errors.New("the copied controls are too far apart")
		}
	}

	err = d.alterControls(func() (Part, []ID, changes, error) {
		controls, n, undo, err := d.format.paste(d.clip.content, to, at)
		left = n
		return d.panel(), controls, undo, err
	})
	if err != nil {
		return 0, err
	}
	d.clip.pasted = framesAt(d.Controls, d.SelectedControls())
	d.Message = d.saidSelected("Pasted")
	return left, nil
}

// DuplicateControls puts a copy beside each selected control, and selects the
// copies.
func (d *Document) DuplicateControls() error {
	return d.duplicate(func(roots []ID) image.Point { return beside(d.format, d.Controls, roots, d.Screen.Rect) })
}

// DuplicateInPlace puts the copies exactly on the originals. The next Drag of the
// copies is part of the same step of the history.
func (d *Document) DuplicateInPlace() error {
	old := d.history
	err := d.duplicate(func([]ID) image.Point { return image.Point{} })
	if err == nil {
		d.moving = drag{records: d.records(d.Roots()), history: old}
	}
	return err
}

func (d *Document) duplicate(by func(roots []ID) image.Point) error {
	roots, err := d.rootsFor(1, func(r Rights) bool { return r.Copy })
	if err != nil {
		return err
	}
	return d.sayDone("Duplicated", d.alterControls(func() (Part, []ID, changes, error) {
		old := d.records(roots)
		controls, undo, err := d.format.copyControls(d.panel(), old, by(old))
		return d.panel(), controls, undo, err
	}))
}

// beside returns how far copies of controls go from the originals. Each control
// has a move that keeps its copy in its container. All the copies get the
// smallest one, so that they keep their formation.
func beside(f format, placed []panel.Control, controls []ID, screen image.Rectangle) image.Point {
	smaller := func(a, b int) int {
		if max(a, -a) < max(b, -b) {
			return a
		}
		return b
	}
	var by image.Point
	for n, control := range controls {
		i := slices.IndexFunc(placed, func(c panel.Control) bool { return recordOf(c) == control })
		c, room := placed[i], screen
		for i--; i >= 0 && c.Depth > 0 && c.Child != nil; i-- { // Any other group grows with its items.
			if placed[i].Depth < c.Depth { // The nearest one is the container.
				room = placed[i].Bounds
				break
			}
		}
		at := c.Bounds.Min.Sub(room.Min)
		own := fit(at.Add(image.Pt(copyOffset, copyOffset)), c.Bounds.Size(), room.Size()).Sub(at)
		if n == 0 {
			by = own
		}
		by = image.Pt(smaller(own.X, by.X), smaller(own.Y, by.Y))
	}
	return limitShift(f, controls, by)
}
