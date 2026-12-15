// Package content holds the syllabus: every topic (topics.csv) and the
// pattern of each exam (exams.json). Both are embedded in the binary.
// Edit the files, not this code; content_test.go checks they agree.
package content

import (
	"bytes"
	_ "embed"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

//go:embed topics.csv
var topicsCSV []byte

//go:embed exams.json
var examsJSON []byte

// Importance levels, as written in topics.csv.
const (
	High   = "H"
	Medium = "M"
	Low    = "L"
	None   = "-" // not in this exam's syllabus
)

// SubjectOrder is the order subjects are shown in.
var SubjectOrder = []string{"Bangla", "English", "GK", "Math", "Mental Ability", "Science", "ICT", "CSE", "Geography", "Ethics"}

type Topic struct {
	Subject  string
	Group    string
	Name     string
	NameBn   string // empty for English-subject topics: they stay in English
	Priority string // overall: High, Medium, Low
	Target   int    // planned number of questions
	Covers   string
	CoversBn string
	levels   map[string]string // exam key → H/M/L/-
}

// Title is the topic name in lang ("bn" or "en").
func (t Topic) Title(lang string) string {
	if lang == "bn" && t.NameBn != "" {
		return t.NameBn
	}
	return t.Name
}

// Desc is what the topic covers, in lang.
func (t Topic) Desc(lang string) string {
	if lang == "bn" && t.CoversBn != "" {
		return t.CoversBn
	}
	return t.Covers
}

// Bangla names for subjects and topic groups. English-subject groups stay English.
var subjectBn = map[string]string{
	"Bangla": "বাংলা", "English": "ইংরেজি", "GK": "সাধারণ জ্ঞান", "Math": "গণিত",
	"Mental Ability": "মানসিক দক্ষতা", "Science": "সাধারণ বিজ্ঞান", "ICT": "তথ্য ও যোগাযোগ প্রযুক্তি",
	"CSE":       "কম্পিউটার বিজ্ঞান ও প্রকৌশল",
	"Geography": "ভূগোল ও পরিবেশ", "Ethics": "নৈতিকতা ও সুশাসন",
}

var groupBn = map[string]string{
	"Literature": "সাহিত্য", "Grammar": "ব্যাকরণ",
	"Bangladesh Affairs": "বাংলাদেশ বিষয়াবলি", "International Affairs": "আন্তর্জাতিক বিষয়াবলি",
	"Economy & Banking": "অর্থনীতি ও ব্যাংকিং",
	"Arithmetic":        "পাটিগণিত", "Algebra": "বীজগণিত", "Geometry": "জ্যামিতি", "Data": "উপাত্ত",
	"Verbal Reasoning": "ভাষাগত যুক্তি", "Numerical Reasoning": "সংখ্যাগত যুক্তি",
	"Problem Solving": "সমস্যা সমাধান", "Spatial Ability": "স্থানিক দক্ষতা",
	"Physics": "পদার্থবিজ্ঞান", "Chemistry": "রসায়ন", "Biology": "জীববিজ্ঞান", "General": "সাধারণ",
	"Fundamentals": "মৌলিক ধারণা", "Hardware": "হার্ডওয়্যার", "Software": "সফটওয়্যার",
	"Networking": "নেটওয়ার্কিং", "Modern ICT": "আধুনিক আইসিটি",
	"Physical Geography": "প্রাকৃতিক ভূগোল", "World Geography": "বিশ্ব ভূগোল",
	"Bangladesh Geography": "বাংলাদেশের ভূগোল", "Environment": "পরিবেশ",
	"Disaster Management": "দুর্যোগ ব্যবস্থাপনা",
	"Ethics & Values":     "নৈতিকতা ও মূল্যবোধ", "Good Governance": "সুশাসন",
	"Programming": "প্রোগ্রামিং", "Data Structures & Algorithms": "ডেটা স্ট্রাকচার ও অ্যালগরিদম",
	"Database": "ডেটাবেজ", "Systems": "সিস্টেম", "Networking & Security": "নেটওয়ার্কিং ও নিরাপত্তা",
	"Software Engineering & Web": "সফটওয়্যার ইঞ্জিনিয়ারিং ও ওয়েব", "Theory": "তাত্ত্বিক কম্পিউটার বিজ্ঞান",
}

// SubjectName is a subject's display name in lang.
func SubjectName(subject, lang string) string {
	if lang == "bn" {
		if v, ok := subjectBn[subject]; ok {
			return v
		}
	}
	return subject
}

// GroupName is a topic group's display name in lang.
func GroupName(subject, group, lang string) string {
	if lang == "bn" && subject != "English" {
		if v, ok := groupBn[group]; ok {
			return v
		}
	}
	return group
}

// TopicName translates a topic name as stored in the database (English),
// falling back to the stored name for topics not in topics.csv.
func TopicName(subject, topic, lang string) string {
	if lang == "bn" {
		if t, ok := topicIndex[strings.ToLower(subject)+"|"+strings.ToLower(topic)]; ok {
			return t.Title(lang)
		}
	}
	return topic
}

// FindTopic looks up a topic by its subject and name as stored in the database.
func FindTopic(subject, topic string) (Topic, bool) {
	t, ok := topicIndex[strings.ToLower(subject)+"|"+strings.ToLower(strings.Join(strings.Fields(topic), " "))]
	return t, ok
}

// Level is the topic's importance for one exam: High, Medium, Low or None.
func (t Topic) Level(exam string) string {
	if l, ok := t.levels[exam]; ok {
		return l
	}
	return None
}

type Section struct {
	Name    string   `json:"name"`
	NameBn  string   `json:"name_bn"`
	Marks   int      `json:"marks"`
	Include []string `json:"include"` // "Subject" or "Subject/Group"
}

// Has reports whether a topic belongs to this section.
func (s Section) Has(t Topic) bool {
	for _, inc := range s.Include {
		sub, grp, hasGroup := strings.Cut(inc, "/")
		if sub == t.Subject && (!hasGroup || grp == t.Group) {
			return true
		}
	}
	return false
}

// Category groups exams on the syllabus page (civil service, banks, teaching…).
type Category struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	NameBn string `json:"name_bn"`
}

