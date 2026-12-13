package app

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"shothik/content"
	"shothik/internal/i18n"
)

// Syllabus pages: every subject and topic (/syllabus), and for each exam the
// marks per section and which topics matter most (/syllabus/{exam}).
// The data is content/topics.csv + content/exams.json; question counts come
// from the database, matched by subject and topic name.

// Levels are shown as plain advice: what to study first, next, and only if time allows.
type levelInfo struct{ Code, Label, Class string }

var levels = map[string]levelInfo{
	content.High:   {content.High, "Study first", "hi"},
	content.Medium: {content.Medium, "Study next", "mid"},
	content.Low:    {content.Low, "If time allows", "lo"},
}

var priorityCode = map[string]string{"High": content.High, "Medium": content.Medium, "Low": content.Low}

type topicRow struct {
	Name, Covers string
	Level        levelInfo
	TopicID      int64 // 0 = not in the database yet
	Questions    int   // published
	Target       int
}

type bucket struct {
	Level  levelInfo
	Topics []topicRow
}

type sectionView struct {
	Name      string // in the visitor's language
	Marks     int
	Bar       int // bar length, % of the largest section
	Questions int
	Buckets   []bucket // High, Medium, Low (empty ones dropped)
}

type categoryView struct {
	Name  string // in the visitor's language
	Exams []content.Exam
}

type groupView struct {
	Key    string // English group name
	Name   string // in the visitor's language
	Topics []topicRow
}

type subjectView struct {
	Name      string // in the visitor's language
	Count     int
	Questions int
	Groups    []groupView
}

type dbTopic struct {
	ID        int64
	Published int
}

// topicIndex maps "subject|topic" (lower case) to the topic's id and published question count.
func (h *Handler) topicIndex(ctx context.Context) (map[string]dbTopic, error) {
	rows, err := h.DB.Query(ctx, `
		SELECT t.id, s.name, t.name, count(q.id) FILTER (WHERE q.status = 'published')
		FROM topics t JOIN subjects s ON s.id = t.subject_id
		LEFT JOIN questions q ON q.topic_id = t.id
		GROUP BY t.id, s.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	idx := map[string]dbTopic{}
	for rows.Next() {
		var d dbTopic
		var sub, name string
		if err := rows.Scan(&d.ID, &sub, &name, &d.Published); err != nil {
			return nil, err
		}
		idx[topicKey(sub, name)] = d
	}
	return idx, rows.Err()
}

func topicKey(subject, topic string) string {
	return strings.ToLower(subject) + "|" + strings.ToLower(strings.Join(strings.Fields(topic), " "))
}

func newTopicRow(t content.Topic, lvl string, idx map[string]dbTopic, lang string) topicRow {
	d := idx[topicKey(t.Subject, t.Name)] // the database stores English names
	return topicRow{Name: t.Title(lang), Covers: t.Desc(lang), Level: levels[lvl], TopicID: d.ID, Questions: d.Published, Target: t.Target}
}

func (h *Handler) syllabus(w http.ResponseWriter, r *http.Request) {
	idx, err := h.topicIndex(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	lang := h.lang(r)
	bySubject := map[string]*subjectView{}
	total := 0
	for _, t := range content.Topics() {
		sv := bySubject[t.Subject]
		if sv == nil {
			sv = &subjectView{Name: content.SubjectName(t.Subject, lang)}
			bySubject[t.Subject] = sv
		}
		row := newTopicRow(t, priorityCode[t.Priority], idx, lang)
		gi := slices.IndexFunc(sv.Groups, func(g groupView) bool { return g.Key == t.Group })
		if gi < 0 { // first topic of this group (groups needn't be contiguous in topics.csv)
			sv.Groups = append(sv.Groups, groupView{Key: t.Group, Name: content.GroupName(t.Subject, t.Group, lang)})
			gi = len(sv.Groups) - 1
		}
		sv.Groups[gi].Topics = append(sv.Groups[gi].Topics, row)
		sv.Count++
		sv.Questions += row.Questions
		total++
	}
	var subjects []subjectView
	for _, name := range content.SubjectOrder {
		if sv := bySubject[name]; sv != nil {
			subjects = append(subjects, *sv)
		}
	}
	var cats []categoryView
	for _, c := range content.Categories() {
		cv := categoryView{Name: c.Title(lang)}
		for _, e := range content.Exams() {
			if e.Category == c.Key {
				cv.Exams = append(cv.Exams, e)
			}
		}
		cats = append(cats, cv)
	}
	h.render(w, r, http.StatusOK, "syllabus", h.t(r, "Syllabus"), "syllabus", map[string]any{
		"Categories": cats, "Subjects": subjects, "Total": total})
}

func (h *Handler) syllabusExam(w http.ResponseWriter, r *http.Request) {
	e, ok := content.ExamByKey(r.PathValue("exam"))
	if !ok {
		h.notFound(w, r)
		return
	}
	idx, err := h.topicIndex(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	lang := h.lang(r)
	maxMarks := 1
	for _, s := range e.Sections {
		maxMarks = max(maxMarks, s.Marks)
	}
	counts := map[string]int{}
	var sections []sectionView
	for _, s := range e.Sections {
		sv := sectionView{Name: s.Title(lang), Marks: s.Marks, Bar: s.Marks * 100 / maxMarks}
		for _, code := range []string{content.High, content.Medium, content.Low} {
			b := bucket{Level: levels[code]}
			for _, t := range content.Topics() {
				if t.Level(e.Key) == code && s.Has(t) {
					row := newTopicRow(t, code, idx, lang)
					b.Topics = append(b.Topics, row)
					sv.Questions += row.Questions
				}
			}
			if len(b.Topics) > 0 {
				sv.Buckets = append(sv.Buckets, b)
				counts[code] += len(b.Topics)
			}
		}
		sections = append(sections, sv)
	}
	h.render(w, r, http.StatusOK, "syllabus_exam", i18n.Tf(lang, "%s syllabus", e.Title(lang)), "syllabus", map[string]any{
		"E": e, "Sections": sections,
		"High": counts[content.High], "Medium": counts[content.Medium], "Low": counts[content.Low]})
}
