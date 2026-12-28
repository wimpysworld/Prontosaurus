package document

import (
	"errors"
	"slices"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
)

// Problem is something that Validate found, in the words of the window.
type Problem struct {
	Fault                    bool
	Text, Place, Fix, Detail string
}

// Problems returns what Validate found, in the order of the file.
func (d *Document) Problems() []Problem {
	problems := make([]Problem, len(d.diagnostics))
	for i, p := range d.diagnostics {
		problems[i] = Problem{p.Severity == ccf.Fault, p.Text, p.Place, p.Fix, p.String()}
	}
	return problems
}

// HasProblems reports whether Validate found something.
func (d *Document) HasProblems() bool { return len(d.diagnostics) > 0 }

// CountProblems returns how much Validate found.
func (d *Document) CountProblems() (faults, warnings int) {
	faults = len(faultsIn(d.diagnostics))
	return faults, len(d.diagnostics) - faults
}

// ProblemsOf returns what Validate found in one control, panel or device, and
// whether a fault is there.
func (d *Document) ProblemsOf(object ID) (list string, fault bool) {
	if c, ok := object.record.(*ccf.Child); ok {
		if object = idOf(c.Button); c.Frame != nil {
			object = idOf(c.Frame)
		}
	}
	var lines []string
	for _, p := range d.diagnostics {
		if p.Object == object.record {
			if line := p.Text + " " + p.Fix; !slices.Contains(lines, line) {
				lines = append(lines, line)
			}
			fault = fault || p.Severity == ccf.Fault
		}
	}
	return strings.Join(lines, "\n"), fault
}

// SelectProblem selects the item of a problem, and reports whether it has one.
// The selection stays when an open entry of the window is not valid.
func (d *Document) SelectProblem(i int) bool {
	if i < 0 || i >= len(d.diagnostics) {
		return false
	}
	p := d.diagnostics[i]
	if _, ok := d.locate(p); !ok {
		return false
	}
	if d.Settled() { // This can make new controls, so reveal looks again.
		d.reveal(p)
	}
	return true
}

// ShowFault selects the item with the first fault that Encode found, and
// returns the message.
func (d *Document) ShowFault(err error) Message {
	var invalid *ccf.ValidationError
	if errors.As(err, &invalid) {
		d.reveal(invalid.Faults[0])
	}
	return Explain(err, true)
}

// reveal selects what a diagnostic names, if the tree has it.
func (d *Document) reveal(p ccf.Diagnostic) {
	if at, ok := d.locate(p); ok {
		d.Show(at.Device, at.Panel)
		if at.Panel.IsZero() { // The canvas still shows a panel, which is not the selection.
			d.selectList(at.List)
		} else {
			d.selectControl(at.Control)
		}
		d.Step = at.Step
	}
}

// locate returns the selection of the device, key, panel or control that a
// diagnostic names, with its action.
func (d *Document) locate(p ccf.Diagnostic) (Selection, bool) {
	at, ok := d.locateObject(p.Object)
	if !ok {
		return d.locateObject(p.Within)
	}
	if p.Key > 0 {
		at.List = p.Key
	}
	at.Step = max(0, p.Action-1)
	if _, ok := p.Object.(*ccf.Timer); ok { // Its second action is the one at the end.
		at.List, at.Step = at.Step, 0
	}
	return at, true
}

func (d *Document) locateObject(object any) (Selection, bool) {
	if object == nil { // The macro editor has no device, which is nil too.
		return Selection{}, false
	}
	for _, r := range d.Rows {
		at := Selection{Device: r.Device, Panel: r.Panel, Control: -1}
		if r.Panel.IsZero() {
			if at.List = d.format.keyList(r.Device, object); at.List > 0 || object == r.Device.record {
				return at, true
			}
			continue
		}
		if object == r.Panel.record {
			return at, true
		}
		at.Control = slices.IndexFunc(d.format.place(r.Panel), func(c panel.Control) bool {
			return c.Child != nil && object == c.Child.Frame || object == d.format.button(recordOf(c)).record || object == recordOf(c).record
		})
		if at.Control >= 0 {
			return at, true
		}
	}
	return Selection{}, false
}
