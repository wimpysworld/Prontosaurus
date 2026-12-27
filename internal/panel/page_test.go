package panel

import (
	"os"
	"slices"
	"testing"

	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// TestPlaceFramedItem catches a framed button that is placed twice, away from its
// place in the page list, or not at all. Frame 21 holds button 20.
func TestPlaceFramedItem(t *testing.T) {
	data, err := os.ReadFile("../pcf/testdata/ng-example.pcf")
	if err != nil {
		t.Fatal(err)
	}
	f, err := pcf.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ page, want []int }{
		{[]int{18, 20, 21, 22}, []int{18, 20, 22}},
		{[]int{18, 21, 22, 20}, []int{18, 22, 20}},
		{[]int{18, 21, 22}, []int{18, 20, 22}},
	} {
		var page pcf.Page
		for _, id := range c.page {
			i := slices.IndexFunc(f.Items, func(i *pcf.Item) bool { return i.ID == id })
			page.Items = append(page.Items, pcf.Ref[pcf.Item]{Target: f.Items[i]})
		}
		var got []int
		for _, placed := range PlacePage(&page, PageBounds) {
			got = append(got, placed.Item.ID)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("the page %v places %v, want %v", c.page, got, c.want)
		}
	}
}
