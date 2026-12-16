package app

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"shothik/content"
	"shothik/internal/auth"
	"shothik/internal/catalog"
	"shothik/internal/exam"
	"shothik/internal/i18n"
)

// The notebook (/notebook): wrong answers not yet put right, saved questions
// and weak topics, each one tap away from a practice set. Current affairs
// (/current-affairs): one set per month of newly added questions.

// notebookPage shows one list: ?list=mistakes (default) or saved.
func (h *Handler) notebookPage(w http.ResponseWriter, r *http.Request) {
	u := auth.FromContext(r.Context())
	list := exam.ListMistakes
	if r.URL.Query().Get("list") == exam.ListSaved {
		list = exam.ListSaved
	}
	sid, _ := strconv.ParseInt(r.URL.Query().Get("subject"), 10, 64)
	items, err := h.Exams.Notebook(r.Context(), u.ID, list, sid, 100)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	counts, err := h.Exams.NotebookCounts(r.Context(), u.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	weak, err := h.Exams.WeakTopics(r.Context(), u.ID, 3)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	subjects, err := catalog.Subjects(r.Context(), h.DB)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	lang := h.lang(r)
	for i := range items {
		it := &items[i]
		it.Topic = content.TopicName(it.Subject, it.Topic, lang)
		it.Subject = content.SubjectName(it.Subject, lang)
	}
	for i := range weak {
		weak[i].Name = content.TopicName(weak[i].Subject, weak[i].Name, lang)
		weak[i].Subject = content.SubjectName(weak[i].Subject, lang)
	}
	h.render(w, r, http.StatusOK, "notebook", "Notebook", "notebook", map[string]any{
		"List": list, "Items": items, "Counts": counts, "Weak": weak, "Subjects": subjects, "SubjectID": sid,
		"MinAnswers": exam.MinTopicAnswers})
}

// bookmark saves (on=1) or un-saves a question. fetch() gets JSON; a plain
// form goes back to where it came from.
func (h *Handler) bookmark(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	on := r.FormValue("on") == "1"
	err := h.Exams.SetBookmark(r.Context(), auth.FromContext(r.Context()).ID, id, on)
	asJSON := strings.Contains(r.Header.Get("Accept"), "application/json")
	switch {
	case errors.Is(err, exam.ErrNotFound):
		if asJSON {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "not found"})
			return
		}
		h.notFound(w, r)
	case err != nil:
		if asJSON {
			h.Log.Error("bookmark", "question", id, "err", err)
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not save"})
			return
		}
		h.fail(w, r, err)
	case asJSON:
		writeJSON(w, http.StatusOK, map[string]any{"saved": on})
	default:
		msg := h.t(r, "Removed from saved questions.")
		if on {
			msg = h.t(r, "Saved to your notebook.")
		}
		h.redirect(w, r, safeNext(r.FormValue("back")), "green", msg)
	}
}

