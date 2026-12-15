package content

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed guides.json
var guidesJSON []byte

// Line is one sentence of guide text in English and Bangla.
type Line struct {
	T   string `json:"t"`
	TBn string `json:"t_bn"`
}

// Text is the line in lang.
func (l Line) Text(lang string) string { return pick(lang, l.T, l.TBn) }

// Guide is the basic guidance for one exam (guides.json).
type Guide struct {
	Key           string   `json:"key"`
	Papers        []string `json:"papers"` // question-source names of this exam's past papers
	Site          string   `json:"site"`
	SiteName      string   `json:"site_name"`
	Eligibility   string   `json:"eligibility"`
	EligibilityBn string   `json:"eligibility_bn"`
	Stages        []Line   `json:"stages"`
	Tips          []Line   `json:"tips"`
}

// Who is the eligibility text in lang.
func (g Guide) Who(lang string) string { return pick(lang, g.Eligibility, g.EligibilityBn) }

var guides = map[string]Guide{}

func init() {
	var f struct {
		Guides []Guide `json:"guides"`
	}
	if err := json.Unmarshal(guidesJSON, &f); err != nil {
		panic("content/guides.json: " + err.Error())
	}
	for _, g := range f.Guides {
		guides[g.Key] = g
	}
}

// GuideFor returns the guide of an exam key (zero Guide if none).
func GuideFor(key string) Guide { return guides[key] }

// ExamForPaper finds the exam whose past papers carry this source name ("NTRCA").
func ExamForPaper(source string) (Exam, bool) {
	for _, e := range exams {
		for _, p := range guides[e.Key].Papers {
			if strings.EqualFold(p, source) {
				return e, true
			}
		}
	}
	return Exam{}, false
}

// QuestionCount is the number of questions in the real exam (one mark each when not given).
func (e Exam) QuestionCount() int {
	if e.Questions > 0 {
		return e.Questions
	}
	return e.Total
}
