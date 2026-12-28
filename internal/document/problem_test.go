package document

import (
	"testing"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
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