// notebookPractice makes a practice set from a notebook list.
func (h *Handler) notebookPractice(w http.ResponseWriter, r *http.Request) {
	u := auth.FromContext(r.Context())
	list := exam.ListMistakes
	if r.FormValue("list") == exam.ListSaved {
		list = exam.ListSaved
	}
	sid, _ := strconv.ParseInt(r.FormValue("subject"), 10, 64)
	items, err := h.Exams.Notebook(r.Context(), u.ID, list, sid, 30)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	back := "/notebook?list=" + list
	if len(items) == 0 {
		h.redirect(w, r, back, "", h.t(r, "Nothing to practise in this list yet."))
		return
	}
	ids := make([]int64, len(items))
	for i, it := range items {
		ids[i] = it.QuestionID
	}
	title := h.t(r, "Retry my mistakes")
	if list == exam.ListSaved {
		title = h.t(r, "Saved questions")
	}
	eid, err := h.Exams.CreateSet(r.Context(), u.ID, title, "notebook|"+list, ids)
	if errors.Is(err, exam.ErrNoQuestns) {
		h.redirect(w, r, back, "", h.t(r, "Those questions are being corrected right now. Try again later."))
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.startPrep(w, r, eid, true)
}

// weakPractice makes a practice set from the student's weakest topics (or one topic).
func (h *Handler) weakPractice(w http.ResponseWriter, r *http.Request) {
	u := auth.FromContext(r.Context())
	weak, err := h.Exams.WeakTopics(r.Context(), u.ID, 3)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	one, _ := strconv.ParseInt(r.FormValue("topic"), 10, 64)
	var ids []int64
	for _, t := range weak {
		if one == 0 || t.TopicID == one {
			ids = append(ids, t.TopicID)
		}
	}
	back := safeNext(r.FormValue("back"))
	if len(ids) == 0 {
		h.redirect(w, r, back, "", h.t(r, "No weak topics yet: keep practising and they will show up here."))
		return
	}
	title := h.t(r, "Weak topics practice")
	if len(ids) == 1 {
		for _, t := range weak {
			if t.TopicID == ids[0] {
				title = i18n.Tf(h.lang(r), "Topic practice · %s", content.TopicName(t.Subject, t.Name, h.lang(r)))
			}
		}
	}
	eid, err := h.Exams.CreateWeakSet(r.Context(), u.ID, title, ids, 20)
	if errors.Is(err, exam.ErrNoQuestns) {
		h.redirect(w, r, back, "red", h.t(r, "No questions in that topic yet. Try another one."))
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.startPrep(w, r, eid, true)
}

// ── current affairs ────────────────────────────────────────────────────

// caSecPerQ is the time per current-affairs question: 36 seconds, the usual
// BCS prelim pace (200 questions in 2 hours).
const caSecPerQ = 36

func (h *Handler) caTopicIDs(r *http.Request) ([]int64, error) {
	rows, err := h.DB.Query(r.Context(), `SELECT id FROM topics WHERE parent_id IS NULL AND name ILIKE '%current affairs%'`)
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

type caView struct {
	exam.CAMonth
	Name    string
	Minutes int
}

func (h *Handler) currentAffairs(w http.ResponseWriter, r *http.Request) {
	u := auth.FromContext(r.Context())
	ids, err := h.caTopicIDs(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	months, err := h.Exams.CAMonths(r.Context(), u.ID, ids)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	lang := h.lang(r)
	views := make([]caView, len(months))
	for i, m := range months {
		views[i] = caView{CAMonth: m, Name: monthName(m.Month, lang), Minutes: max(5, (m.Questions*caSecPerQ+59)/60)}
	}
	h.render(w, r, http.StatusOK, "current_affairs", "Current affairs", "ca", map[string]any{"Months": views, "Negative": defaultNegative})
}

func (h *Handler) currentAffairsStart(w http.ResponseWriter, r *http.Request) {
	u := auth.FromContext(r.Context())
	month, err := time.Parse("2006-01", r.FormValue("month"))
	if err != nil {
		h.notFound(w, r)
		return
	}
	practice := r.FormValue("practice") == "1"
	if running, err := h.Exams.RunningPrep(r.Context(), u.ID, exam.CAKey(month), practice); err != nil {
		h.fail(w, r, err)
		return
	} else if running > 0 {
		http.Redirect(w, r, fmt.Sprintf("/attempts/%d", running), http.StatusSeeOther)
		return
	}
	ids, err := h.caTopicIDs(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	lang := h.lang(r)
	title := i18n.Tf(lang, "Current affairs · %s", monthName(month, lang))
	eid, err := h.Exams.CAExam(r.Context(), u.ID, month, ids, title, caSecPerQ, defaultNegative)
	if errors.Is(err, exam.ErrNoQuestns) {
		h.redirect(w, r, "/current-affairs", "red", h.t(r, "No questions for that month yet."))
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.startPrep(w, r, eid, practice)
}
