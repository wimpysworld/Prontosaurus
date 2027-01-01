package gallery

import "testing"

// TestSets catches an item that a person would see and could not insert.
func TestSets(t *testing.T) {
	for _, s := range Sets() {
		if len(s.Items()) == 0 {
			t.Errorf("%s (%s) is empty", s.Name, s.Screen)
		}
		for _, i := range s.Items() {
			if err := i.Check(); err != nil {
				t.Errorf("%s (%s): %s, %s: %v", s.Name, s.Screen, i.Category, i.Name, err)
			}
			limit := i.Screen.Limit()
			if s.Classic {
				limit.Y = 220
			}
			if w, h, _ := size(i.Normal); w > limit.X || h > limit.Y {
				t.Errorf("%s (%s): %s, %s has %d × %d pixels", s.Name, s.Screen, i.Category, i.Name, w, h)
			}
		}
	}
}
