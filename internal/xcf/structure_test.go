package xcf

import (
	"slices"
	"testing"
)

// TestAddActivity catches a file that does not reopen after new records, and an
// edit that loses or changes another record.
func TestAddActivity(t *testing.T) {
	source := readExample(t)
	f, err := Decode(source)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := f.AddActivity("Listen")
	p, _ := f.AddPage(a, "Radio")
	b, _ := f.AddItem(p, ItemButton, "On & off")
	step, err := f.NewAction(b, nil, Action{Kind: ActionJump, Jump: JumpPage, Activity: Ref[Activity]{Target: a}, Page: Ref[Page]{Target: a.Pages[0]}})
	if err != nil {
		t.Fatal(err)
	}
	f.SetActions(b, []*Action{step})
	saved, err := f.Encode()
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := Decode(saved)
	if err != nil {
		t.Fatal(err)
	}

	all := reopened.Activities
	if len(all) != 3 || all[2].Name.Value != "Listen" || len(all[2].Pages) != 2 {
		t.Fatalf("got %d activities", len(all))
	}
	page := all[2].Pages[1]
	if len(page.Items) != 1 || page.Items[0].Label.Text.Value != "On & off" ||
		len(page.Items[0].Actions) != 1 || page.Items[0].Actions[0].Page.Target != all[2].Pages[0] {
		t.Errorf("the new page %q does not have the new button", page.Name.Value)
	}
	reopened.Activities = slices.Clone(all[:2])
	old, err := Decode(source)
	if err != nil {
		t.Fatal(err)
	}
	if dump(reopened) != dump(old) {
		t.Error("the edit changed another record")
	}
	before, after := openZIP(t, source), openZIP(t, saved)
	for n, m := range before.File {
		if m.Name != "ConfigEdit.xml" && read(t, m.Open) != read(t, after.File[n].Open) {
			t.Errorf("the member %q changed", m.Name)
		}
	}
}

// TestCopiedIDs catches an activity and its copy that use the same id for a library
// entry or an action. No real file does this.
func TestCopiedIDs(t *testing.T) {
	f, err := Decode(readExample(t))
	if err != nil {
		t.Fatal(err)
	}
	f.CopyActivity(f.Activities[1])
	data, err := f.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if f, err = Decode(data); err != nil {
		t.Fatal(err)
	}
	users := map[string]*Activity{}
	var visit func(a *Activity, parent *Element)
	visit = func(a *Activity, parent *Element) {
		for _, e := range parent.Children {
			kind := "action"
			switch parent.Name {
			case "Includes":
				kind = "library"
				fallthrough
			case "ActionList", "Start", "End", ActionChannelMacro:
				if id := e.Attr("Id"); id != "" {
					if by := users[kind+id]; by != nil && by != a {
						t.Errorf("two activities have the %s %s %s", kind, e.Name, id)
					}
					users[kind+id] = a
				}
			}
			visit(a, e)
		}
	}
	for _, a := range f.Activities {
		visit(a, a.Element)
	}
}

// TestSwitchFirmKey catches a switch that removes the own actions of a firm key,
// because the vendor editors then drop the firm key.
func TestSwitchFirmKey(t *testing.T) {
	f, err := Decode(readExample(t))
	if err != nil {
		t.Fatal(err)
	}
	keys := f.Activities[1].Keys
	at := slices.IndexFunc(keys, func(k *Key) bool { return k.Kind == KeyFirm })
	if k := keys[at-1]; k.Kind != KeyHard || k.KeyID.Value != keys[at].KeyID.Value || f.CannotSwitch(k) == "" {
		t.Error("the hard key record of the firm key can use the actions of the system activity")
	}
}
