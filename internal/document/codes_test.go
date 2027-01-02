package document

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wimpysworld/Prontosaurus/internal/pcf"
	"github.com/wimpysworld/Prontosaurus/internal/sif"
)

// Import a list with a damaged third line to catch a partial import.
func TestRefuseDamagedCodeList(t *testing.T) {
	d := openExample(t)
	original, err := d.Encode()
	if err != nil {
		t.Fatal(err)
	}
	const good = "0000 006D 0001 0000 0010 0020\n"
	path := filepath.Join(t.TempDir(), "codes.csv")
	if err := os.WriteFile(path, []byte("One,"+good+"Two,"+good+"Three,0000 006D 0001 0000 0010\nFour,"+good), 0o600); err != nil {
		t.Fatal(err)
	}

	devices, _ := d.Devices()
	use, err := d.ImportCodes(devices[1])(path)
	if err == nil {
		_, err = use()
	}
	if err == nil || !strings.HasPrefix(err.Error(), "line 3: ") {
		t.Errorf("the error is %v, and it must name line 3", err)
	}
	if after, err := d.Encode(); err != nil || !bytes.Equal(after, original) {
		t.Errorf("the file changed (%v)", err)
	}
	if d.CanUndo() || d.Changed {
		t.Error("the history has a step")
	}
}

// Share one long list between the buttons of a page to catch a list of codes that
// does not stop at its limit inside the page.
func TestSharedList(t *testing.T) {
	c, err := Load("../pcf/testdata/ng-example.pcf")
	if err != nil {
		t.Fatal(err)
	}
	list := &pcf.ActionList{Actions: make([]pcf.Ref[pcf.Action], maxExamined/4)}
	for i := range list.Actions {
		list.Actions[i].Target = &pcf.Action{Kind: pcf.ActionIRCode}
	}
	page := c.format.(*ng).file.Pages[0]
	page.Items = nil
	for range 20 {
		button := &pcf.Item{Kind: pcf.ItemButton, ActionList: pageList{Target: list}}
		page.Items = append(page.Items, pcf.Ref[pcf.Item]{Target: button})
	}
	var d Document
	d.Open(c)
	codes, all := d.codesIn(d.Rows)
	if most := maxExamined + len(list.Actions); len(codes) > most || all {
		t.Errorf("got %d codes, want at most %d, and all is %t", len(codes), most, all)
	}
}

// Use one action twice to catch a list of codes that keeps a copy of the signal
// for each use.
func TestSharedCode(t *testing.T) {
	c, err := Load("../pcf/testdata/ng-example.pcf")
	if err != nil {
		t.Fatal(err)
	}
	data, err := sif.FromHex("0000 006D 0001 0000 0010 0020")
	if err != nil {
		t.Fatal(err)
	}
	action := pcf.Ref[pcf.Action]{Target: &pcf.Action{Kind: pcf.ActionIRCode, Code: pcf.Value[string]{Value: pcf.CodeText(data)}}}
	list := &pcf.ActionList{Actions: []pcf.Ref[pcf.Action]{action, action}}
	button := &pcf.Item{Kind: pcf.ItemButton, ActionList: pageList{Target: list}}
	page := c.format.(*ng).file.Pages[0]
	page.Items = []pcf.Ref[pcf.Item]{{Target: button}}
	var d Document
	d.Open(c)
	var signals []Signal
	for _, code := range d.Codes() {
		if code.at.Panel == idOf(page) {
			signals = append(signals, code.Signal)
		}
	}
	if len(signals) != 2 || len(signals[0].Once) != 2 || len(signals[1].Once) != 2 {
		t.Fatalf("the signals are %v, want two with one pulse", signals)
	}
	if &signals[0].Once[0] != &signals[1].Once[0] {
		t.Error("the two uses of one action have their own copy of the signal")
	}
}

// Learn a code that alternates between two signals. Its Pronto Hex has only one of
// them, so a file that holds it would send a wrong code.
func TestLearnToggleCode(t *testing.T) {
	code, err := sif.FromHex("5000 0000 0000 0001 0005 0010")
	if err != nil {
		t.Fatal(err)
	}
	code[4]++ // With another carrier, it has no short form.
	c, err := Load("../pcf/testdata/ng-example.pcf")
	if err != nil {
		t.Fatal(err)
	}
	var d Document
	d.Open(c)
	s, err := d.WithLearned(NewStep(KindIRCode), code)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.page.CodeBytes(); err != nil || !bytes.Equal(got, code) {
		t.Errorf("the Pronto NG file gets % x (%v), not % x", got, err, code)
	}
	if s, err := openExample(t).WithLearned(NewStep(KindIRCode), code); !errors.Is(err, sif.ErrToggle) || s.HasCode() {
		t.Errorf("the Classic file gives the error %v", err)
	}
}
