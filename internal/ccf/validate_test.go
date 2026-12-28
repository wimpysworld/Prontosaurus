package ccf

import (
	"errors"
	"runtime"
	"strings"
	"testing"
)

func decodeExample(t *testing.T) *File {
	t.Helper()
	f, err := Decode(readTestdata(t, "ru940-example.ccf"))
	if err != nil {
		t.Fatal(err)
	}
	if diagnostics := f.Validate(); len(diagnostics) != 0 {
		t.Fatalf("the valid example has diagnostics: %v", diagnostics)
	}
	return f
}

// wantFault checks that one fault names the control and prevents the encoding.
func wantFault(t *testing.T, f *File, object any, path, message string) {
	t.Helper()
	_, err := f.Encode()
	var invalid *ValidationError
	if !errors.As(err, &invalid) || len(invalid.Faults) != 1 {
		t.Fatalf("got %v, want one fault", err)
	}
	fault := invalid.Faults[0]
	if fault.Object != object || fault.Path != path || !strings.Contains(fault.Message, message) {
		t.Errorf("got %#v", fault)
	}
}

// TestValidateDanglingAlias catches a save with an alias of a removed button.
func TestValidateDanglingAlias(t *testing.T) {
	f := decodeExample(t)
	dvd := f.Header.FirstDevice.Next
	dvd.FirstPanel.Children = nil
	// Only the macro then needs the button, so the TV alias goes first.
	power := f.Header.FirstDevice.FirstPanel.Children[0].Button
	power.Actions.Actions = power.Actions.Actions[:2]

	macro := f.Header.FirstMacro.FirstPanel.Children[0].Button
	wantFault(t, f, macro, `macro group "Macros" > panel "Evening" > button "Watch DVD"`,
		"Action 3 points to a button that does not exist.")
}

// TestValidateOversizedResult catches a file that an RU940 cannot hold, when
// each image is within its own limit.
func TestValidateOversizedResult(t *testing.T) {
	f := decodeExample(t)
	panel := f.Header.FirstHome.FirstPanel
	for range 6 {
		b := &Button{}
		for i := range b.States {
			b.States[i].Icon = &Icon{Type: iconFourLevels, Data: make([]byte, 60000)}
		}
		panel.Children = append(panel.Children, Child{Type: ChildButton, Button: b})
	}
	wantFault(t, f, nil, "file", "an RU940 holds 1437696")
}

// TestDeepFrames catches a small file that needs gigabytes, because each frame has
// a copy of the path of its parent.
func TestDeepFrames(t *testing.T) {
	f := decodeExample(t)
	name := &String{Raw: []byte(strings.Repeat("x", maxCount))}
	panel := f.Header.FirstHome.FirstPanel
	for range 1000 {
		panel.Children = []Child{{Type: ChildFrame, Frame: &Frame{Name: name, Children: panel.Children}}}
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	f.Validate()
	runtime.ReadMemStats(&after)
	if size := (after.TotalAlloc - before.TotalAlloc) >> 20; size > 32 {
		t.Errorf("a check of 1000 frames needs %d MiB", size)
	}
}
