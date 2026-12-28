package sif

import (
	"bytes"
	"testing"
)

// The pair of the program prontoir, in the text that its author published.
const publishedHex = "900A 006D 0000 0001 18E6 00FF"

var publishedCode = []byte{
	0x00, 0x0f, 0x6c, 0x05, 0x60, 0xab, 0x16, 0x15, 0x40, 0xab, 0x55, 0x3f, 0x7f, 0xf0, 0x0b,
	0x31, 0x10, 0x10, 0x10, 0x20, 0x20, 0x10, 0x10, 0x10, 0x10, 0x20, 0x20, 0x10, 0x10, 0x20,
	0x20, 0x20, 0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x20, 0x20, 0x20, 0x20, 0x20,
	0x20, 0x20, 0x20, 0x00, 0xbf, 0x49, 0xf0, 0x0a, 0xbf, 0x10, 0x04, 0xf0, 0x0d,
}

// TestPublishedPair catches a wrong unit of time and a wrong carrier.
func TestPublishedPair(t *testing.T) {
	if got, err := FromHex(publishedHex); err != nil || !bytes.Equal(got, publishedCode) {
		t.Errorf("FromHex returned % x (%v)", got, err)
	}
	if got, err := ToHex(publishedCode); err != nil || got != publishedHex {
		t.Errorf("ToHex returned %q (%v)", got, err)
	}
}

// TestCutCode catches a read past the end of a code.
func TestCutCode(t *testing.T) {
	for n := range publishedCode {
		if got, err := ToHex(publishedCode[:n:n]); err == nil {
			t.Errorf("the first %d bytes gave %q", n, got)
		}
	}
}
