package pcf

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func decodePro41(t *testing.T) *File {
	t.Helper()
	source, err := os.ReadFile("testdata/pro41-example.xcf")
	if err != nil {
		t.Fatal(err)
	}
	return decoded(t, source)
}

// TestPro41SaveLabel catches a label with a second escape, and a change of the
// version, of the script or of anything else than the label.
func TestPro41SaveLabel(t *testing.T) {
	f := decodePro41(t)
	label := &f.Items[1].Label
	if got := label.Target.Text(); got != "TV-on" {
		t.Fatalf("the label is %q, want %q", got, "TV-on")
	}
	f.SetText(label, []byte(`TV-off \x2d`))
	saved := decoded(t, encoded(t, f))
	if got, want := saved.Items[1].Label.Target.Text(), `TV-off \x2d`; got != want {
		t.Errorf("the saved label is %q, want %q", got, want)
	}
	if saved.Comment != "Type:9600\nVersion:004.001\n" {
		t.Errorf("the archive comment is %q", saved.Comment)
	}
	want := strings.Replace(string(f.XML), `<Value>TV\x2don</Value>`, `<Value>TV\x2doff \x5cx2d</Value>`, 1)
	if got := string(saved.XML); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// TestPro41KeyNotInMessage catches a file with a Wi-Fi key that opens without the
// warning, and a message that quotes the key of a good or a damaged file.
func TestPro41KeyNotInMessage(t *testing.T) {
	const element, key = "<HexKey>", "e0a1b2c3d4e5f6"
	f := decodePro41(t)
	if !f.HasPassword() {
		t.Error("the example has a key, and HasPassword is false")
	}
	for _, with := range []string{element + key, element + "&" + key, element + "<" + key, element + "<" + key + "/>", "<HexKey" + key, `<HexKey a="` + key} {
		text := strings.Replace(string(f.XML), element+key, with, 1)
		data, err := f.archive([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		messages := ""
		if damaged, err := Decode(data); err != nil {
			messages = err.Error()
		} else {
			for _, d := range damaged.Validate() {
				messages += d.String() + d.Text + d.Fix + d.Place
			}
		}
		if strings.Contains(messages, key) {
			t.Errorf("a message for a copy with a damaged key quotes the key")
		}
	}
}

// TestDatabaseCodeWithoutIRCODE catches a save that crashes when a database code is
// directly in its ACTION.
func TestDatabaseCodeWithoutIRCODE(t *testing.T) {
	f := decodePro41(t)
	text := strings.NewReplacer("<IRCODE>\n<MYDBCODE>", "<MYDBCODE>", "</MYDBCODE>\n</IRCODE>", "</MYDBCODE>").Replace(string(f.XML))
	if text == string(f.XML) {
		t.Fatal("the example has no database code")
	}
	data, err := f.archive([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(encoded(t, decoded(t, data)), data) {
		t.Error("a save without an edit changed the file")
	}
}
