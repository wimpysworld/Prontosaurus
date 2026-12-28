package pcf

import (
	"bytes"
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

// TestIProntoMergeImage catches a JPG image that the merged file cannot hold, or
// holds as another image.
func TestIProntoMergeImage(t *testing.T) {
	source, err := os.ReadFile("testdata/ipronto-example.icf")
	if err != nil {
		t.Fatal(err)
	}
	f, from := decoded(t, source), decoded(t, source)
	from.SetImage(from.Devices[1].FirstPage.Target.Items[1].Target, false, from.Bitmaps[0])
	if _, left, _, err := f.MergeDevices(from, from.Devices[1:]); err != nil || len(left) != 1 { // The watch device mark.
		t.Fatalf("got the error %v and the entries %+v, want one entry", err, left)
	}
	merged := decoded(t, encoded(t, f)).Devices[2].FirstPage.Target.Items[1].Target.BitmapNormal.Target
	if merged == nil || merged.Member == nil || !bytes.Equal(merged.Member.Data, from.Bitmaps[0].Member.Data) {
		t.Errorf("the merged button has the image %+v, want the JPG image", merged)
	}
}
