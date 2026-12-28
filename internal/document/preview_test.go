package document

import (
	"testing"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// Press one of two buttons that link to each other to catch an endless loop.
func TestPressStopsLoop(t *testing.T) {
	d := openExample(t)
	tv := d.format.(*classic).file.Header.FirstDevice
	power, play := tv.FirstPanel.Children[0].Button, tv.Next.FirstPanel.Children[0].Button
	link := func(device *ccf.Device, to *ccf.Button) *ccf.ActionList {
		return &ccf.ActionList{Actions: []ccf.Action{{Type: ccf.ActionButtonAlias, Device: device, Button: to}}}
	}
	power.Actions, play.Actions = link(tv.Next, play), link(tv, power)

	steps := d.Press(idOf(power), 0).Steps
	if last := steps[len(steps)-1]; last.Mark != MarkStop || last.Text.Verb != "Stopped: the macro calls itself." {
		t.Errorf("the last step is %+v", last)
	}
}
