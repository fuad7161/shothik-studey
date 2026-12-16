// Package ingest turns CSV/JSON files in the format of content/QUESTION_FORMAT.md
// into questions: parse → validate → preview (no writes) → commit.
package ingest

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Row is one question as written in the file. Columns are read by name.
type Row struct {
	Line        int    `json:"line"`
	Subject     string `json:"subject"`
	Topic       string `json:"topic"`
	Subtopic    string `json:"subtopic"` // optional: created under Topic
	Lang        string `json:"lang"`
	Source      string `json:"source"`
	Year        string `json:"year"`
	Question    string `json:"question"`
	A           string `json:"a"`
	B           string `json:"b"`
	C           string `json:"c"`
	D           string `json:"d"`
	Answer      string `json:"answer"`
	Difficulty  string `json:"difficulty"`
	Note        string `json:"note"`
	Explanation string `json:"explanation"`
	Image       string `json:"image"`
}

var required = []string{"subject", "topic", "lang", "source", "question", "a", "b", "c", "d", "answer"}

// Parse reads a CSV or JSON file. format is "csv" or "json"; "" guesses from the content.
func Parse(format string, raw []byte) ([]Row, string, error) {
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")) // UTF-8 BOM (Excel)
	if format == "" {
		t := bytes.TrimSpace(raw)
		if len(t) > 0 && (t[0] == '[' || t[0] == '{') {
			format = "json"
		} else {
			format = "csv"
		}
	}
	var rows []Row
	var err error
	if format == "json" {
		rows, err = parseJSON(raw)
	} else {
		rows, err = parseCSV(raw)
	}
	if err == nil && len(rows) == 0 {
		err = errors.New("the file has no questions")
	}
	return rows, format, err
}

func parseCSV(raw []byte) ([]Row, error) {
	r := csv.NewReader(bytes.NewReader(raw))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true // tolerate stray quotes like: Choose "Candid".
	header, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("cannot read the header line: %w", err)
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}
	var missing []string
	for _, k := range required {
		if _, ok := col[k]; !ok {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("header is missing column(s): %s. The first line must be: subject,topic,lang,source,year,question,a,b,c,d,answer,difficulty,note", strings.Join(missing, ", "))
	}
	get := func(rec []string, k string) string {
		if i, ok := col[k]; ok && i < len(rec) {
			return rec[i]
		}
		return ""
	}
	var rows []Row
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("CSV problem: %w", err)
		}
		line, _ := r.FieldPos(0)
		if blank(rec) {
			continue
		}
		rows = append(rows, Row{
			Line: line, Subject: get(rec, "subject"), Topic: get(rec, "topic"), Subtopic: get(rec, "subtopic"), Lang: get(rec, "lang"),
			Source: get(rec, "source"), Year: get(rec, "year"), Question: get(rec, "question"),
			A: get(rec, "a"), B: get(rec, "b"), C: get(rec, "c"), D: get(rec, "d"),
			Answer: get(rec, "answer"), Difficulty: get(rec, "difficulty"), Note: get(rec, "note"),
			Explanation: get(rec, "explanation"), Image: get(rec, "image"),
		})
	}
	return rows, nil
}

func blank(rec []string) bool {
	for _, f := range rec {
		if strings.TrimSpace(f) != "" {
			return false
		}
	}
	return true
}

// JSON: an array of objects with the CSV column names, or {"questions": [...]}.
// "options": ["..", "..", "..", ".."] is accepted instead of a/b/c/d, and
// numbers are accepted for year, difficulty and answer.
func parseJSON(raw []byte) ([]Row, error) {
	var list []map[string]any
	if err := json.Unmarshal(raw, &list); err != nil {
		var wrap struct {
			Questions []map[string]any `json:"questions"`
		}
		if err2 := json.Unmarshal(raw, &wrap); err2 != nil || wrap.Questions == nil {
			return nil, fmt.Errorf("invalid JSON: %w", err)
		}
		list = wrap.Questions
	}
	rows := make([]Row, 0, len(list))
	for i, m := range list {
		s := func(k string) string {
			switch v := m[k].(type) {
			case string:
				return v
			case float64:
				return strings.TrimSuffix(fmt.Sprintf("%v", v), ".0")
			case nil:
				return ""
			default:
				return fmt.Sprint(v)
			}
		}
		row := Row{Line: i + 1, Subject: s("subject"), Topic: s("topic"), Subtopic: s("subtopic"), Lang: s("lang"), Source: s("source"),
			Year: s("year"), Question: s("question"), A: s("a"), B: s("b"), C: s("c"), D: s("d"),
			Answer: s("answer"), Difficulty: s("difficulty"), Note: s("note"), Explanation: s("explanation"), Image: s("image")}
		if opts, ok := m["options"].([]any); ok {
			get := func(i int) string {
				if i < len(opts) {
					return fmt.Sprint(opts[i])
				}
				return ""
			}
			row.A, row.B, row.C, row.D = get(0), get(1), get(2), get(3)
			if len(opts) != 4 {
				row.Note = strings.TrimSpace(row.Note + fmt.Sprintf(" [had %d options]", len(opts)))
			}
		}
		if v, ok := m["answer"].(float64); ok && v >= 1 && v <= 4 {
			row.Answer = string(rune('A' + int(v) - 1)) // 1-based number
		}
		rows = append(rows, row)
	}
	return rows, nil
}
