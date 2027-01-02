package pcf

import (
	"bytes"
	"image"
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestOlderKeyLink catches an element of version 3 in an edited file of version
// 001.000, and the loss of the extra element around a position.
func TestOlderKeyLink(t *testing.T) {
	f := decodeExample(t)
	text := string(f.XML)
	for name, inner := range wrappers {
		text = regexp.MustCompile(`<`+name+`>([^<]*)</`+name+`>`).ReplaceAllString(text, "<"+name+"><"+inner+">$1</"+inner+"></"+name+">")
	}
	text = strings.NewReplacer(
		"<KeyId>8</KeyId>", `<KeyRef id="8"/>`, ` Version = "3"`, "", ` xml:space="preserve"`, "", "<SystemObject></SystemObject>\n", "",
	).Replace(text)
	source, err := f.archive([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	const comment = "Type:005\nVersion:001.000\n" // It has the length of the old one.
	f = decoded(t, append(source[:len(source)-len(comment)], comment...))

	link := &f.Items[4].ActionList
	old := link.Target.Actions[0].Target
	if k := old.Key(); k == nil || k.KeyID.Value != 8 {
		t.Fatalf("the link selects the key %+v, want key 8", k)
	}
	f.SetAction(link, 0, Action{Kind: ActionKeyAlias, Device: old.Device, KeyID: Value[int]{Value: 4}})
	f.Items[1].Position.Value = Point{X: 30, Y: 90}

	saved := decoded(t, encoded(t, f))
	if k := saved.Items[4].ActionList.Target.Actions[0].Target.Key(); k == nil || k.KeyID.Value != 4 {
		t.Errorf("the saved link selects the key %+v, want key 4", k)
	}
	if saved.Comment != comment {
		t.Errorf("the archive comment is %q, want %q", saved.Comment, comment)
	}
	want := strings.Replace(text, `<KeyRef id="8"/>`, `<KeyRef id="4"/>`, 1)
	want = strings.Replace(want, "<PosXPosY>10 60</PosXPosY>", "<PosXPosY>30 90</PosXPosY>", 1)
	if got := string(saved.XML); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// TestVersion2 catches a file of version 002.000 that is refused or that changes
// in a save without an edit, and a new record in the form of another version.
func TestVersion2(t *testing.T) {
	source, err := os.ReadFile("testdata/ng-version2-example.pcf")
	if err != nil {
		t.Fatal(err)
	}
	expected, err := os.ReadFile("testdata/ng-example.expected.txt")
	if err != nil {
		t.Fatal(err)
	}
	f := decoded(t, source)
	// It has the same content, but its images have no transparency.
	want := strings.NewReplacer("80 AlphaTransparency", "ff ", "NoTransparency", "").Replace(string(expected))
	if got := dump(t, f); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if !bytes.Equal(encoded(t, f), source) {
		t.Error("the file changed before an edit")
	}
	if f.CannotAddTimer() == "" {
		t.Error("the file can get a timer, which has no form in this version")
	}

	device, _ := f.AddDevice([]byte("Lamp"))
	button, _ := f.AddItem(device.FirstPage.Target, ItemButton, []byte("On"))
	picture, err := NewBitmap(image.NewGray(image.Rect(0, 0, 4, 2)), true)
	if err != nil {
		t.Fatal(err)
	}
	f.SetImage(button, false, picture)
	code, _ := f.CopyAction(Action{Kind: ActionIRCode, Code: Value[string]{Value: "4 0 f 6c a"}}, []byte("Lamp on"))
	key := Action{Kind: ActionKeyAlias, Device: Ref[Device]{Target: device}, KeyID: Value[int]{Value: 9}}
	f.SetActions(&button.ActionList, []Ref[Action]{{Target: code}, {Target: &key}})

	xml := string(decoded(t, encoded(t, f)).XML)
	for _, form := range []string{`</Code><Label id="\d+"/>\s*</BASICIRCODE>[^B]*<KEYALIAS>\s*<ModuleRef id="10"/>\s*<KeyId>9</KeyId>`, `<Position>60 130</Position>`} {
		if !regexp.MustCompile(form).MatchString(xml) {
			t.Errorf("the saved file does not have %s:\n%s", form, xml)
		}
	}
	if other := regexp.MustCompile(`<SystemObject|Transparency|</Code><Name`).FindString(xml); other != "" {
		t.Errorf("the saved file has %q, which belongs to version 3", other)
	}
}

// TestAddDeviceOldTSU3000 catches a TSU3000 file of version 001.000 that is
// refused, and a new device with a firm key that no device of such a file has.
func TestAddDeviceOldTSU3000(t *testing.T) {
	source := encoded(t, decodeExample(t))
	const comment = "Type:003\nVersion:001.000\n" // It has the length of the old one.
	f := decoded(t, append(source[:len(source)-len(comment)], comment...))
	device, _ := f.AddDevice([]byte("Lamp"))
	for _, k := range device.Keys {
		if k.Target.KeyID.Value == 7 {
			t.Error("the new device has the key 7")
		}
	}
}
