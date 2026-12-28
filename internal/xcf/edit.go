package xcf

import (
	"bytes"
	"slices"

	"github.com/wimpysworld/Prontosaurus/internal/archive"
)

// ReadOnly says why Encode cannot write an edit of this file. It returns an
// empty string for a file that can change.
func (f *File) ReadOnly() string {
	// This also finds data that is outside the members.
	if same, err := archive.Replace(f.Archive, nil, nil, nil); err != nil || !bytes.Equal(same, f.Archive) {
		return "its archive has a form that Prontosaurus cannot write without a loss"
	}
	return ""
}

// HasPassword reports whether the file holds a Wi-Fi key or password. The package
// must not return the value.
func (f *File) HasPassword() bool { return hasPassword(f.Root) }

func hasPassword(e *Element) bool {
	if (e.Name == "PassKey" || e.Name == "PassPhrase") && e.Content.Length > 0 {
		return true
	}
	return slices.ContainsFunc(e.Children, hasPassword)
}
