package document

import _ "embed"

// Prontosaurus wrote the names, the layout and the codes of the example.
//
//go:embed example.ccf
var example []byte

// Example returns the example configuration. It has no path.
func Example() (Configuration, error) { return start(example) }
