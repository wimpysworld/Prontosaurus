package document

import (
	"reflect"
	"slices"
	"testing"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

func openExample(t *testing.T) *Document {
	t.Helper()
	c, err := Load("../ccf/testdata/ru940-example.ccf")
	if err != nil {
		t.Fatal(err)
	}
	var d Document
	d.Open(c)
	return &d
}

// Reorder actions that share a target to catch reference loss. Watch DVD
// presses Power, waits 2000 ms and presses Play, and Power presses Play too.
func TestReorderActionsWithSharedTarget(t *testing.T) {
	d := openExample(t)
	watch := &d.format.(*classic).file.Header.FirstMacro.FirstPanel.Children[0].Button.Actions
	d.MoveStep(idOf(watch), 2, 0)
	d.MoveStep(idOf(watch), 1, 2)

	data, err := d.Encode()
	if err != nil {
		t.Fatal(err)
	}
	saved, err := ccf.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	tv := saved.Header.FirstDevice
	dvd := tv.Next
	power, play := tv.FirstPanel.Children[0].Button, dvd.FirstPanel.Children[0].Button
	got := saved.Header.FirstMacro.FirstPanel.Children[0].Button.Actions.Actions
	if len(got) != 3 {
		t.Fatalf("the macro has %d actions, want 3", len(got))
	}
	if a := got[0]; a.Type != ccf.ActionButtonAlias || a.Device != dvd || a.Button != play {
		t.Errorf("action 1 does not press Play: %+v", a)
	}
	if a := got[1]; a.Type != ccf.ActionDelay || a.P2 != 2000 {
		t.Errorf("action 2 does not wait 2000 ms: %+v", a)
	}
	if a := got[2]; a.Type != ccf.ActionButtonAlias || a.Device != tv || a.Button != power {
		t.Errorf("action 3 does not press Power: %+v", a)
	}
	if a := power.Actions.Actions[2]; a.Button != play {
		t.Errorf("Power does not press the same Play: %+v", a)
	}
}

// Edit lists with a jump to catch an action after the jump, which ProntoEdit
// saves before it. A file that breaks the rule keeps its order.
func TestKeepJumpLast(t *testing.T) {
	d := openExample(t)
	tv := d.format.(*classic).file.Header.FirstDevice
	wait := func(ms int) Step {
		s := NewStep(KindWait)
		s.Delay = ms
		return s
	}
	jump := NewStep(KindPanel)
	jump.Device, jump.Panel = idOf(tv), idOf(tv.FirstPanel)

	for _, c := range []struct {
		name string
		from []Step
		edit func(list ID)
		want []Step
	}{
		{"add after the jump", []Step{wait(1), jump}, func(l ID) { d.InsertStep(l, 2, wait(2)) }, []Step{wait(1), wait(2), jump}},
		{"move down past the jump", []Step{wait(1), wait(2), jump}, func(l ID) { d.MoveStep(l, 0, 2) }, []Step{wait(2), wait(1), jump}},
		{"move the jump up", []Step{wait(1), jump}, func(l ID) { d.MoveStep(l, 1, 0) }, []Step{wait(1), jump}},
		{"change into a jump", []Step{wait(1), wait(2)}, func(l ID) { d.SetStep(l, 0, jump) }, []Step{wait(2), jump}},
		{"change into a second jump", []Step{wait(1), jump}, func(l ID) { d.SetStep(l, 0, NewStep(KindBack)) }, []Step{wait(1), jump}},
		{"change in a file with another order", []Step{jump, wait(1), wait(2)}, func(l ID) { d.SetStep(l, 1, wait(3)) }, []Step{jump, wait(3), wait(2)}},
	} {
		list := &ccf.ActionList{}
		for _, s := range c.from {
			list.Actions = append(list.Actions, s.action(ccf.Action{}))
		}
		c.edit(idOf(&list))
		if got := d.Steps(idOf(&list)); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

// Reject truncated Pronto Hex to catch replacement of a working command.
func TestRejectTruncatedProntoHex(t *testing.T) {
	d := openExample(t)
	power := &d.format.(*classic).file.Header.FirstDevice.FirstPanel.Children[0].Button.Actions
	list, before, revision := *power, (*power).Actions[0], d.Revision
	hex := ccf.FormatProntoHex(before.IRCode.Data)

	if err := d.SetCommand(idOf(power), 0, d.Steps(idOf(power))[0], hex[:len(hex)-len(" 0016 0E6C")]); err == nil {
		t.Error("a command without its last burst pair was accepted")
	}
	if *power != list || !reflect.DeepEqual((*power).Actions[0], before) || ccf.FormatProntoHex(before.IRCode.Data) != hex {
		t.Error("the previous command changed")
	}
	if d.Changed || d.Revision != revision {
		t.Error("the document changed")
	}
}
