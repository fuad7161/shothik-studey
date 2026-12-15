package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"shothik/content"
	"shothik/internal/auth"
	"shothik/internal/catalog"
	"shothik/internal/exam"
	"shothik/internal/i18n"
	"shothik/internal/prep"
)

// Exam prep hub: /prep lists every exam with upcoming dates and past papers;
// /prep/{exam} is one exam's home: basic guide, upcoming dates, mock tests
// (full or one section, built from the exam pattern) and past papers.

// defaultNegative is used when the pattern doesn't fix negative marking.
const defaultNegative = 0.25

// minutesFor is the exam time for n questions: the pattern's own time scaled
// to n, or 36 seconds a question (60 minutes per 100) when the pattern has none.
func minutesFor(e content.Exam, n int) int {
	q := e.QuestionCount()
	if e.Minutes > 0 && q > 0 {
		return max(5, int(math.Round(float64(e.Minutes*n)/float64(q))))
	}
	return max(5, int(math.Round(float64(n)*0.6/5))*5)
}

func negativeFor(e content.Exam) float64 {
	if e.Negative > 0 {
		return e.Negative
	}
	return defaultNegative
}

// ── views ──────────────────────────────────────────────────────────────

type mockSection struct {
	Index     int
	Name      string
	Marks     int
	Want      int // questions in the real exam
	Available int // published questions in the bank for this section
	Minutes   int
	topicIDs  []int64
}

// Ready is the number of questions a mock of this section would get now.
func (m mockSection) Ready() int { return min(m.Want, m.Available) }

type paperView struct {
	exam.Paper
	Minutes  int
	Negative float64
}

type examCard struct {
	E        content.Exam
	Papers   int
	Next     *prep.Event
	Category string
}

type categoryCards struct {
	Name  string
	Exams []examCard
}

// ── section ↔ topics ───────────────────────────────────────────────────

type bankTopic struct {
	ID        int64
	Subject   string
	Name      string
	Published int
}

