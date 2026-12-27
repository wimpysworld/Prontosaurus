package ccf

// New returns a configuration with a home panel, for a grey or a colour remote.
func New(color bool) ([]byte, error) {
	text := func(s string) *String { return &String{Raw: []byte(s)} }
	f := &File{Header: Header{
		Version: text("Prontosaurus"),
		Year:    2001, Month: 1, Day: 1, // The same bytes each time.
		Capability:   ru940Capability,
		FirstHome:    &Device{Name: text("HOME"), FirstPanel: &Panel{Name: text("Home")}},
		Attributes:   4, // The remote cannot change the home panels.
		MacroPanel:   &Panel{Name: text("macro")},
		ReservedTail: make([]byte, 2),
		attrPos:      timerHeaderAttrPos,
	}}
	if color {
		f.Header.Capability = colorCapability
		f.Header.ReservedTail = make([]byte, 8)
	}
	return f.encode()
}
