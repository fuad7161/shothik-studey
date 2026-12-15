package written

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	csv := "\xef\xbb\xbfsubject,topic,lang,source,year,kind,marks,word_limit,question,answer,points,note\n" +
		"CSE,Data Structures,en,Bank Assistant Programmer,2024,code,10,,\"Reverse a linked list.\nGive its complexity.\",\"Walk the list once.\",\"three pointers | O(n) time |  | O(1) space\",\n" +
		"English,Focus Writing,en,,,focus,20,200,Write a focus on ICT.,A model answer.,opening | conclusion,check the marks\n" +
		"Bangla,Grammar,xx,,,poem,0,abc,,,,\n"
	rows, err := Parse([]byte(csv))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("got %d rows", len(rows))
	}
	r := rows[0]
	if len(r.Errors) != 0 || r.Kind != "code" || r.Marks != 10 || r.Source != "Bank Assistant Programmer" || !strings.Contains(r.Question, "\n") {
		t.Errorf("row 1: %+v", r)
	}
	if got := strings.Join(r.Points, "/"); got != "three pointers/O(n) time/O(1) space" {
		t.Errorf("points: %q (empty ones must be dropped)", got)
	}
	if rows[1].WordLimit != 200 || rows[1].Note != "check the marks" || len(rows[1].Errors) != 0 {
		t.Errorf("row 2: %+v", rows[1])
	}
	bad := strings.Join(rows[2].Errors, "; ")
	for _, want := range []string{"lang", "kind", "marks", "word_limit", "question", "answer", "points"} {
		if !strings.Contains(bad, want) {
			t.Errorf("row 3 should complain about %s; got %q", want, bad)
		}
	}
	if _, err := Parse([]byte("subject,topic\nx,y\n")); err == nil {
		t.Error("a missing column must be an error")
	}
}

func TestKindsHaveLabels(t *testing.T) {
	for _, k := range Kinds {
		if KindLabels[k] == "" {
			t.Errorf("kind %q has no label", k)
		}
	}
	if len(Kinds) != len(KindLabels) {
		t.Error("Kinds and KindLabels differ")
	}
}
