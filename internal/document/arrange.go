package document

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/wimpysworld/Prontosaurus/internal/panel"
)

// Edge is what Align brings together.
type Edge int

// The edges and centres of a selection.
const (
	Left Edge = iota
	Centre
	Right
	Top
	Middle
	Bottom
)

// Order is a move between the controls of one container.
type Order int

// The moves. Forward and Backward pass one control.
const (
	Front Order = iota
	Forward
	Backward
	Back
)

// apply returns the old index for each new index. The chosen ones keep their
// order among themselves.
func (o Order) apply(n int, chosen func(i int) bool) []int {
	at, picked := make([]int, n), make([]bool, n)
	for i := range at {
		at[i], picked[i] = i, chosen(i)
	}
	pass := func(i, j int) {
		if picked[at[i]] && !picked[at[j]] {
			at[i], at[j] = at[j], at[i]
		}
	}
	rank := map[bool]int{true: 1}
	switch o {
	case Forward:
		for i := n - 2; i >= 0; i-- {
			pass(i, i+1)
		}
	case Backward:
		for i := 1; i < n; i++ {
			pass(i, i-1)
		}
	case Front:
		slices.SortStableFunc(at, func(a, b int) int { return rank[picked[a]] - rank[picked[b]] })
	case Back:
		slices.SortStableFunc(at, func(a, b int) int { return rank[picked[b]] - rank[picked[a]] })
	}
	return at
}

// SelectedControls returns the indexes of the selected controls in Controls, in
// the order of choice.
func (d *Document) SelectedControls() []int {
	if d.Control < 0 {
		return nil
	}
	return append([]int{d.Control}, d.Others...)
}

// SelectControls selects controls of the shown panel, or the panel itself when
// there are none. A control that has a fixed place is never one of several.
func (d *Document) SelectControls(indexes []int) {
	if !d.Settled() {
		return
	}
	d.selectControls(indexes)
}

func (d *Document) selectControls(indexes []int) {
	var chosen []int
	for _, i := range indexes {
		if i >= 0 && i < len(d.Controls) && !slices.Contains(chosen, i) && (len(indexes) == 1 || d.placeable(i)) {
			chosen = append(chosen, i)
		}
	}
	if len(chosen) == 0 {
		d.selectControl(-1)
		return
	}
	d.selectControl(chosen[0])
	d.Others = chosen[1:]
}

func (d *Document) placeable(i int) bool {
	return d.format.rights(Part{d.Device, d.Shown, recordOf(d.Controls[i])}).Place
}

// ToggleControl adds a control to the selection, or removes it. It does nothing
// for a control that has a fixed place.
func (d *Document) ToggleControl(i int) {
	if i < 0 || i >= len(d.Controls) || !d.placeable(i) || !d.Settled() {
		return
	}
	chosen := d.SelectedControls()
	if at := slices.Index(chosen, i); at >= 0 {
		chosen = slices.Delete(chosen, at, at+1)
	} else {
		chosen = append(chosen, i)
	}
	d.selectControls(chosen)
}

// SelectAll selects the controls of the shown panel that are not in a frame.
func (d *Document) SelectAll() {
	if !d.Settled() {
		return
	}
	var all []int
	for i, c := range d.Controls {
		if c.Depth == 0 && d.placeable(i) {
			all = append(all, i)
		}
	}
	d.selectControls(all)
}

// choose adds controls to the selection by their records.
func (d *Document) choose(placed []panel.Control, controls []ID) {
	for _, control := range controls {
		i := slices.IndexFunc(placed, func(c panel.Control) bool { return recordOf(c) == control })
		switch {
		case i < 0 || slices.Contains(d.SelectedControls(), i):
		case d.Control < 0:
			d.Control = i
		default:
			d.Others = append(d.Others, i)
		}
	}
}

func (d *Document) records(indexes []int) []ID {
	ids := make([]ID, len(indexes))
	for n, i := range indexes {
		ids[n] = recordOf(d.Controls[i])
	}
	return ids
}

// Roots returns the selected controls that a command changes, in the order of
// the panel. A control in a selected frame goes with the frame, and a record in
// more than one place counts once.
func (d *Document) Roots() []int {
	chosen, inside := d.SelectedControls(), map[ID]bool{}
	var above []bool // For each frame around the control: it is chosen, or it is in one that is.
	for i, c := range d.Controls {
		above = above[:c.Depth]
		in := c.Depth > 0 && above[c.Depth-1]
		if in {
			inside[recordOf(c)] = true
		}
		above = append(above, in || slices.Contains(chosen, i))
	}
	var roots []int
	for i, c := range d.Controls {
		if id := recordOf(c); slices.Contains(chosen, i) && !inside[id] {
			inside[id] = true
			roots = append(roots, i)
		}
	}
	return roots
}

// rootsFor returns the roots for a command, or why it cannot run.
func (d *Document) rootsFor(least int, may func(Rights) bool) ([]int, error) {
	roots := d.Roots()
	switch {
	case len(roots) == 0:
		return nil, errors.New("select a control first")
	case len(roots) < least:
		return nil, fmt.Errorf("select at least %d controls. A control inside a selected one does not count", least)
	case !may(d.Rights()):
		return nil, errors.New("a selected control does not allow this")
	}
	return roots, nil
}

