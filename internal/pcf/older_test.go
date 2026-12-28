package pcf

import (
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
