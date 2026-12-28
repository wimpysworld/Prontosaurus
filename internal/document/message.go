package document

import (
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// said returns the text of an edit for Message: a verb and what it changed.
func (d *Document) said(verb string, p Part) string { return verb + " " + d.called(p) }

// saidSelected does the same for the selection, which can be several controls.
func (d *Document) saidSelected(verb string) string {
	if n := len(d.SelectedControls()); n > 1 {
		return verb + " " + count(n, "control")
	}
	return d.said(verb, d.Part())
}

// sayDone puts the text of an edit that selects its result in Message.
func (d *Document) sayDone(verb string, err error) error {
	if err == nil {
		d.Message = d.saidSelected(verb)
	}
	return err
}

// called returns the name of a part on one line, or its kind.
func (d *Document) called(p Part) string {
	if t, ok := p.Device.record.(*ccf.Timer); ok { // Its name starts a sentence.
		return "the timer " + hours(t)
	}
	name := strings.Join(strings.Fields(d.Name(p.Record())), " ")
	switch {
	case name != "":
		return name
	case !d.format.button(p.Control).IsZero():
		return "a button"
	case !p.Control.IsZero():
		return "a control"
	case !p.Panel.IsZero():
		return "a " + d.Traits().PanelWord
	case isTimer(p.Device):
		return "a timer"
	}
	if deviceWord(p.Device) == "activity" {
		return "an activity"
	}
	return "a device"
}
