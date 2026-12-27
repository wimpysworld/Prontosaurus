package pcf

import (
	"os"
	"strings"
	"testing"
)

// TestIProntoRenameControl catches a lost or moved element of an item with
// elements that the model does not know.
func TestIProntoRenameControl(t *testing.T) {
	source, err := os.ReadFile("testdata/ipronto-example.icf")
	if err != nil {
		t.Fatal(err)
	}
	f := decoded(t, source)
	button := f.Devices[1].FirstPage.Target.Items[1].Target
	f.SetText(&button.Label, []byte("Standby"))
	got := string(decoded(t, encoded(t, f)).XML)
	if strings.Count(string(f.XML), "<chars>Power</chars>") != 1 {
		t.Fatal("the example does not have the label Power once")
	}
	if want := strings.Replace(string(f.XML), "<chars>Power</chars>", "<chars>Standby</chars>", 1); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
