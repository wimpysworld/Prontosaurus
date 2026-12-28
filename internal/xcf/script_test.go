package xcf

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

// TestScriptWithEndMark catches a script with "]]>" that saves as a file that no
// reader can open, or with another text.
func TestScriptWithEndMark(t *testing.T) {
	source := readExample(t)
	f, err := Decode(source)
	if err != nil {
		t.Fatal(err)
	}
	const text = "if (a[b[0]]>1 && c < 2) {\r\n\td = a[b[1]]>3;\n}"
	button := f.Activities[1].Pages[0].Items[1].Items[0]
	stored := string(f.XML[button.Script.Body.Offset:][:button.Script.Body.Length])
	if _, err := f.SetScript(&button.Script, text); err != nil {
		t.Fatal(err)
	}
	saved, err := f.Encode()
	if err != nil {
		t.Fatal(err)
	}
	f, err = Decode(saved)
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Activities[1].Pages[0].Items[1].Items[0].Script.Body.Value; got != text {
		t.Errorf("got %q", got)
	}
	raw := "<![CDATA[if (a[b[0]]]]><![CDATA[>1 && c < 2) {\r\n\td = a[b[1]]]]><![CDATA[>3;\n}]]>"
	want := strings.Replace(read(t, openZIP(t, source).File[0].Open), stored+"</Script>", raw+"</Script>", 1)
	if string(f.XML) != want {
		t.Error("the XML has another change than the new script")
	}
}

// TestReplaceLibrary catches a replaced library that changes or loses another part
// of the file.
func TestReplaceLibrary(t *testing.T) {
	source := readExample(t)
	f, err := Decode(source)
	if err != nil {
		t.Fatal(err)
	}
	library := []byte("/*!\r\n * @version 2.0\r\n * @title Example library\r\n * @author Prontosaurus\r\n */\r\nvar a = 1;\n")
	if _, err := f.ReplaceLibrary(f.Activities[1].Libraries[0], library); err != nil {
		t.Fatal(err)
	}
	saved, err := f.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if f, err = Decode(saved); err != nil {
		t.Fatal(err)
	}
	if m := f.Activities[1].Libraries[0].Member; m == nil || !bytes.Equal(m.Data, library) {
		t.Error("the new library does not read back")
	}
	before, after := openZIP(t, source), openZIP(t, saved)
	if after.Comment != before.Comment || len(after.File) != len(before.File) {
		t.Fatalf("got comment %q and %d members", after.Comment, len(after.File))
	}
	for n, old := range before.File {
		if old.Name == "Libraries/example.js" {
			continue
		}
		now := after.File[n]
		if !reflect.DeepEqual(now.FileHeader, old.FileHeader) || read(t, now.Open) != read(t, old.Open) {
			t.Errorf("the member %q changed", old.Name)
		}
	}
}
