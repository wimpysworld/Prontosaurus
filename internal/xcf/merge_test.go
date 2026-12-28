package xcf

import (
	"bytes"
	"testing"
)

// TestMergeActivities catches a merged action or image that points to another
// record of the open file. The ids of the example have other meanings there. It also
// catches a function id that two devices use, because the vendor editors then drop
// one of the functions.
func TestMergeActivities(t *testing.T) {
	open := func(data []byte, err error) *File {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		f, err := Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	source := open(readExample(t), nil)
	watch := source.Activities[1]
	listen, _ := source.AddActivity("Listen")
	jump, err := source.NewAction(watch, nil, Action{Kind: ActionJump, Jump: JumpActivity, Activity: Ref[Activity]{Target: listen}})
	if err != nil {
		t.Fatal(err)
	}
	source.SetActions(watch, append(watch.Actions, jump))
	source = open(source.Encode())
	watch = source.Activities[1]

	f := open(New("9600"))
	added, _, err := f.MergeActivities(source, []*Activity{watch})
	if err != nil {
		t.Fatal(err)
	}
	if len(added.Left) != 1 || added.Left[0].Action != watch.Actions[1] {
		t.Errorf("%d parts stay behind, want only the jump to the other activity", len(added.Left))
	}
	f = open(f.Encode())
	users := map[string]*Device{}
	for _, d := range f.Devices { // The open file had no device.
		for _, u := range d.Functions {
			if users[u.ID] != nil {
				t.Errorf("two devices have a function with the id %s", u.ID)
			}
			users[u.ID] = d
		}
	}
	got := f.Activities[len(f.Activities)-1]
	if len(got.Actions) != 1 || got.Actions[0].Function.Target == nil || got.Actions[0].Function.Target.Name.Value != "Lamp on" ||
		got.Actions[0].Device.Target.Extender.Target == nil {
		t.Error("the action at the start does not have its function, or the device lost its extender")
	}
	old, power := watch.Pages[0].Items[1].Items[0], got.Pages[0].Items[1].Items[0]
	if power.Actions[0].Function.Target == nil || power.Actions[0].Function.Target.Code.Value != old.Actions[0].Function.Target.Code.Value {
		t.Error("the button sends another function")
	}
	if power.Actions[1].Page.Target != got.Pages[1] {
		t.Error("the jump does not go to the page of the copy")
	}
	channel := got.Pages[1].Items[0].Actions[0]
	if channel.Device.Target != power.Actions[0].Device.Target || channel.Start.Function.Target != power.Actions[0].Function.Target {
		t.Error("the channel macro uses another device")
	}
	for _, pair := range [][2]Ref[Image]{{old.Images[0], power.Images[0]}, {old.Pressed, power.Pressed}} {
		if to := pair[1].Target; to == nil || !bytes.Equal(to.Member.Data, pair[0].Target.Member.Data) {
			t.Error("the button has another image")
		}
	}
}
