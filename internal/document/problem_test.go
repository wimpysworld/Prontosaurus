package document

import (
	"testing"
	"time"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// A problem of a device selected the first panel of the device, so the form and
// the actions were of another item.
func TestSelectProblemOfDevice(t *testing.T) {
	c, err := Load("../ccf/testdata/ru940-example.ccf")
	if err != nil {
		t.Fatal(err)
	}
	var d Document
	d.Open(c)
	devices, _ := d.Devices()
	device := devices[1]
	d.diagnostics = []ccf.Diagnostic{{Object: device.record, Key: 2}}
	if !d.SelectProblem(0) || d.Device != device || !d.Panel.IsZero() || d.List != 2 {
		t.Errorf("the selection is %+v, want the key 2 of the device", d.Selection)
	}
}

// A problem at the end of a timer selected the actions at the start, so its
// advice was about a good action.
func TestSelectProblemOfTimerEnd(t *testing.T) {
	c, err := Load("../pcf/testdata/ng-example.pcf")
	if err != nil {
		t.Fatal(err)
	}
	var d Document
	d.Open(c)
	if err := d.AddTimer(time.Date(2026, time.December, 28, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	file := d.format.(*ng).file
	file.Timers[0].Stop = pcf.Ref[pcf.ActionList]{ID: 99999, Element: &pcf.Element{}}
	d.diagnostics = file.Validate()
	if len(d.diagnostics) != 1 || !d.SelectProblem(0) || d.Device != idOf(file.Timers[0]) || d.List != 1 {
		t.Errorf("the selection of %+v is %+v, want the end of the timer", d.diagnostics, d.Selection)
	}
}
