package document

import (
	"bytes"
	"image"
	"image/jpeg"
	"os"
	"strings"
	"testing"

	"github.com/wimpysworld/Prontosaurus/internal/archive"
)

func iprontoExample(t *testing.T) (source []byte, xml string, members map[string]*archive.Member) {
	t.Helper()
	source, err := os.ReadFile("../pcf/testdata/ipronto-example.icf")
	if err != nil {
		t.Fatal(err)
	}
	_, members, err = archive.Read(source)
	if err != nil {
		t.Fatal(err)
	}
	return source, string(members["configedit.xml"].Data), members
}

// TestIProntoUnsetSize catches the refusal of a panel with the size -1, and the
// loss of that size when the panel moves.
func TestIProntoUnsetSize(t *testing.T) {
	source, before, _ := iprontoExample(t)
	replace := func(old, now string) {
		t.Helper()
		if !strings.Contains(before, old) {
			t.Fatalf("the example does not have %q", old)
		}
		before = strings.Replace(before, old, now, 1)
	}
	replace("<dimension_width>160<", "<dimension_width>-1<")
	replace("<dimension_height>60<", "<dimension_height>-1<")
	source, err := archive.Replace(source, []byte(before), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	c, err := decode(source, "example.icf")
	if err != nil {
		t.Fatal(err)
	}
	var d Document
	d.Open(c)
	d.MoveTo(recordOf(d.Controls[0]), image.Pt(50, 40))
	saved, err := d.Encode()
	if err != nil {
		t.Fatal(err)
	}
	_, members, err := archive.Read(saved)
	if err != nil {
		t.Fatal(err)
	}
	replace("<position_x>40<", "<position_x>50<")
	if got := string(members["configedit.xml"].Data); got != before {
		t.Errorf("got:\n%s\nwant:\n%s", got, before)
	}
}

// TestIProntoLargeImage catches the refusal to save a file with an image that is
// larger than the screen, as real files have.
func TestIProntoLargeImage(t *testing.T) {
	source, xml, members := iprontoExample(t)
	var large bytes.Buffer
	if err := jpeg.Encode(&large, image.NewGray(image.Rect(0, 0, 1024, 768)), nil); err != nil {
		t.Fatal(err)
	}
	replaced := false
	for key, m := range members {
		if strings.HasSuffix(key, ".jpg") {
			var err error
			if source, err = archive.Replace(source, []byte(xml), map[string]bool{key: true}, []*archive.Member{{Name: m.Name, Data: large.Bytes()}}); err != nil {
				t.Fatal(err)
			}
			replaced = true
		}
	}
	c, err := decode(source, "example.icf")
	if err != nil || !replaced {
		t.Fatalf("got the error %v, and replaced an image: %t", err, replaced)
	}
	var d Document
	d.Open(c)
	if saved, err := d.Encode(); err != nil || !bytes.Equal(saved, source) {
		t.Errorf("the save without an edit gave the error %v or other bytes", err)
	}
}
