package pcf

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// NameBytes returns the name of an IR code, or nil.
func (a *Action) NameBytes() []byte {
	if a.Name.Target == nil {
		return nil
	}
	return a.Name.Target.Raw.Value
}

// CodeBytes returns the bytes of an IR code. The text holds their count as a
// decimal number, and then each byte in hexadecimal.
func (a *Action) CodeBytes() ([]byte, error) {
	if a.Kept != "" {
		return nil, errors.New("Prontosaurus cannot read or write the codes of a Professional file yet") //nolint:staticcheck // It starts with a name.
	}
	fields := strings.Fields(a.Code.Value)
	if len(fields) == 0 {
		return nil, errors.New("this action has no learned code. Learn a code or enter a command")
	}
	if count, err := strconv.Atoi(fields[0]); err != nil || count != len(fields)-1 {
		return nil, fmt.Errorf("this learned code has %d bytes, and its count is %.12q. Learn the code again", len(fields)-1, fields[0])
	}
	code := make([]byte, len(fields)-1)
	for i, f := range fields[1:] {
		n, err := strconv.ParseUint(f, 16, 8)
		if err != nil {
			return nil, fmt.Errorf("byte %d of this learned code is %.12q. Learn the code again", i+1, f)
		}
		code[i] = byte(n)
	}
	return code, nil
}

// CodeText returns the text of an IR code as real files have it: one space
// between the parts, and no leading zeros.
func CodeText(code []byte) string {
	var b strings.Builder
	b.WriteString(strconv.Itoa(len(code)))
	for _, v := range code {
		fmt.Fprintf(&b, " %x", v)
	}
	return b.String()
}
