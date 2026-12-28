package desktop

import "testing"

// A paste can have CR LF line ends, and the document stores LF. The next text
// that the person types must still go to the same place.
func TestReloadKeepsCaretAfterCRLF(t *testing.T) {
	var v entry
	v.SetMultiline(true)
	v.load("one\r\ntwo\r\nthree")
	v.view.text.SetSelection(10, 12) // "th"
	v.reload("one\ntwo\nthree")
	if start, end := v.view.text.Selection(); start != 8 || end != 10 {
		t.Errorf("selection = %d to %d, want 8 to 10", start, end)
	}
}
