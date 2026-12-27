package document

import "testing"

// Change a line of a script with mixed line ends to catch a silent change to the
// other lines, and an edit from a text without a change.
func TestSetScriptKeepsLineEnds(t *testing.T) {
	c, err := Load("../xcf/testdata/xcf-example.xcf")
	if err != nil {
		t.Fatal(err)
	}
	var d Document
	d.Open(c)
	page := d.format.(*professional).file.Activities[1].Pages[0]
	button := page.Items[1].Items[0]
	d.Selection = d.find(Part{idOf(c.format.(*professional).file.Activities[1]), idOf(page), idOf(button)})
	d.placeShown()

	const shown = "// Prontosaurus wrote this example.\nvar order = [0, 2];\n\tvar more = order[order[0]]>1;\n"
	s, ok := d.Script()
	if !ok || s.Text != shown || s.LineEnds != "Mixed" || s.Reason != "" {
		t.Fatalf("got %+v, %t", s, ok)
	}
	if err := d.SetScript(shown); err != nil || d.Changed || d.CanUndo() {
		t.Errorf("the same text made an edit: %v", err)
	}
	const changed = "// Prontosaurus wrote this example.\nvar order = [3];\n\tvar more = order[order[0]]>1;\n"
	if err := d.SetScript(changed); err != nil {
		t.Fatal(err)
	}
	const want = "// Prontosaurus wrote this example.\nvar order = [3];\r\n\tvar more = order[order[0]]>1;\n"
	if got := button.Script.Body.Value; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
