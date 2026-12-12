package ingest

import "testing"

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
