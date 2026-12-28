package document

import (
	"slices"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// Kind is what an action does. It is -1 for an action that cannot change here.
type Kind int

// The actions that the editor can make. The others stay in a list as they are.
const (
	KindIRCode Kind = iota
	KindWait
	KindButton
	KindKey
	KindDevice
	KindPanel
	KindForward
	KindBack
	KindDown
	KindUp
	KindFunction // A function of a device of a Professional file.
	KindHome     // The home activity of a Professional file.
)

// Step is an action of any format as the form shows it. The targets can be
// zero.
type Step struct {
	Kind                  Kind
	Device, Panel, Button ID // KindFunction has a device, and the jumps of a Professional file an activity.
	Function              ID
	Key                   int // The number that the action uses for the key, or -1.
	Delay                 int
	code                  *ccf.IRCode // Not nil for KindIRCode, but nil when page has the code.
	// page is a copy of an IR code or a database code of a Pronto NG file, and name
	// is its name as stored. An edit can change the record in its place.
	page pcf.Action
	name string
}

// NewStep returns an action without its target. An action without a command
// gets an empty one, which can hold a name.
func NewStep(kind Kind) Step {
	s := Step{Kind: kind, Key: -1, Delay: 100}
	if kind == KindIRCode {
		s.code = &ccf.IRCode{}
	}
	return s
}

// HasCode reports whether the action has a command to send.
func (s Step) HasCode() bool {
	return s.page.Code.Value != "" || s.code != nil && s.code.Data != nil
}

// CodeName returns the name of the IR code.
func (s Step) CodeName() string {
	if s.page.Kind != "" {
		return pageName([]byte(s.name))
	}
	return textOf(s.code.Name)
}

// CodeHex returns the IR code in Pronto Hex. It is empty for a code of a Pronto NG
// file with a CodeLock.
func (s Step) CodeHex() string {
	if s.page.Kind != "" {
		hex, _ := s.learnedHex()
		return hex
	}
	return ccf.FormatProntoHex(s.code.Data)
}

// WithCodeName returns the action with another name for its IR code. It gets
// its own code, because other actions can use the old one.
func (s Step) WithCodeName(name string) (Step, error) {
	raw, err := newString(name)
	if err != nil {
		return s, err
	}
	if s.page.Kind != "" {
		if name != s.CodeName() {
			s.name = string(pageText(name))
		}
		return s, nil
	}
	s.code = &ccf.IRCode{Name: raw, Prefix: s.code.Prefix, Data: s.code.Data}
	return s, nil
}

func moved[T any](steps []T, from, to int) []T {
	a := steps[from]
	return slices.Insert(slices.Delete(slices.Clone(steps), from, from+1), to, a)
}
