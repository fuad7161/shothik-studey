package prep

import (
	"testing"
	"time"
)

func TestValidate(t *testing.T) {
	known := func(k string) bool { return k == "bcs" }
	day := time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC)
	before := day.AddDate(0, 0, -1)
	for _, c := range []struct {
		name string
		e    Event
		ok   bool
	}{
		{"fine", Event{ExamKey: "bcs", Kind: "exam", Title: " 50th  BCS ", StartsOn: day, Link: "https://bpsc.gov.bd/x"}, true},
		{"unknown exam", Event{ExamKey: "x", Kind: "exam", Title: "a", StartsOn: day}, false},
		{"bad kind", Event{ExamKey: "bcs", Kind: "party", Title: "a", StartsOn: day}, false},
		{"no title", Event{ExamKey: "bcs", Kind: "exam", Title: "  ", StartsOn: day}, false},
		{"no date", Event{ExamKey: "bcs", Kind: "exam", Title: "a"}, false},
		{"ends first", Event{ExamKey: "bcs", Kind: "apply", Title: "a", StartsOn: day, EndsOn: &before}, false},
		{"script link", Event{ExamKey: "bcs", Kind: "exam", Title: "a", StartsOn: day, Link: "javascript:alert(1)"}, false},
	} {
		err := c.e.Validate(known)
		if (err == nil) != c.ok {
			t.Errorf("%s: err = %v", c.name, err)
		}
		if c.ok && c.e.Title != "50th BCS" {
			t.Errorf("%s: title not cleaned: %q", c.name, c.e.Title)
		}
	}
}

func TestCountdown(t *testing.T) {
	d := today()
	end := d.AddDate(0, 0, 3)
	window := Event{StartsOn: d.AddDate(0, 0, -2), EndsOn: &end}
	if !window.Ongoing() || window.DaysToEnd() != 3 {
		t.Errorf("window: ongoing %v, to end %d", window.Ongoing(), window.DaysToEnd())
	}
	soon := Event{StartsOn: d.AddDate(0, 0, 12)}
	if soon.Ongoing() || soon.DaysLeft() != 12 {
		t.Errorf("soon: ongoing %v, left %d", soon.Ongoing(), soon.DaysLeft())
	}
	if (Event{StartsOn: d}).DaysLeft() != 0 || !(Event{StartsOn: d}).Ongoing() {
		t.Error("an event today is ongoing with 0 days left")
	}
	if m := (Event{StartsOn: time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)}).Month("bn"); m != "ফেব্রু" {
		t.Errorf("bn month = %q", m)
	}
}
