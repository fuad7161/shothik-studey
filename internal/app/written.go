package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"shothik/content"
	"shothik/internal/auth"
	"shothik/internal/i18n"
	"shothik/internal/written"
)

// Written exams: /written (hub), /written/start, /written/a/{id} (answer,
// then compare with the model answer and mark yourself).

func (h *Handler) writtenHub(w http.ResponseWriter, r *http.Request) {
	u := auth.FromContext(r.Context())
	lang := h.lang(r)
	var sources []string
	exam, ok := content.ExamByKey(r.URL.Query().Get("exam"))
	if ok {
		sources = content.GuideFor(exam.Key).Papers
		if len(sources) == 0 {
			sources = []string{"\x00none"} // an exam with no papers yet: show nothing rather than everything
		}
	}
	ov, err := h.Written.Overview(r.Context(), u.ID, sources)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	for i := range ov.Subjects {
		ov.Subjects[i].Name = content.SubjectName(ov.Subjects[i].Name, lang)
	}
	mine, err := h.Written.History(r.Context(), u.ID, 8)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var exams []content.Exam
	for _, e := range content.Exams() {
		if len(content.GuideFor(e.Key).Papers) > 0 {
			exams = append(exams, e)
		}
	}
	data := map[string]any{"O": ov, "Mine": mine, "Exams": exams, "Kinds": written.KindLabels}
	if ok {
		data["Exam"] = exam
	}
	h.render(w, r, http.StatusOK, "written", "Written exams", "written", data)
}

// writtenStart creates a written test: a past paper (exam+year) or a practice set.
func (h *Handler) writtenStart(w http.ResponseWriter, r *http.Request) {
	u := auth.FromContext(r.Context())
	lang := h.lang(r)
	_ = r.ParseForm()
	practice := r.FormValue("practice") == "1"
	minutes, _ := strconv.Atoi(r.FormValue("minutes"))
	count, _ := strconv.Atoi(r.FormValue("count"))
	sp := written.SetSpec{Practice: practice, Minutes: minutes, Count: count}
	back := "/written"
	if e, ok := content.ExamByKey(r.FormValue("exam_key")); ok {
		back = "/written?exam=" + e.Key
		sp.Sources = content.GuideFor(e.Key).Papers
	}
	if src, year := strings.TrimSpace(r.FormValue("source")), strings.TrimSpace(r.FormValue("year")); src != "" {
		sp.Exam, sp.Year, sp.Key = src, year, written.PaperKey(src, year)
		sp.Title = i18n.Tf(lang, "Written paper · %s", strings.TrimSpace(src+" "+year))
	} else {
		for _, v := range r.Form["subject"] {
			if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
				sp.Subjects = append(sp.Subjects, id)
			}
		}
		for _, k := range r.Form["kind"] {
			if written.KindLabels[k] != "" && !slices.Contains(sp.Kinds, k) {
				sp.Kinds = append(sp.Kinds, k)
			}
		}
		sp.Title = i18n.T(lang, "Written practice")
		if len(sp.Kinds) == 1 {
			sp.Title = i18n.Tf(lang, "Written practice · %s", i18n.T(lang, written.KindLabels[sp.Kinds[0]]))
		}
		if !practice {
			sp.Title = strings.Replace(sp.Title, i18n.T(lang, "Written practice"), i18n.T(lang, "Written test"), 1)
		}
	}
	id, err := h.Written.Start(r.Context(), u.ID, sp)
	if errors.Is(err, written.ErrNone) {
		h.redirect(w, r, back, "red", h.t(r, "No written questions match that choice yet."))
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/written/a/%d", id), http.StatusSeeOther)
}

func (h *Handler) writtenShow(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.notFound(w, r)
		return
	}
	a, err := h.Written.Load(r.Context(), id, auth.FromContext(r.Context()).ID)
	if errors.Is(err, written.ErrNotFound) {
		h.notFound(w, r)
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	lang := h.lang(r)
	for i := range a.Items {
		it := &a.Items[i]
		it.Topic = content.TopicName(it.Subject, it.Topic, lang)
		it.Subject = content.SubjectName(it.Subject, lang)
	}
	h.render(w, r, http.StatusOK, "written_take", a.Title, "written", map[string]any{"A": a, "Left": a.SecondsLeft()})
}

// writtenAPI handles the page's background saves: answer text, opening a
// model answer, and the self-check (ticked points + marks).
func (h *Handler) writtenAPI(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	uid := auth.FromContext(r.Context()).ID
	var in struct {
		Pos     int      `json:"pos"`
		Answer  *string  `json:"answer"`
		Reveal  bool     `json:"reveal"`
		Checked []int    `json:"checked"`
		Marks   *float64 `json:"marks"`
		Check   bool     `json:"check"`
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 256<<10))
	if err == nil {
		err = json.Unmarshal(body, &in)
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad request"})
		return
	}
	switch {
	case in.Answer != nil:
		err = h.Written.SaveAnswer(r.Context(), id, uid, in.Pos, *in.Answer)
	case in.Reveal:
		err = h.Written.Reveal(r.Context(), id, uid, in.Pos)
	case in.Check:
		err = h.Written.Check(r.Context(), id, uid, in.Pos, in.Checked, in.Marks)
	}
	switch {
	case errors.Is(err, written.ErrFinished):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "finished", "redirect": fmt.Sprintf("/written/a/%d", id)})
	case errors.Is(err, written.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not found"})
	case err != nil:
		h.Log.Error("written save", "attempt", id, "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not save"})
	default:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

func (h *Handler) writtenSubmit(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.notFound(w, r)
		return
	}
	if err := h.Written.Submit(r.Context(), id, auth.FromContext(r.Context()).ID); err != nil {
		h.fail(w, r, err)
		return
	}
	h.redirect(w, r, fmt.Sprintf("/written/a/%d#q0", id), "green", h.t(r, "Submitted. Now compare each answer with the model answer and mark yourself."))
}

func (h *Handler) writtenAbandon(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.notFound(w, r)
		return
	}
	if err := h.Written.Abandon(r.Context(), id, auth.FromContext(r.Context()).ID); err != nil {
		h.fail(w, r, err)
		return
	}
	h.redirect(w, r, "/written", "", h.t(r, "Written test discarded."))
}
