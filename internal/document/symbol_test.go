package document

import "testing"

// The window must name a key with a symbol, and must not change the label in the
// file or the accented letters of a word.
func TestSymbolNames(t *testing.T) {
	d := openExample(t)
	d.SelectControl(0)
	for stored, want := range map[string]string{
		"¥":               "Power",
		"\u00a0":          "Rewind", // White space in Unicode.
		"©Off":            "Record Off",
		"Record ©":        "Record",
		"\u0087/\u0085":   "Play / Pause",
		"Gravação Stéréo": "Gravação Stéréo",
	} {
		if err := d.RenameSelection(stored); err != nil {
			t.Fatal(err)
		}
		if got := d.Subject().Name; got != want {
			t.Errorf("the name of %q is %q, want %q", stored, got, want)
		}
		if got := d.SelectionName(); got != stored {
			t.Errorf("the file has %q, want %q", got, stored)
		}
	}
}
