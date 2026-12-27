package document

import (
	"strings"
	"testing"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// TestCheckRemoteLimit catches a file that passes the check, but does not fit
// the remote.
func TestCheckRemoteLimit(t *testing.T) {
	const limit = 380 * 1024
	c, err := New(0) // A TS1000.
	if err != nil {
		t.Fatal(err)
	}
	var d Document
	d.Open(c)
	encoded := func() int {
		t.Helper()
		data, err := d.Encode()
		if err != nil {
			t.Fatal(err)
		}
		return len(data)
	}

	p := d.format.(*classic).file.Header.FirstHome.FirstPanel
	var last *ccf.Icon
	for range 8 {
		last = &ccf.Icon{Type: 0x0100, Data: make([]byte, 48000)}
		b := &ccf.Button{}
		b.States[ccf.ActiveUnselected].Icon = last
		p.Children = append(p.Children, ccf.Child{Type: ccf.ChildButton, Button: b})
	}
	last.Data = make([]byte, len(last.Data)+limit-encoded())
	d.refresh()
	if size := encoded(); size != limit || d.HasProblems() {
		t.Fatalf("a file of %d bytes has the problems %v", size, d.Problems())
	}

	last.Data = append(last.Data, 0, 0)
	d.refresh()
	problems := d.Problems()
	if size := encoded(); size != limit+2 || len(problems) != 1 || problems[0].Fault ||
		!strings.Contains(problems[0].Text, "381 KiB") || !strings.Contains(problems[0].Text, "380 KiB") {
		t.Fatalf("a file of %d bytes has the problems %v", size, problems)
	}
	d.SetRemote("RU940")
	if d.HasProblems() {
		t.Errorf("an RU940 has the problems %v", d.Problems())
	}
}