func mayPlace(r Rights) bool { return r.Place }

// drag is the gesture that the last step of the history belongs to.
type drag struct {
	records []ID
	by      image.Point // How far the gesture moved them.
	start   []placing   // Where they were. Nil for new copies.
	history []edit      // Before the gesture, with the steps that are undone.
}

// placing is a new stored position and size of a control.
type placing struct {
	control  ID
	at, size image.Point
}

// shifted returns the places of controls after a move.
func (d *Document) shifted(controls []ID, by image.Point) []placing {
	places := make([]placing, len(controls))
	for n, control := range controls {
		at, size := d.Bounds(control)
		places[n] = placing{control, at.Add(by), size}
	}
	return places
}

// limitShift limits a move so that both formats can store each new position. All
// the controls move by the same amount, so they keep their formation.
func limitShift(f format, controls []ID, by image.Point) image.Point {
	most := f.traits().MaxPlace
	for _, control := range controls {
		at, _ := f.bounds(control)
		by.X = max(math.MinInt16-at.X, min(by.X, most-at.X))
		by.Y = max(math.MinInt16-at.Y, min(by.Y, most-at.Y))
	}
	return by
}

// placeAll changes controls as one step of the history. It joins the last step
// when that one belongs to a gesture with the same controls.
func (d *Document) placeAll(verb string, places []placing) error {
	records, start := make([]ID, len(places)), make([]placing, len(places))
	for n, p := range places {
		at, size := d.Bounds(p.control)
		records[n], start[n] = p.control, placing{p.control, at, size}
		if p.at != limit(p.at, math.MinInt16, d.Traits().MaxPlace) || p.size != limit(p.size, 0, d.Traits().MaxSize) {
			return errors.New("a control would be too far from the screen")
		}
	}
	if slices.Equal(places, start) {
		return nil
	}
	var undo changes
	for _, p := range places {
		undo = append(undo, d.format.put(p.control, p.at, p.size)...)
	}
	if slices.Equal(d.moving.records, records) { // The last step has the first places.
		if d.moving.start == nil {
			verb = "Duplicated"
		}
		if slices.Equal(places, d.moving.start) {
			d.takeBack(d.Selection)
			return nil
		}
		d.last++
		d.history[d.done-1].number = d.last
		d.refresh()
		d.Message = d.saidSelected(verb)
		return nil
	}
	old := d.history
	d.edited(d.Selection, d.Selection, undo)
	d.Message, d.moving = d.saidSelected(verb), drag{records: records, start: start, history: old}
	return nil
}

func limit(p image.Point, least, most int) image.Point {
	return image.Pt(max(least, min(p.X, most)), max(least, min(p.Y, most)))
}

// placeOnce changes controls as a step of its own.
func (d *Document) placeOnce(verb string, places []placing) error {
	d.EndDrag()
	defer d.EndDrag()
	return d.placeAll(verb, places)
}

// MoveTo places a control in its container, as one step of the history.
func (d *Document) MoveTo(control ID, to image.Point) {
	d.EndDrag()
	d.Drag(control, to)
	d.EndDrag()
}

// EndDrag makes the next Drag or ResizeTo a new step.
func (d *Document) EndDrag() { d.moving = drag{} }

// CancelDrag takes back the present gesture, also the copies that it made.
func (d *Document) CancelDrag() {
	if len(d.moving.records) > 0 {
		d.takeBack(d.history[d.done-1].from)
	}
}

// Drag places a control in its container, and moves the rest of the selection
// with it. The calls until EndDrag are one step of the history. The position can
// be too far away to store. For a control in a selected frame, it is the place
// that the control would have if the frame stayed.
func (d *Document) Drag(control ID, to image.Point) {
	records := []ID{control}
	at, _ := d.Bounds(control)
	carried := false
	if slices.Contains(d.records(d.SelectedControls()), control) {
		records = d.records(d.Roots())
		carried = !slices.Contains(records, control)
	}
	if !slices.Equal(d.moving.records, records) {
		d.EndDrag()
	}
	before := d.moving.by
	if carried {
		at = at.Add(before)
	}
	by := limitShift(d.format, records, to.Sub(at))
	if by == (image.Point{}) || d.placeAll("Moved", d.shifted(records, by)) != nil {
		return
	}
	d.moving.by = before.Add(by)
}

// Resize changes the stored size of a control. The form limits it to MaxSize.
func (d *Document) Resize(control ID, size image.Point) {
	if d.SizeFixed(control) {
		return
	}
	at, _ := d.Bounds(control)
	_ = d.placeOnce("Resized", []placing{{control, at, limit(size, 0, d.Traits().MaxSize)}})
}

// Resizable reports whether the selection is one control whose size on the
// screen can change.
func (d *Document) Resizable() bool {
	control := d.Selected()
	return !control.IsZero() && d.Rights().Place && !d.format.imageSized(control)
}

