package pcf

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func decodeNEO(t *testing.T) *File {
	t.Helper()
	source, err := os.ReadFile("testdata/neo-example.ncf")
	if err != nil {
		t.Fatal(err)
	}
	return decoded(t, source)
}

// TestNEOMoveAroundUnknownAction catches a lost or changed action, and any other
// change than the new label and the new order.
func TestNEOMoveAroundUnknownAction(t *testing.T) {
	f := decodeNEO(t)
	button := f.Devices[1].FirstPage.Target.Items[1].Target
	f.SetText(&button.Label, []byte("TV"))
	actions := slices.Clone(button.ActionList.Target.Actions)
	if actions[1].Target.Kind != "" {
		t.Fatalf("action 2 has the kind %q, want an unknown one", actions[1].Target.Kind)
	}
	actions[0], actions[2] = actions[2], actions[0]
	f.SetActions(&button.ActionList, actions)
	got := string(decoded(t, encoded(t, f)).XML)

	want := string(f.XML)
	for _, change := range [][2]string{
		{"<extended_char>" + strings.Join(strings.Fields("87 97 116 99 104 32 43 32 49"), "</extended_char>\n\t\t\t\t<extended_char>") + "</extended_char>", "<chars>TV</chars>"},
		{"<action id=\"4\"/>\n\t\t\t\t<action id=\"5\"/>\n\t\t\t\t<action id=\"6\"/>", "<action id=\"6\"/>\n\t\t\t\t<action id=\"5\"/>\n\t\t\t\t<action id=\"4\"/>"},
	} {
		if strings.Count(want, change[0]) != 1 {
			t.Fatalf("the example does not have %q once", change[0])
		}
		want = strings.Replace(want, change[0], change[1], 1)
	}
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// TestNEOAddDevice catches a first module record of another type than the start
// device.
func TestNEOAddDevice(t *testing.T) {
	f := decodeNEO(t)
	f.AddDevice([]byte("Amplifier"))
	var types []string
	for _, m := range regexp.MustCompile(`<module id="\d+">\s*<type>(\w+)</type>`).FindAllSubmatch(decoded(t, encoded(t, f)).XML, -1) {
		types = append(types, string(m[1]))
	}
	if want := []string{"8004", "8008", "8008"}; !slices.Equal(types, want) {
		t.Errorf("got the module types %v, want %v", types, want)
	}
}
