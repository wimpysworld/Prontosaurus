package document

// changes undo one edit. Each call of a change swaps a record with the content
// that it kept, so the same changes redo the edit.
type changes []func()

// keep returns a change that puts back the present content of a record. Call it
// before the edit. A nil record needs no change.
func keep[T any](p *T) func() {
	if p == nil {
		return func() {}
	}
	old := *p
	return func() { *p, old = old, *p }
}

// back undoes the changes. Each one then meets the state in which it was made.
func (c changes) back() {
	for i := len(c) - 1; i >= 0; i-- {
		c[i]()
	}
}

// edit is one step of the history.
type edit struct {
	undo     changes
	from, to Selection // Before and after the edit.
	number   uint64    // The value of Edits after it.
}

// edited adds a step to the history. The steps that are undone go away.
func (d *Document) edited(from, to Selection, undo changes) {
	d.last++
	d.history = append(d.history[:d.done:d.done], edit{undo, from, to, d.last})
	d.done++
	d.moving, d.waits = drag{}, false
	d.refresh()
}

// refresh brings up to date what follows from the configuration.
func (d *Document) refresh() {
	d.Edits = 0
	if d.done > 0 {
		d.Edits = d.history[d.done-1].number
	}
	d.Changed = d.Edits != d.saved
	d.diagnostics = d.withSize(d.format.validate())
	d.Rows = d.format.rows()
	d.placeShown()
	d.draw()
}

// takeBack removes the step of a gesture, and brings back the steps that were
// undone before it.
func (d *Document) takeBack(to Selection) {
	d.done--
	d.history[d.done].undo.back()
	d.history = d.moving.history
	d.Selection, d.moving, d.Message = to, drag{}, ""
	d.refresh()
}

// CanUndo reports whether the history has an edit to undo.
func (d *Document) CanUndo() bool { return d.done > 0 }

// CanRedo reports whether the last undo can go back.
func (d *Document) CanRedo() bool { return d.done < len(d.history) }

// Undo takes back the last edit and selects what it changed.
func (d *Document) Undo() {
	if !d.CanUndo() {
		return
	}
	d.done--
	e := d.history[d.done]
	e.undo.back()
	d.Selection, d.moving, d.waits = e.from, drag{}, false
	d.refresh()
	d.Message = "Undid the last change"
}

// Redo makes the edit of the last undo again.
func (d *Document) Redo() {
	if !d.CanRedo() {
		return
	}
	e := d.history[d.done]
	d.done++
	for _, change := range e.undo {
		change()
	}
	d.Selection, d.moving, d.waits = e.to, drag{}, false
	d.refresh()
	d.Message = "Made the change again"
}
