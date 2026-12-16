package ingest

import (
	"strings"
	"testing"
)

func TestParseCSV(t *testing.T) {
	raw := "\ufeffsubject,topic,lang,source,year,question,a,b,c,d,answer,difficulty,note\n" +
		"GK,Bangladesh Affairs,bn,BCS Prelim,44th,বাংলাদেশের জাতীয় ফুল কোনটি?,শাপলা,গোলাপ,শিমুল,পদ্ম,A,1,\n" +
		"\n" +
		"English,Vocabulary,en,BCS Prelim,43rd,Choose the word closest in meaning to \"Candid\".,Frank,Secretive,Cautious,Rude,A,,\n"
	rows, format, err := Parse("", []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if format != "csv" || len(rows) != 2 {
		t.Fatalf("got format %q, %d rows", format, len(rows))
	}
	if rows[0].Line != 2 || rows[1].Line != 4 {
		t.Errorf("line numbers: %d, %d (want 2, 4)", rows[0].Line, rows[1].Line)
	}
	if rows[1].Question != `Choose the word closest in meaning to "Candid".` {
		t.Errorf("stray quotes mangled: %q", rows[1].Question)
	}
}

func TestParseCSVMissingColumns(t *testing.T) {
	if _, _, err := Parse("csv", []byte("subject,question\nGK,x\n")); err == nil {
		t.Error("expected an error for a missing header")
	}
}

func TestParseJSONOptionsArray(t *testing.T) {
	raw := `{"questions":[{"subject":"ICT","topic":"Net","lang":"en","source":"Model test","question":"LAN?","options":["a","b","c","d"],"answer":2,"difficulty":1}]}`
	rows, format, err := Parse("", []byte(raw))
	if err != nil || format != "json" || len(rows) != 1 {
		t.Fatalf("err=%v format=%s rows=%d", err, format, len(rows))
	}
	if r := rows[0]; r.C != "c" || r.Answer != "B" || r.Difficulty != "1" {
		t.Errorf("got %+v", r)
	}
}

func TestParseAnswer(t *testing.T) {
	opts := []string{"শাপলা", "গোলাপ", "শিমুল", "পদ্ম"}
	for in, want := range map[string]int{"A": 0, "b": 1, "গ": 2, "4": 3, "(D)": 3, "শাপলা": 0, "E": -1, "": -1} {
		if got := parseAnswer(in, opts); got != want {
			t.Errorf("parseAnswer(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestParseSubtopic(t *testing.T) {
	raw := "subject,topic,subtopic,lang,source,year,question,a,b,c,d,answer,difficulty,note\n" +
		"GK,Liberation War 1971,Sector Commanders,bn,Model test,,প্রশ্ন?,ক,খ,গ,ঘ,A,1,\n" +
		"GK,Liberation War 1971,,bn,Model test,,প্রশ্ন ২?,ক,খ,গ,ঘ,A,1,\n"
	rows, _, err := Parse("", []byte(raw))
	if err != nil || len(rows) != 2 {
		t.Fatalf("err=%v rows=%d", err, len(rows))
	}
	if rows[0].Subtopic != "Sector Commanders" || rows[1].Subtopic != "" || rows[0].Lang != "bn" {
		t.Errorf("got %+v / %+v", rows[0], rows[1])
	}
	// the column is optional
	rows, _, err = Parse("csv", []byte("subject,topic,lang,source,year,question,a,b,c,d,answer\nGK,X,en,Model test,,Q?,a,b,c,d,A\n"))
	if err != nil || rows[0].Subtopic != "" {
		t.Errorf("without the column: err=%v row=%+v", err, rows)
	}
	rows, _, err = Parse("", []byte(`[{"subject":"GK","topic":"T","subtopic":"S","question":"Q"}]`))
	if err != nil || rows[0].Subtopic != "S" {
		t.Errorf("JSON: err=%v row=%+v", err, rows)
	}
}

// The export header must import back: every required column, plus subtopic.
func TestExportHeaderImports(t *testing.T) {
	raw := strings.Join(ExportHeader, ",") + "\n" +
		"GK,Liberation War 1971,Sector Commanders,bn,BCS Prelim,44th,প্রশ্ন?,ক,খ,গ,ঘ,A,2,,ব্যাখ্যা\n"
	rows, _, err := Parse("csv", []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	r := rows[0]
	if r.Topic != "Liberation War 1971" || r.Subtopic != "Sector Commanders" || r.Difficulty != "2" || r.Explanation != "ব্যাখ্যা" {
		t.Errorf("got %+v", r)
	}
}