// ResizeTo gives the selected control a place on the screen. The calls until
// EndDrag are one step of the history.
func (d *Document) ResizeTo(r image.Rectangle) error {
	if !d.Resizable() {
		return errors.New("the size of the selection cannot change")
	}
	control := []ID{d.Selected()}
	places := d.shifted(control, limitShift(d.format, control, r.Min.Sub(d.placed().Bounds.Min)))
	places[0].size = limit(r.Size(), 1, d.Traits().MaxSize)
	return d.placeAll("Resized", places)
}

// boundsOf returns the space on the screen that controls cover. Rectangle.Union
// would leave out a control without a width or a height.
func boundsOf(all []image.Rectangle) image.Rectangle {
	out := all[0]
	for _, r := range all[1:] {
		out.Min = image.Pt(min(out.Min.X, r.Min.X), min(out.Min.Y, r.Min.Y))
		out.Max = image.Pt(max(out.Max.X, r.Max.X), max(out.Max.Y, r.Max.Y))
	}
	return out
}

func (d *Document) boundsAt(indexes []int) []image.Rectangle {
	all := make([]image.Rectangle, len(indexes))
	for n, i := range indexes {
		all[n] = d.Controls[i].Bounds
	}
	return all
}

// Align brings an edge or the centre of each control to that of the selection.
func (d *Document) Align(e Edge) error {
	roots, err := d.rootsFor(2, mayPlace)
	if err != nil {
		return err
	}
	all := boundsOf(d.boundsAt(roots))
	var places []placing
	for _, i := range roots {
		r := d.Controls[i].Bounds
		var by image.Point
		switch e {
		case Left:
			by.X = all.Min.X - r.Min.X
		case Centre:
			by.X = (all.Min.X + all.Max.X - r.Min.X - r.Max.X) / 2
		case Right:
			by.X = all.Max.X - r.Max.X
		case Top:
			by.Y = all.Min.Y - r.Min.Y
		case Middle:
			by.Y = (all.Min.Y + all.Max.Y - r.Min.Y - r.Max.Y) / 2
		case Bottom:
			by.Y = all.Max.Y - r.Max.Y
		}
		places = append(places, d.shifted(d.records([]int{i}), by)...)
	}
	return d.placeOnce("Aligned", places)
}

// CentreOnPanel moves the selection as one block to the centre of the screen.
func (d *Document) CentreOnPanel(vertical bool) error {
	roots, err := d.rootsFor(1, mayPlace)
	if err != nil {
		return err
	}
	all, screen := boundsOf(d.boundsAt(roots)), d.Screen.Rect
	by := screen.Min.Add(screen.Max).Sub(all.Min).Sub(all.Max).Div(2)
	if vertical {
		by.X = 0
	} else {
		by.Y = 0
	}
	return d.placeOnce("Centred", d.shifted(d.records(roots), by))
}

// Space makes the gaps between the controls equal. The first and the last one
// stay. The first gaps get the pixels that remain, one each. A gap can be
// negative.
func (d *Document) Space(vertical bool) error {
	roots, err := d.rootsFor(3, mayPlace)
	if err != nil {
		return err
	}
	span := func(i int) (from, to int) {
		r := d.Controls[i].Bounds
		if vertical {
			return r.Min.Y, r.Max.Y
		}
		return r.Min.X, r.Max.X
	}
	slices.SortStableFunc(roots, func(a, b int) int {
		x, _ := span(a)
		y, _ := span(b)
		return cmp.Compare(x, y)
	})
	last := len(roots) - 1
	at, _ := span(roots[0])
	free, _ := span(roots[last])
	free -= at
	for _, i := range roots[:last] {
		from, to := span(i)
		free -= to - from
	}
	gap, more := free/last, free%last
	if more < 0 {
		gap, more = gap-1, more+last
	}
	var places []placing
	for n, i := range roots {
		from, to := span(i)
		by := image.Pt(at-from, 0)
		if vertical {
			by = image.Pt(0, at-from)
		}
		places = append(places, d.shifted(d.records([]int{i}), by)...)
		at += to - from + gap
		if n < more {
			at++
		}
	}
	return d.placeOnce("Spaced", places)
}

// Order moves the selection in front of the controls beside it, or behind them.
// A control never leaves its frame.
func (d *Document) Order(o Order) error {
	roots, err := d.rootsFor(1, func(r Rights) bool { return r.Order })
	if err != nil {
		return err
	}
	return d.sayDone("Reordered", d.alterControls(func() (Part, []ID, changes, error) {
		old, selected := d.records(roots), d.records(d.SelectedControls())
		controls, undo, err := d.format.order(d.panel(), old, o)
		for n, control := range selected {
			if i := slices.Index(old, control); i >= 0 {
				selected[n] = controls[i]
			}
		}
		return d.panel(), selected, undo, err
	}))
}

// panel returns the shown panel as a part.
func (d *Document) panel() Part { return Part{Device: d.Device, Panel: d.Shown} }
