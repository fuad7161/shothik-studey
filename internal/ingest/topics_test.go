package ingest

import (
	"slices"
	"strings"
	"testing"

	"shothik/internal/question"
)

func TestClosestTopic(t *testing.T) {
	cands := []string{"Profit & Loss", "Percentage", "Synonym", "Antonym", "Liberation War 1971", "National Symbols & Firsts"}
	for in, want := range map[string]string{
		"profit and loss":         "Profit & Loss",
		"ProfitLoss":              "Profit & Loss",
		"Percentge":               "Percentage",
		"Synonyms":                "Synonym",
		"Liberation War":          "Liberation War 1971",
		"national symbols firsts": "National Symbols & Firsts",
		"Organic Chemistry":       "",
		"":                        "",
	} {
		if got := closestTopic(in, cands); got != want {
			t.Errorf("closestTopic(%q) = %q, want %q", in, got, want)
		}
	}
}

// testTopics is a catalog with Math (subject 1): "Percentage" (id 10) with
// sub-topic "Discount" (id 11); topics.csv knows "Profit & Loss" and "Percentage".
func testTopics() *topicSet {
	ts := newTopicSet()
	ts.csv = func(subject, name string) (string, bool) {
		for _, n := range []string{"Profit & Loss", "Percentage"} {
			if subject == "Math" && strings.EqualFold(n, name) {
				return n, true
			}
		}
		return "", false
	}
	ts.csvList = func(string) []string { return []string{"Profit & Loss", "Percentage"} }
	ts.add(1, dbTopic{ID: 10, Name: "Percentage"})
	ts.add(1, dbTopic{ID: 11, Parent: 10, Name: "Discount"})
	return ts
}

func TestResolveTopic(t *testing.T) {
	type tc struct {
		topic, sub string
		create     bool
		err        string // substring; "" = ok
		newTopic   bool
		newSub     bool
		wantTopic  string
	}
	for _, c := range []tc{
		{topic: "percentage", wantTopic: "Percentage"},                                 // catalog spelling
		{topic: "profit & loss", newTopic: true, wantTopic: "Profit & Loss"},           // topics.csv: created freely
		{topic: "Profit and Loss", err: `did you mean "Profit & Loss"?`},               // unknown, hint
		{topic: "Mensuration", err: "tick “create new topics”"},                        // unknown, no hint
		{topic: "Mensuration", create: true, newTopic: true, wantTopic: "Mensuration"}, // ticked
		{topic: "Percentage", sub: "discount", wantTopic: "Percentage"},                // existing sub-topic
		{topic: "Percentage", sub: "Successive Change", newSub: true},                  // new sub-topic
		{topic: "Discount", err: "is a sub-topic of"},                                  // sub-topic used as topic
		{topic: "Profit & Loss", sub: "Discount", err: `already belongs to topic "Percentage"`},
		{topic: "Percentage", sub: "Percentage", err: "same as the topic"},
		{topic: "Percentage", sub: "Profit & Loss", err: "is a topic in"},
		{topic: "Mensuration", sub: "Circles", err: "create new topics"}, // parent still follows the topic rule
	} {
		res := Result{Subject: "Math", Topic: c.topic, Subtopic: c.sub}
		testTopics().resolve(&res, 1, c.create)
		got := strings.Join(res.Errors, "; ")
		if c.err == "" && got != "" || c.err != "" && !strings.Contains(got, c.err) {
			t.Errorf("%q/%q: errors %q, want %q", c.topic, c.sub, got, c.err)
			continue
		}
		if c.err != "" {
			continue
		}
		if res.NewTopic != c.newTopic || res.NewSub != c.newSub {
			t.Errorf("%q/%q: new topic %v sub %v", c.topic, c.sub, res.NewTopic, res.NewSub)
		}
		if c.wantTopic != "" && res.Topic != c.wantTopic {
			t.Errorf("%q: topic %q, want %q", c.topic, res.Topic, c.wantTopic)
		}
	}
}

// Within one file a new name can't be both a topic and a sub-topic, or sit
// under two topics.
func TestResolveTopicSameFile(t *testing.T) {
	ts := testTopics()
	rows := []Result{
		{Subject: "Math", Topic: "Percentage", Subtopic: "Ratio"},
		{Subject: "Math", Topic: "Percentage", Subtopic: "Ratio"},
		{Subject: "Math", Topic: "Profit & Loss", Subtopic: "Ratio"},
		{Subject: "Math", Topic: "Ratio"},
	}
	var errs []bool
	for i := range rows {
		ts.resolve(&rows[i], 1, true)
		errs = append(errs, len(rows[i].Errors) > 0)
	}
	if !slices.Equal(errs, []bool{false, false, true, true}) {
		t.Errorf("errors per row: %v (%+v)", errs, rows)
	}
}

func TestBlankDifficultyNote(t *testing.T) {
	res := Result{Lang: "en", Stem: "Q?", Options: []string{"a", "b", "c", "d"}}
	in := buildInput(Row{Note: "verify"}, &res)
	if in.ReviewNote != "verify "+question.NoDifficultyNote {
		t.Errorf("note %q", in.ReviewNote)
	}
	if in := buildInput(Row{Difficulty: "2"}, &res); in.ReviewNote != "" || in.Difficulty != 2 {
		t.Errorf("with difficulty: %+v", in)
	}
}

// Re-importing an export doesn't repeat the reminder.
func TestBlankDifficultyNoteOnce(t *testing.T) {
	res := Result{Lang: "en", Stem: "Q?", Options: []string{"a", "b", "c", "d"}}
	if in := buildInput(Row{Note: question.NoDifficultyNote}, &res); in.ReviewNote != question.NoDifficultyNote {
		t.Errorf("note %q", in.ReviewNote)
	}
}
