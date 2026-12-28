package document

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// Edit a timer whose repeat value is unknown to catch the loss of that value.
func TestUnknownRepeatRate(t *testing.T) {
	c, err := Load("../pcf/testdata/ng-example.pcf")
	if err != nil {
		t.Fatal(err)
	}
	var d Document
	d.Open(c)
	reopen := func() string {
		t.Helper()
		data, err := d.Encode()
		if err != nil {
			t.Fatal(err)
		}
		if c, err = decode(data, ""); err != nil {
			t.Fatal(err)
		}
		d = Document{}
		d.Open(c)
		file := d.format.(*ng).file
		d.Show(idOf(file.Timers[0]), ID{})
		return string(file.XML)
	}
	if err := d.AddTimer(time.Date(2026, time.December, 27, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	// No edit can write such a value, so it goes in as text.
	d.format.(*ng).file.Timers[0].RepeatRate = pcf.Value[string]{Value: "MONTHLY"}
	before := reopen()

	i := slices.IndexFunc(d.TimerFields(), func(f Field) bool { return f.Label == "Repeat" })
	if repeat := d.TimerFields()[i]; repeat.Reason == "" || repeat.Value.Text != "MONTHLY" || d.SetField("Repeat", FieldValue{Chosen: 1}) == nil {
		t.Errorf("the unknown value can change: %+v", repeat)
	}
	if err := d.SetField("Start time", FieldValue{Text: "07:15"}); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(before, "<StartTime>08:00:00<", "<StartTime>07:15:00<", 1)
	if got := reopen(); got != want || !strings.Contains(got, "<RepeatRate>MONTHLY</RepeatRate>") {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
