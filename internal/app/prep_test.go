package app

import (
	"slices"
	"testing"

	"shothik/content"
	"shothik/internal/i18n"
)

func TestMinutesFor(t *testing.T) {
	bcs, _ := content.ExamByKey("bcs")         // 200 Q in 120 min
	primary, _ := content.ExamByKey("primary") // no time in the pattern
	for _, c := range []struct {
		e    content.Exam
		n    int
		want int
	}{
		{bcs, 200, 120}, {bcs, 30, 18}, {bcs, 5, 5}, // never under 5 minutes
		{primary, 80, 50}, {primary, 20, 10}, // 36 s a question, rounded to 5 minutes
	} {
		if got := minutesFor(c.e, c.n); got != c.want {
			t.Errorf("minutesFor(%s, %d) = %d, want %d", c.e.Key, c.n, got, c.want)
		}
	}
}

func TestYearOrder(t *testing.T) {
	got := []string{"6th", "16th school-2", "18th", "16th", "10th college", "2024 phase-1", "2024 phase-3"}
	slices.SortFunc(got, yearOrder)
	want := []string{"2024 phase-1", "2024 phase-3", "18th", "16th", "16th school-2", "10th college", "6th"}
	if !slices.Equal(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
}

func TestInSection(t *testing.T) {
	bcs, _ := content.ExamByKey("bcs")
	var bdAffairs, intl content.Section
	for _, s := range bcs.Sections {
		switch s.Name {
		case "Bangladesh Affairs":
			bdAffairs = s
		case "International Affairs":
			intl = s
		}
	}
	var gkTopic content.Topic // a topics.csv topic in GK / International Affairs
	for _, tp := range content.Topics() {
		if tp.Subject == "GK" && tp.Group == "International Affairs" {
			gkTopic = tp
			break
		}
	}
	db := bankTopic{Subject: "GK", Name: gkTopic.Name}
	if !inSection(intl, db) || inSection(bdAffairs, db) {
		t.Errorf("%q should be in International Affairs only", gkTopic.Name)
	}
	odd := bankTopic{Subject: "Bangla", Name: "Some topic not in topics.csv"}
	for _, s := range bcs.Sections {
		if got := inSection(s, odd); got != (s.Name == "Bangla Language & Literature") {
			t.Errorf("unknown Bangla topic in %q: %v", s.Name, got)
		}
	}
	if inSection(bdAffairs, bankTopic{Subject: "GK", Name: "Some topic not in topics.csv"}) {
		t.Error("an unknown GK topic can't be placed in a GK group section")
	}
}

func TestPrepBangla(t *testing.T) {
	if got := i18n.Tf(i18n.BN, "avg %.0f%% of %d", 61.4, 12); got != "গড় 61% (12জন)" {
		t.Errorf("reordered format: %q", got)
	}
}