// Title is the category name in lang.
func (c Category) Title(lang string) string { return pick(lang, c.Name, c.NameBn) }

type Exam struct {
	Key       string    `json:"key"`
	Category  string    `json:"category"`
	Short     string    `json:"short"` // short name for compact lists ("BCS", "Police SI")
	ShortBn   string    `json:"short_bn"`
	Name      string    `json:"name"`
	NameBn    string    `json:"name_bn"`
	About     string    `json:"about"`
	AboutBn   string    `json:"about_bn"`
	Total     int       `json:"total"`
	Questions int       `json:"questions"`
	Minutes   int       `json:"minutes"`
	Negative  float64   `json:"negative"`
	PassPct   int       `json:"pass_pct"`
	Tag       string    `json:"tag"` // official, typical or proposed
	Status    string    `json:"status"`
	StatusBn  string    `json:"status_bn"`
	Sections  []Section `json:"sections"`
}

// Title, Intro and Note return the exam's texts in lang.
func (e Exam) Title(lang string) string { return pick(lang, e.Name, e.NameBn) }
func (e Exam) Intro(lang string) string { return pick(lang, e.About, e.AboutBn) }
func (e Exam) Note(lang string) string  { return pick(lang, e.Status, e.StatusBn) }
func (e Exam) Abbr(lang string) string  { return pick(lang, e.Short, e.ShortBn) }

// Title is the section name in lang.
func (s Section) Title(lang string) string { return pick(lang, s.Name, s.NameBn) }

func pick(lang, en, bn string) string {
	if lang == "bn" && bn != "" {
		return bn
	}
	return en
}

var (
	topics     []Topic
	exams      []Exam
	categories []Category
	topicIndex = map[string]Topic{} // "subject|topic" lower case
)

func init() {
	var err error
	if categories, exams, err = parseExams(examsJSON); err != nil {
		panic("content/exams.json: " + err.Error())
	}
	if topics, err = parseTopics(topicsCSV, exams); err != nil {
		panic("content/topics.csv: " + err.Error())
	}
	for _, t := range topics {
		topicIndex[strings.ToLower(t.Subject)+"|"+strings.ToLower(t.Name)] = t
	}
}

// Topics returns every topic in file order.
func Topics() []Topic { return topics }

// Categories returns the exam groups in display order.
func Categories() []Category { return categories }

// Exams returns every exam pattern in file order.
func Exams() []Exam { return exams }

// ExamByKey finds an exam by its key (bcs, bank, primary, ntrca, govt).
func ExamByKey(key string) (Exam, bool) {
	for _, e := range exams {
		if e.Key == key {
			return e, true
		}
	}
	return Exam{}, false
}

func parseExams(raw []byte) ([]Category, []Exam, error) {
	var f struct {
		Categories []Category `json:"categories"`
		Exams      []Exam     `json:"exams"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, nil, err
	}
	return f.Categories, f.Exams, nil
}

func parseTopics(raw []byte, exams []Exam) ([]Topic, error) {
	r := csv.NewReader(bytes.NewReader(raw))
	recs, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(recs) < 2 {
		return nil, fmt.Errorf("no topics")
	}
	col := map[string]int{}
	for i, h := range recs[0] {
		col[strings.TrimSpace(h)] = i
	}
	for _, k := range []string{"subject", "group", "topic", "priority", "target", "covers"} {
		if _, ok := col[k]; !ok {
			return nil, fmt.Errorf("missing column %q", k)
		}
	}
	for _, e := range exams {
		if _, ok := col[e.Key]; !ok {
			return nil, fmt.Errorf("missing column %q for exam %s", e.Key, e.Name)
		}
	}
	out := make([]Topic, 0, len(recs)-1)
	for i, rec := range recs[1:] {
		target, err := strconv.Atoi(rec[col["target"]])
		if err != nil {
			return nil, fmt.Errorf("line %d: target: %w", i+2, err)
		}
		t := Topic{
			Subject: rec[col["subject"]], Group: rec[col["group"]], Name: rec[col["topic"]],
			Priority: rec[col["priority"]], Target: target, Covers: rec[col["covers"]],
			levels: map[string]string{},
		}
		if i, ok := col["topic_bn"]; ok {
			t.NameBn = rec[i]
		}
		if i, ok := col["covers_bn"]; ok {
			t.CoversBn = rec[i]
		}
		for _, e := range exams {
			t.levels[e.Key] = rec[col[e.Key]]
		}
		out = append(out, t)
	}
	return out, nil
}
