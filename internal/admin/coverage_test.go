package admin

import (
	"testing"

	"shothik/content"
)

func TestCoverage(t *testing.T) {
	plan := []content.Topic{
		{Subject: "Math", Group: "Arithmetic", Name: "Percentage", Priority: "High", Target: 100},
		{Subject: "Math", Group: "Arithmetic", Name: "Profit & Loss", Priority: "High", Target: 200},
		{Subject: "GK", Group: "Bangladesh Affairs", Name: "Constitution", Priority: "Medium", Target: 50},
	}
	bank := []coverageRow{
		{Subject: "Math", Topic: "percentage", TopicID: 7, Published: 30, Easy: 10, Medium: 15, Hard: 5, PastPaper: 6, Review: 2},
		{Subject: "Math", Topic: "Profit & Loss", TopicID: 8, Published: 4, Unset: 4, Draft: 1},
		{Subject: "Math", Topic: "Stray", TopicID: 9, Published: 1, Easy: 1},
	}
	rows := mergeCoverage(plan, bank)
	if len(rows) != 4 || rows[0].TopicID != 7 || rows[0].Published != 30 || rows[3].Topic != "Stray" || rows[3].Priority != "" {
		t.Fatalf("merge: %+v", rows)
	}
	if rows[0].Pct() != 30 || rows[0].PastPct() != 20 || rows[0].BelowMin() || !rows[1].BelowMin() || rows[2].BelowMin() {
		t.Errorf("row helpers: %+v", rows[:3])
	}
	s := summarize(rows)
	if s.Published != 35 || s.High != 2 || s.HighOK != 1 || s.Extra != 1 || s.Target != 350 || s.Review != 2 || s.Draft != 1 {
		t.Errorf("summary: %+v", s)
	}
	subs := groupCoverage(rows, "", false, "")
	if len(subs) != 2 || subs[0].Name != "GK" || subs[1].Name != "Math" || len(subs[1].Rows) != 3 {
		t.Errorf("groups follow content.SubjectOrder: %+v", subs)
	}
	if subs := groupCoverage(rows, "math", true, ""); len(subs) != 1 || len(subs[0].Rows) != 1 || subs[0].Rows[0].Topic != "Profit & Loss" {
		t.Errorf("below filter: %+v", subs)
	}
	if subs := groupCoverage(rows, "Math", false, "pct"); subs[0].Rows[0].Topic != "Profit & Loss" || subs[0].Rows[2].Topic != "Stray" {
		t.Errorf("sort by %%: %+v", subs[0].Rows)
	}
}
