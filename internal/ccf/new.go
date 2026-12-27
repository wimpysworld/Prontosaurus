package ccf

// New returns a configuration with a home panel, for the remotes with
// this capability.
func New(capability uint32) ([]byte, error) {
	text := func(s string) *String { return &String{Raw: []byte(s)} }
	f := &File{Header: Header{
		Version: text("Prontosaurus"),
		Year:    2001, Month: 1, Day: 1, // The same bytes each time.
		Capability:   capability,
		FirstHome:    &Device{Name: text("HOME"), FirstPanel: &Panel{Name: text("Home")}},
		Attributes:   4, // The remote cannot change the home panels.
		MacroPanel:   &Panel{Name: text("macro")},
		ReservedTail: make([]byte, 2),
		attrPos:      timerHeaderAttrPos,
	}}
	if f.HasColor() {
		f.Header.ReservedTail = make([]byte, 8)
	}
	return f.encode()
}
