package desktop

import (
	"cmp"
	"fmt"
	"image"

	"github.com/guigui-gui/guigui"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

// The steps that the menu of the grid offers.
var gridSteps = []int{2, 4, 5, 8, 10, 16, 20}

// viewMenu is the index of the View menu in the bar.
const viewMenu = 2

func (w *window) buildCanvas(c *guigui.Context) {
	s := &w.canvas.screen
	s.picked, s.change, s.takeBack = w.structure.tree.reveal, w.change, func() { w.edit(w.doc.CancelDrag) }
	s.menu = func(at image.Point, keyboard bool) {
		w.back = s // The commands are for the canvas from now on.
		w.ring = w.ring || keyboard
		w.menu.show(w.actions.items(c, canvasMenu), image.Rectangle{Min: at, Max: at})
	}
}

// forPart reports whether Duplicate and Delete have controls to act on, or a
// part that the person chose in the tree. The canvas acts only on controls.
func (w *window) forPart() bool {
	return len(w.doc.Roots()) > 0 || w.doc.FromTree() && w.back != &w.canvas.screen
}

// isTextKey reports whether the key of a command does something else in an entry.
func isTextKey(id commandID) bool {
	switch id {
	case cmdUndo, cmdRedo, cmdCut, cmdCopy, cmdPaste, cmdSelectAll,
		cmdAlignLeft, cmdAlignRight, cmdAlignTop, cmdAlignBottom: // These select text.
		return true
	}
	return false
}

// arrangeState is state for the commands that put controls in their places.
func (w *window) arrangeState(id commandID) commandState {
	d, m := &w.doc, &w.canvas.screen.marks
	rights, roots := d.Rights(), len(d.Roots())
	need := func(least int, may bool) commandState {
		why := "A selected control does not allow this."
		if roots < least {
			why = "Select a control."
			if least > 1 {
				why = fmt.Sprintf("Select at least %d controls.", least)
			}
		}
		return commandState{off: roots < least || !may, why: w.whyNot(why)}
	}
	mark := func(on bool) commandState { return commandState{off: !w.showsCanvas(), checked: on} }
	switch id {
	case cmdCut:
		return need(1, rights.Copy && rights.Delete)
	case cmdCopy:
		return need(1, rights.Copy)
	case cmdPaste:
		s := commandState{off: !d.CanPaste(), why: w.whyNot("Nothing to paste.")}
		if d.Shown.IsZero() {
			s.why = w.whyNot("Show a " + d.Traits().PanelWord + " first.")
		}
		return s
	case cmdSelectAll:
		return commandState{off: d.Shown.IsZero(), why: "Show a " + d.Traits().PanelWord + " first."}

	case cmdBorders:
		return mark(m.borders)
	case cmdGrid:
		return mark(m.grid)
	case cmdSnapGrid:
		return mark(m.snapsGrid)
	case cmdSnapGuides:
		return mark(m.snapsGuides)
	case cmdSnap:
		return mark(m.snapsGrid || m.snapsGuides)
	case cmdGridSize:
		return mark(false)

	case cmdAlignLeft, cmdAlignCentre, cmdAlignRight, cmdAlignTop, cmdAlignMiddle, cmdAlignBottom:
		return need(2, rights.Place)
	case cmdCentreAcross, cmdCentreDown:
		return need(1, rights.Place)
	case cmdSpaceAcross, cmdSpaceDown:
		return need(3, rights.Place)
	case cmdFront, cmdForward, cmdBackward, cmdBack:
		return need(1, rights.Order)
	}
	return commandState{off: true}
}

// arrange is run for the commands of arrangeState.
func (w *window) arrange(id commandID) {
	d, m := &w.doc, &w.canvas.screen.marks
	align := func(e document.Edge) { w.change(func() error { return d.Align(e) }) }
	centre := func(vertical bool) { w.change(func() error { return d.CentreOnPanel(vertical) }) }
	space := func(vertical bool) { w.change(func() error { return d.Space(vertical) }) }
	order := func(o document.Order) { w.change(func() error { return d.Order(o) }) }
	switch id {
	case cmdCut:
		if w.settle() { // The copy has the open entry.
			w.copiedStep = false
			w.removeControls(d.Cut)
		}
	case cmdCopy:
		w.change(func() error {
			err := d.Copy()
			if err == nil { // A copy is not an edit, so hear does not take it.
				w.message, w.copiedStep = d.Message, false
			}
			return err
		})
	case cmdPaste:
		w.change(w.paste)
	case cmdSelectAll:
		d.SelectAll()
		w.structure.tree.reveal()

	case cmdBorders:
		m.borders = !m.borders
	case cmdGrid:
		m.grid = !m.grid
	case cmdSnapGrid:
		m.snapsGrid = !m.snapsGrid
	case cmdSnapGuides:
		m.snapsGuides = !m.snapsGuides
	case cmdSnap:
		on := !m.snapsGrid && !m.snapsGuides
		m.snapsGrid, m.snapsGuides = on, on
	case cmdGridSize:
		var items []menuItem
		for _, step := range gridSteps {
			items = append(items, menuItem{
				text: fmt.Sprintf("%d pixels", step), checked: step == m.step, act: func() { m.step = step },
			})
		}
		w.menu.show(items, w.bar.places[viewMenu])

	case cmdAlignLeft:
		align(document.Left)
	case cmdAlignCentre:
		align(document.Centre)
	case cmdAlignRight:
		align(document.Right)
	case cmdAlignTop:
		align(document.Top)
	case cmdAlignMiddle:
		align(document.Middle)
	case cmdAlignBottom:
		align(document.Bottom)
	case cmdCentreAcross:
		centre(false)
	case cmdCentreDown:
		centre(true)
	case cmdSpaceAcross:
		space(false)
	case cmdSpaceDown:
		space(true)
	case cmdFront:
		order(document.Front)
	case cmdForward:
		order(document.Forward)
	case cmdBackward:
		order(document.Backward)
	case cmdBack:
		order(document.Back)
	}
}

// paste says which actions it left out: the ones of a button that is gone, and
// the ones that the panel cannot have.
func (w *window) paste() error {
	left, err := w.doc.Paste()
	if left > 0 {
		w.heard = w.doc.Edits // This text goes before the one of the document.
	}
	switch {
	case left == 1:
		w.message = "1 action was left out, because its target is not available here."
	case left > 1:
		w.message = fmt.Sprintf("%d actions were left out, because their targets are not available here.", left)
	}
	return err
}

// duplicate copies the selection beside itself.
func (w *window) duplicate() {
	w.change(func() error {
		if len(w.doc.Roots()) > 0 {
			return w.doc.DuplicateControls()
		}
		return w.doc.CopyPart(w.doc.Part(), document.Slot{})
	})
}

// removeControls deletes or cuts the selected controls. It asks first when an
// action needs one of them.
func (w *window) removeControls(remove func() error) {
	act := func() {
		w.alter(remove)
		if w.back != &w.canvas.screen {
			w.focus = &w.structure.tree // The control for this can go away.
		}
	}
	uses := w.doc.ControlUses()
	if len(uses) == 0 {
		act()
		return
	}
	kind := cmp.Or(w.doc.Traits().FrameWord, "frame")
	if !w.doc.Button().IsZero() {
		kind = "button"
	}
	name := ""
	if control := w.doc.Selected(); !control.IsZero() {
		name = w.doc.Name(control)
	}
	w.question.askRemove(len(w.doc.SelectedControls()), kind, name, uses, act)
}
