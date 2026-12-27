package ccf

import (
	"bytes"
	"testing"
)

// TestRFChannelOfShortHeader catches a channel in the wrong byte of a file with
// the 76-byte header.
func TestRFChannelOfShortHeader(t *testing.T) {
	data, err := New(CapabilityColor)
	if err != nil {
		t.Fatal(err)
	}
	f, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	f.Header.attrPos = plainHeaderAttrPos
	before, err := f.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if f, err = Decode(before); err != nil {
		t.Fatal(err)
	}
	f.SetRFChannel(3)
	after, err := f.Encode()
	if err != nil {
		t.Fatal(err)
	}
	want := bytes.Clone(before)
	want[75] = 3
	if end := len(want) - crcSize; !bytes.Equal(after[:end], want[:end]) {
		t.Errorf("got the header % x, want % x", after[:76], want[:76])
	}
}