func (h *Handler) bankTopics(ctx context.Context) ([]bankTopic, error) {
	rows, err := h.DB.Query(ctx, `
		SELECT t.id, s.name, t.name, count(q.id) FILTER (WHERE q.status = 'published')
		FROM topics t JOIN subjects s ON s.id = t.subject_id LEFT JOIN questions q ON q.topic_id = t.id
		GROUP BY t.id, s.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []bankTopic
	for rows.Next() {
		var t bankTopic
		if err := rows.Scan(&t.ID, &t.Subject, &t.Name, &t.Published); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// inSection reports whether a database topic belongs to an exam section. Topics
// in topics.csv go by their group; others only match a whole-subject include.
func inSection(s content.Section, t bankTopic) bool {
	if ct, ok := content.FindTopic(t.Subject, t.Name); ok {
		return s.Has(ct)
	}
	for _, inc := range s.Include {
		if strings.EqualFold(inc, t.Subject) {
			return true
		}
	}
	return false
}

func (h *Handler) mockSections(ctx context.Context, e content.Exam, lang string) ([]mockSection, error) {
	topics, err := h.bankTopics(ctx)
	if err != nil {
		return nil, err
	}
	q, total := e.QuestionCount(), max(1, e.Total)
	var out []mockSection
	for i, s := range e.Sections {
		ms := mockSection{Index: i, Name: s.Title(lang), Marks: s.Marks, Want: max(1, int(math.Round(float64(s.Marks*q)/float64(total))))}
		for _, t := range topics {
			if inSection(s, t) {
				ms.topicIDs = append(ms.topicIDs, t.ID)
				ms.Available += t.Published
			}
		}
		ms.Minutes = minutesFor(e, ms.Want)
		out = append(out, ms)
	}
	return out, nil
}

// ── papers ─────────────────────────────────────────────────────────────

// yearOrder sorts "18th", "16th school-2", "2024 phase-1" newest first.
func yearOrder(a, b string) int {
	na, nb := leadingInt(a), leadingInt(b)
	if na != nb {
		return cmp.Compare(nb, na)
	}
	return cmp.Compare(a, b)
}

func leadingInt(s string) int {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	n, _ := strconv.Atoi(s[:i])
	return n
}

// papersByExam groups past papers under their exam key ("" = no exam pattern).
func (h *Handler) papersByExam(ctx context.Context, userID int64) (map[string][]paperView, error) {
	list, err := h.Exams.Papers(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := map[string][]paperView{}
	for _, p := range list {
		pv := paperView{Paper: p, Negative: defaultNegative}
		key := ""
		if e, ok := content.ExamForPaper(p.Exam); ok {
			key = e.Key
			pv.Minutes, pv.Negative = minutesFor(e, min(p.Questions, e.QuestionCount())), negativeFor(e)
		} else {
			pv.Minutes = max(5, int(math.Round(float64(p.Questions)*0.6)))
		}
		out[key] = append(out[key], pv)
	}
	for k := range out {
		slices.SortFunc(out[k], func(a, b paperView) int {
			if c := cmp.Compare(a.Exam, b.Exam); c != 0 {
				return c
			}
			return yearOrder(a.Year, b.Year)
		})
	}
	return out, nil
}

// ── pages ──────────────────────────────────────────────────────────────

func (h *Handler) prepHub(w http.ResponseWriter, r *http.Request) {
	u := auth.FromContext(r.Context())
	lang := h.lang(r)
	events, err := h.Prep.Upcoming(r.Context(), "", 100)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	papers, err := h.papersByExam(r.Context(), u.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var cats []categoryCards
	for _, c := range content.Categories() {
		cc := categoryCards{Name: c.Title(lang)}
		for _, e := range content.Exams() {
			if e.Category != c.Key {
				continue
			}
			card := examCard{E: e, Papers: len(papers[e.Key])}
			for i := range events {
				if events[i].ExamKey == e.Key {
					card.Next = &events[i]
					break
				}
			}
			cc.Exams = append(cc.Exams, card)
		}
		cats = append(cats, cc)
	}
	names := map[string]string{}
	for _, e := range content.Exams() {
		names[e.Key] = e.Abbr(lang)
	}
	subjects, err := catalog.Subjects(r.Context(), h.DB)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.render(w, r, http.StatusOK, "prep", "Exam prep", "prep", map[string]any{
		"Categories": cats, "Events": events[:min(len(events), 8)], "ExamNames": names, "Other": papers[""], "Subjects": subjects})
}

func (h *Handler) prepExam(w http.ResponseWriter, r *http.Request) {
	e, ok := content.ExamByKey(r.PathValue("exam"))
	if !ok {
		h.notFound(w, r)
		return
	}
	u := auth.FromContext(r.Context())
	lang := h.lang(r)
	sections, err := h.mockSections(r.Context(), e, lang)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	events, err := h.Prep.Upcoming(r.Context(), e.Key, 20)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	papers, err := h.papersByExam(r.Context(), u.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	mine, err := h.Exams.PrepHistory(r.Context(), u.ID, e.Key, 8)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	full := mockSection{Index: -1, Name: h.t(r, "Full mock test"), Marks: e.Total, Want: e.QuestionCount(), Minutes: minutesFor(e, e.QuestionCount())}
	for _, s := range sections {
		full.Available += s.Available
	}
	ready := 0
	for _, s := range sections {
		ready += s.Ready()
	}
	h.render(w, r, http.StatusOK, "prep_exam", e.Title(lang), "prep", map[string]any{
		"E": e, "G": content.GuideFor(e.Key), "Sections": sections, "Full": full, "FullReady": ready,
		"Negative": negativeFor(e), "PatternNegative": e.Negative > 0, "PatternTime": e.Minutes > 0,
		"Events": events, "Papers": papers[e.Key], "Mine": mine})
}

// prepMock builds a mock test (section=-1: the full exam) and starts it.
func (h *Handler) prepMock(w http.ResponseWriter, r *http.Request) {
	e, ok := content.ExamByKey(r.PathValue("exam"))
	if !ok {
		h.notFound(w, r)
		return
	}
	u := auth.FromContext(r.Context())
	lang := h.lang(r)
	back := "/prep/" + e.Key
	practice := r.FormValue("practice") == "1"
	idx, err := strconv.Atoi(r.FormValue("section"))
	if err != nil || idx < -1 || idx >= len(e.Sections) {
		idx = -1
	}
	neg := negativeFor(e)
	if v, err := strconv.ParseFloat(r.FormValue("negative"), 64); err == nil && slices.Contains([]float64{0, 0.25, 0.5}, v) {
		neg = v
	}
	key := fmt.Sprintf("mock|%s|full", e.Key)
	if idx >= 0 {
		key = fmt.Sprintf("mock|%s|s%d", e.Key, idx)
	}
	if running, err := h.Exams.RunningPrep(r.Context(), u.ID, key, practice); err != nil {
		h.fail(w, r, err)
		return
	} else if running > 0 { // a double click or a second tab: continue that one
		http.Redirect(w, r, fmt.Sprintf("/attempts/%d", running), http.StatusSeeOther)
		return
	}
	sections, err := h.mockSections(r.Context(), e, lang)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	spec := exam.MockSpec{Rules: exam.Rules{Key: key, Prep: e.Key, Back: back}, NegativeMark: neg}
	if idx >= 0 {
		s := sections[idx]
		spec.Title = i18n.Tf(lang, "Mock · %s · %s", e.Abbr(lang), s.Name)
		spec.Sections = []exam.MockSection{{Name: s.Name, TopicIDs: s.topicIDs, Count: s.Want}}
		spec.DurationSec = s.Minutes * 60
	} else {
		spec.Title = i18n.Tf(lang, "Full mock · %s", e.Title(lang))
		for _, s := range sections {
			spec.Sections = append(spec.Sections, exam.MockSection{Name: s.Name, TopicIDs: s.topicIDs, Count: s.Want})
		}
		spec.DurationSec = minutesFor(e, e.QuestionCount()) * 60
	}
	eid, _, err := h.Exams.CreateMock(r.Context(), u.ID, spec)
	if errors.Is(err, exam.ErrNoQuestns) {
		h.redirect(w, r, back+"#mock", "red", h.t(r, "No questions for this section yet. Try another one."))
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.startPrep(w, r, eid, practice)
}

// paperStart opens a past paper as a timed exam (or practice).
func (h *Handler) paperStart(w http.ResponseWriter, r *http.Request) {
	u := auth.FromContext(r.Context())
	lang := h.lang(r)
	src, year := strings.TrimSpace(r.FormValue("source")), strings.TrimSpace(r.FormValue("year"))
	if src == "" || year == "" {
		h.notFound(w, r)
		return
	}
	practice := r.FormValue("practice") == "1"
	sp := exam.PaperSpec{Exam: src, Year: year, NegativeMark: defaultNegative,
		Rules: exam.Rules{Key: exam.PaperKey(src, year), Back: "/prep#papers"}}
	label := strings.TrimSpace(src + " " + year)
	if e, ok := content.ExamForPaper(src); ok {
		sp.Rules.Prep, sp.Rules.Back = e.Key, "/prep/"+e.Key+"#papers"
		sp.FullCount, sp.NegativeMark = e.QuestionCount(), negativeFor(e)
		sp.DurationSec = minutesFor(e, e.QuestionCount()) * 60
		label = strings.TrimSpace(e.Abbr(lang) + " " + year)
	} else {
		var n int
		if err := h.DB.QueryRow(r.Context(), `SELECT count(DISTINCT question_id) FROM question_sources
			WHERE lower(exam_name) = lower($1) AND exam_year = $2`, src, year).Scan(&n); err != nil {
			h.fail(w, r, err)
			return
		}
		sp.DurationSec = max(5, int(math.Round(float64(n)*0.6))) * 60
	}
	sp.Title = i18n.Tf(lang, "Past paper · %s", label)
	eid, err := h.Exams.PaperExam(r.Context(), u.ID, sp)
	if errors.Is(err, exam.ErrNoQuestns) {
		h.redirect(w, r, sp.Rules.Back, "red", h.t(r, "That paper has no published questions yet."))
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.startPrep(w, r, eid, practice)
}

func (h *Handler) startPrep(w http.ResponseWriter, r *http.Request, examID int64, practice bool) {
	aid, err := h.Exams.Start(r.Context(), auth.FromContext(r.Context()).ID, examID, practice, false)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/attempts/%d", aid), http.StatusSeeOther)
}
