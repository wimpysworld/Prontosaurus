package archive

import (
	"strings"
	"testing"
)

// TestLongNamespace catches a small file that needs many gigabytes, because each
// element name holds a copy of its namespace.
func TestLongNamespace(t *testing.T) {
	for _, form := range []string{`<a xmlns="N"><b/></a>`, `<a xmlns:p="N"><p:b/></a>`} {
		if _, err := ParseXML([]byte(strings.Replace(form, "N", strings.Repeat("n", 1000), 1))); err == nil {
			t.Errorf("ParseXML accepted a namespace of 1000 bytes in %s", form)
		}
	}
}
