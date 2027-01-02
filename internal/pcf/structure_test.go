package pcf

import (
	"bytes"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func decodeExample(t *testing.T) *File {
	t.Helper()
	source, err := os.ReadFile("testdata/ng-example.pcf")
	if err != nil {
		t.Fatal(err)
	}
	return decoded(t, source)
}

func decoded(t *testing.T, data []byte) *File {
	t.Helper()
	f, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func encoded(t *testing.T, f *File) []byte {
	t.Helper()
	data, err := f.Encode()
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestDeletePageInUse catches a reference to a deleted record, a use that the
// list of uses leaves out, and an undo that does not restore every link.
func TestDeletePageInUse(t *testing.T) {
	f := decodeExample(t)
	page, device := f.Pages[1], f.Devices[3]

	var uses []string
	for _, u := range f.Uses(page) {
		uses = append(uses, u.Path+": "+u.Message)
	}
	button, key := `device "TV" > page "Main" > button "Watch\r\nDVD": `, `device "TV" > firm key "Menu": `
	want := []string{key + "Action 3 uses it.", key + "Action 4 uses it.", button + "Action 3 uses it.", button + "Action 4 uses it."}
	if !slices.Equal(uses, want) {
		t.Errorf("got the uses %q, want %q", uses, want)
	}

	for name, remove := range map[string]func() []func(){
		"page":   func() []func() { return f.DeletePage(device, page) },
		"device": func() []func() { return f.DeleteDevice(device) },
	} {
		undo := remove()
		saved := decoded(t, encoded(t, f))
		if faults := saved.Validate(); len(faults) > 0 {
			t.Errorf("%s: got the diagnostics %v", name, faults)
		}
		for _, gone := range []string{`<PageRef id="5"/>`, `<ITEM id="24">`} {
			if strings.Contains(string(saved.XML), gone) {
				t.Errorf("%s: the XML still has %s", name, gone)
			}
		}
		if list := "<ACTIONLIST id=\"2\">\n<Action id=\"2\"/>\n<Action id=\"3\"/>\n</ACTIONLIST>"; !strings.Contains(string(saved.XML), list) {
			t.Errorf("%s: the XML does not have %s", name, list)
		}
		for _, u := range slices.Backward(undo) {
			u()
		}
		if !bytes.Equal(encoded(t, f), f.Archive) {
			t.Errorf("%s: the undo does not restore the file", name)
		}
	}
}

// TestAddToGaps catches a new record with the id of another one, and a change
// outside the new records and the references to them.
func TestAddToGaps(t *testing.T) {
	f := decodeExample(t)
	d, _ := f.AddDevice([]byte("Amplifier"))
	f.AddItem(d.FirstPage.Target, ItemButton, []byte("Loud"))
	f.CopyItem(f.Pages[0], f.Items[3])
	saved := decoded(t, encoded(t, f))

	var ids []int
	for _, i := range saved.Items {
		ids = append(ids, i.ID)
	}
	if want := []int{18, 20, 21, 22, 24, 25, 26}; !slices.Equal(ids, want) {
		t.Errorf("got the item ids %v, want %v", ids, want)
	}

	original, rest := string(f.XML), string(saved.XML)
	for _, kind := range []string{"MODULEEXTDATA", "ACTION", "ACTIONLIST", "STRING", "ITEM", "KEY", "PAGE", "MODULE"} {
		record := regexp.MustCompile(`(?s)(<` + kind + ` id="\d+">).*?</` + kind + ">\n")
		rest = record.ReplaceAllStringFunc(rest, func(r string) string {
			if strings.Contains(original, record.FindStringSubmatch(r)[1]) {
				return r
			}
			return ""
		})
	}
	for _, link := range []string{"\n<Next id=\"10\"/>", "\n<Item id=\"26\"/>"} {
		if strings.Count(rest, link) != 1 {
			t.Errorf("the XML does not have %q once", link)
		}
		rest = strings.Replace(rest, link, "", 1)
	}
	if rest != original {
		t.Errorf("got:\n%s\nwant:\n%s", rest, original)
	}
}

// TestSharedPageChain catches a step that follows one long chain of pages again
// for each device. That takes a time that grows with the square of the file size.
func TestSharedPageChain(t *testing.T) {
	const count, times = 20_000, 8
	names := []string{"Decode", "Validate", "CannotDelete"}
	for _, test := range []struct{ version, page, module, end string }{
		{"Type:007\nVersion:003.001\n", `<PAGE id="%d"><Next id="%d"/></PAGE>`, `<MODULE id="%d"><FirstPage id="1"/></MODULE>`, "<Roots><ROOT><UserCF/></ROOT></Roots>"},
		{"Type:000\nVersion:001.000\n", `<page id="%d"><next id="%d"/></page>`, `<module id="%d"><firstpage id="1"/></module>`, "<CFRoots><cfroot/></CFRoots>"},
	} {
		measure := func(count int) (took [3]time.Duration) {
			var text strings.Builder
			text.WriteString("<ConfigurationFile><Pages>")
			for id := range count {
				fmt.Fprintf(&text, test.page, id+1, id+2)
			}
			fmt.Fprintf(&text, test.page+"</Pages><Modules>", count+1, 0)
			for id := range count {
				fmt.Fprintf(&text, test.module, id+1)
			}
			data := xmlArchive(t, test.version, []byte(text.String()+"</Modules>"+test.end+"</ConfigurationFile>"))

			var f *File
			for n, run := range []func(){
				func() { f = decoded(t, data) },
				func() { f.Validate() },
				func() { f.CannotDelete(f.Pages[count]) },
			} {
				start := time.Now()
				run()
				took[n] = time.Since(start)
			}
			if n := len(f.Devices[count-1].PageChain()); n != count+1 {
				t.Errorf("%q: got a chain of %d pages, want %d", test.version, n, count+1)
			}
			return took
		}
		// A slow computer needs more time for both files. A busy one can stop during
		// one measurement, so measure again after a slow step, three times at most.
		slow := []string{}
		for try := 0; try == 0 || len(slow) > 0 && try < 3; try++ {
			slow = slow[:0]
			small, large := measure(count/times), measure(count)
			for n, took := range large {
				if took > time.Second && took > 4*times*small[n] {
					slow = append(slow, fmt.Sprintf("%s took %v, and %v for a file of 1/%d of the size", names[n], took, small[n], times))
				}
			}
		}
		for _, step := range slow {
			t.Errorf("%q: %s", test.version, step)
		}
	}
}
