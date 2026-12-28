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

// TestCopiedLibraryID catches two activities that have a library entry with the
// same id after a copy, which no real file has.
func TestCopiedLibraryID(t *testing.T) {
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
	old, got := f.Activities[1].Libraries, f.Activities[2].Libraries
	if len(old) != 1 || len(got) != 1 || old[0].ID == got[0].ID || got[0].Member != old[0].Member {
		t.Errorf("the activities have the libraries %v and %v, want two entries with their own ids and one file", old, got)
	}
}
