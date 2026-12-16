package app

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"shothik/content"
	"shothik/internal/auth"
	"shothik/internal/exam"
	"shothik/internal/i18n"
	"shothik/internal/prep"
)

// Global exams (/global, /exams/{id}/ranking), the schedule (/schedule) and
// the custom mock builder (/mock/custom).

func (h *Handler) globalList(w http.ResponseWriter, r *http.Request) {
	u := auth.FromContext(r.Context())
	cards, err := h.Exams.Globals(r.Context(), u.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var live, upcoming, past []exam.GlobalCard
	for _, c := range cards {
		switch c.Window() {
		case exam.WindowUpcoming:
			upcoming = append(upcoming, c)
		case exam.WindowClosed:
			past = append(past, c)
		default:
			live = append(live, c)
		}
	}
	slices.SortFunc(upcoming, func(a, b exam.GlobalCard) int { return a.StartsAt.Compare(*b.StartsAt) })
	h.render(w, r, http.StatusOK, "global", "Global exams", "global", map[string]any{
		"Live": live, "Upcoming": upcoming, "Past": past, "Any": len(cards) > 0})
}

func (h *Handler) ranking(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.notFound(w, r)
		return
	}
	u := auth.FromContext(r.Context())
	e, err := h.Exams.Get(r.Context(), id)
	if err != nil || !e.Global || (!e.Published && !u.IsStaff()) {
		h.notFound(w, r)
		return
	}
	top, mine, total, err := h.Exams.Ranking(r.Context(), id, u.ID, 100)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var used bool // the ranked chance is the first attempt, whatever its kind
	if err := h.DB.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM attempts WHERE exam_id = $1 AND user_id = $2)`, id, u.ID).Scan(&used); err != nil {
		h.fail(w, r, err)
		return
	}
	h.render(w, r, http.StatusOK, "ranking", e.Title, "global", map[string]any{
		"E": e, "Top": top, "Mine": mine, "Total": total, "Me": u.ID, "Used": used, "Podium": top[:min(3, len(top))]})
}

// ── schedule ───────────────────────────────────────────────────────────

// schedItem is one line of the schedule: an official date or a shothik. global exam.
type schedItem struct {
	Date    time.Time // first day, Dhaka
	Ends    *time.Time
	Kind    string // event kind, or "global"
	Exam    string // short exam name ("" for global exams)
	Title   string
	Note    string
	Link    string // official notice, or the exam page for global exams
	Ext     bool   // Link goes to another site
	Left    int    // days until it starts
	ToEnd   int    // days until the last day
	Ongoing bool
	At      string // time of day for global exams ("8:00 PM")
	Wday    string // weekday, short, in the visitor's language
}

type schedMonth struct {
	Name  string
	Items []schedItem
}

var weekdaysBn = [...]string{"রবি", "সোম", "মঙ্গল", "বুধ", "বৃহঃ", "শুক্র", "শনি"}

var monthsBn = [...]string{"জানুয়ারি", "ফেব্রুয়ারি", "মার্চ", "এপ্রিল", "মে", "জুন", "জুলাই", "আগস্ট", "সেপ্টেম্বর", "অক্টোবর", "নভেম্বর", "ডিসেম্বর"}

func monthName(t time.Time, lang string) string {
	if lang == i18n.BN {
		return monthsBn[t.Month()-1] + " " + i18n.Digits(lang, strconv.Itoa(t.Year()))
	}
	return t.Format("January 2006")
}

func dhakaDay(t time.Time) time.Time {
	d := t.In(prep.Dhaka)
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
}

func (h *Handler) schedule(w http.ResponseWriter, r *http.Request) {
	u := auth.FromContext(r.Context())
	lang := h.lang(r)
	filter := r.URL.Query().Get("exam")
	if _, ok := content.ExamByKey(filter); !ok && filter != "global" {
		filter = ""
	}
	events, err := h.Prep.Upcoming(r.Context(), "", 300)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	cards, err := h.Exams.Globals(r.Context(), u.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	today := dhakaDay(time.Now())
	days := func(t time.Time) int { return int(dhakaDay(t).Sub(today).Hours() / 24) }
	var items []schedItem
	counts := map[string]int{}
	for _, ev := range events {
		counts[ev.ExamKey]++
		if filter != "" && filter != ev.ExamKey {
			continue
		}
		short := ev.ExamKey
		if e, ok := content.ExamByKey(ev.ExamKey); ok {
			short = e.Abbr(lang)
		}
		items = append(items, schedItem{Date: ev.StartsOn, Ends: ev.EndsOn, Kind: ev.Kind, Exam: short, Title: ev.Name(lang),
			Note: ev.Note, Link: ev.Link, Ext: ev.Link != "", Left: ev.DaysLeft(), ToEnd: ev.DaysToEnd(), Ongoing: ev.Ongoing()})
	}
	for _, c := range cards {
		if c.StartsAt == nil || c.Window() == exam.WindowClosed {
			continue
		}
		counts["global"]++
		if filter != "" && filter != "global" {
			continue
		}
		it := schedItem{Date: dhakaDay(*c.StartsAt), Kind: "global", Title: c.Title, Link: fmt.Sprintf("/exams/%d", c.ID),
			Left: days(*c.StartsAt), Ongoing: c.Window() == exam.WindowOpen, At: i18n.Clock(lang, *c.StartsAt)}
		it.ToEnd = it.Left
		if c.EndsAt != nil {
			end := dhakaDay(*c.EndsAt)
			it.Ends, it.ToEnd = &end, days(*c.EndsAt)
		}
		items = append(items, it)
	}
	for i := range items {
		it := &items[i]
		if it.Ends != nil && dhakaDay(*it.Ends).Equal(dhakaDay(it.Date)) {
			it.Ends = nil // a one-day item: "until" would repeat the date
		}
		it.Wday = it.Date.Format("Mon")
		if lang == i18n.BN {
			it.Wday = weekdaysBn[it.Date.Weekday()]
		}
	}
	slices.SortStableFunc(items, func(a, b schedItem) int { return a.Date.Compare(b.Date) })
	var months []schedMonth
	for _, it := range items {
		name := monthName(it.Date, lang)
		if it.Ongoing && it.Date.Before(today) {
			name = i18n.T(lang, "Happening now")
		}
		if len(months) == 0 || months[len(months)-1].Name != name {
			months = append(months, schedMonth{Name: name})
		}
		months[len(months)-1].Items = append(months[len(months)-1].Items, it)
	}
	type chip struct {
		Key, Name string
		N         int
	}
	chips := []chip{{"global", i18n.T(lang, "shothik. global exams"), counts["global"]}}
	for _, e := range content.Exams() {
		if counts[e.Key] > 0 {
			chips = append(chips, chip{e.Key, e.Abbr(lang), counts[e.Key]})
		}
	}
	h.render(w, r, http.StatusOK, "schedule", "Exam schedule", "schedule", map[string]any{
		"Months": months, "Chips": chips, "Filter": filter, "Count": len(items), "Labels": prep.KindLabels})
}

// ── custom mock ────────────────────────────────────────────────────────

// customMock builds a mock from the student's own choice: subjects, how many
// questions, how many minutes, negative marking.
func (h *Handler) customMock(w http.ResponseWriter, r *http.Request) {
	u := auth.FromContext(r.Context())
	lang := h.lang(r)
	_ = r.ParseForm()
	back := "/prep#custom"
	if b := r.FormValue("back"); b == "/" || strings.HasPrefix(b, "/prep") {
		back = b
	}
	count, _ := strconv.Atoi(r.FormValue("count"))
	minutes, _ := strconv.Atoi(r.FormValue("minutes"))
	if count < 5 || count > 200 {
		h.redirect(w, r, back, "red", h.t(r, "Pick 5 to 200 questions."))
		return
	}
	if minutes <= 0 { // "auto": 48 seconds a question
		minutes = max(1, int(math.Round(float64(count)*0.8)))
	}
	if minutes > 300 {
		minutes = 300
	}
	neg, err := strconv.ParseFloat(r.FormValue("negative"), 64)
	if err != nil || !slices.Contains([]float64{0, 0.25, 0.5}, neg) {
		neg = defaultNegative
	}
	var subjectIDs []int64
	for _, v := range r.Form["subject"] {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 && !slices.Contains(subjectIDs, id) {
			subjectIDs = append(subjectIDs, id)
		}
	}
	slices.Sort(subjectIDs)
	topics, err := h.bankTopicsBySubject(r, subjectIDs)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	key := fmt.Sprintf("mock|custom|%v|%d|%d|%g", subjectIDs, count, minutes, neg)
	if running, err := h.Exams.RunningPrep(r.Context(), u.ID, key, false); err != nil {
		h.fail(w, r, err)
		return
	} else if running > 0 {
		http.Redirect(w, r, fmt.Sprintf("/attempts/%d", running), http.StatusSeeOther)
		return
	}
	spec := exam.MockSpec{
		Title:        i18n.Tf(lang, "Custom mock · %d Q · %d min", count, minutes),
		Rules:        exam.Rules{Key: key, Prep: "custom", Back: "/prep#custom"},
		DurationSec:  minutes * 60,
		NegativeMark: neg,
		Sections:     []exam.MockSection{{Name: "", TopicIDs: topics, Count: count}},
	}
	eid, _, err := h.Exams.CreateMock(r.Context(), u.ID, spec)
	if errors.Is(err, exam.ErrNoQuestns) {
		h.redirect(w, r, back, "red", h.t(r, "No questions in those subjects yet. Try another one."))
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.startPrep(w, r, eid, false)
}

// bankTopicsBySubject returns the topic ids of these subjects (all topics if none).
func (h *Handler) bankTopicsBySubject(r *http.Request, subjectIDs []int64) ([]int64, error) {
	rows, err := h.DB.Query(r.Context(), `SELECT id FROM topics WHERE coalesce(cardinality($1::bigint[]), 0) = 0 OR subject_id = ANY($1)`, subjectIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
