// Package app is the student-facing site: sign up / log in, home, exams,
// the exam page, results and history.
package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"shothik/content"
	"shothik/internal/auth"
	"shothik/internal/catalog"
	"shothik/internal/exam"
	"shothik/internal/i18n"
	"shothik/internal/platform/view"
	"shothik/internal/prep"
	"shothik/internal/profile"
	"shothik/internal/written"
)

type Handler struct {
	DB      *pgxpool.Pool
	Auth    *auth.Service
	Exams   *exam.Service
	Prep    *prep.Store
	Written *written.Service
	Profile *profile.Store
	Log     *slog.Logger
	View    *view.Renderer // templates root holds app/*.html
}

func (h *Handler) Mount(mux *http.ServeMux) {
	mux.HandleFunc("GET /{$}", h.home)
	mux.HandleFunc("GET /signup", h.signupPage)
	mux.HandleFunc("POST /signup", h.signupSubmit)
	mux.HandleFunc("GET /login", h.loginPage)
	mux.HandleFunc("POST /login", h.loginSubmit)
	mux.HandleFunc("POST /logout", h.logout)
	mux.HandleFunc("GET /lang/{code}", h.setLang)

	mux.Handle("GET /exams/{id}", h.student(h.examIntro))
	mux.Handle("POST /exams/{id}/start", h.student(h.examStart))
	mux.Handle("POST /practice", h.student(h.practiceStart))
	mux.Handle("GET /attempts/{id}", h.student(h.attemptShow))
	mux.Handle("POST /attempts/{id}/answers", h.student(h.attemptSave))
	mux.Handle("POST /attempts/{id}/submit", h.student(h.attemptSubmit))
	mux.Handle("POST /attempts/{id}/abandon", h.student(h.attemptAbandon))
	mux.Handle("GET /history", h.student(h.history))
	mux.Handle("GET /syllabus", h.student(h.syllabus))
	mux.Handle("GET /syllabus/{exam}", h.student(h.syllabusExam))
	mux.Handle("GET /prep", h.student(h.prepHub))
	mux.Handle("GET /prep/{exam}", h.student(h.prepExam))
	mux.Handle("POST /prep/{exam}/mock", h.student(h.prepMock))
	mux.Handle("POST /papers/start", h.student(h.paperStart))
	mux.Handle("POST /mock/custom", h.student(h.customMock))
	mux.Handle("GET /global", h.student(h.globalList))
	mux.Handle("GET /exams/{id}/ranking", h.student(h.ranking))
	mux.Handle("GET /schedule", h.student(h.schedule))
	mux.Handle("GET /written", h.student(h.writtenHub))
	mux.Handle("POST /written/start", h.student(h.writtenStart))
	mux.Handle("GET /written/a/{id}", h.student(h.writtenShow))
	mux.Handle("POST /written/a/{id}/save", h.student(h.writtenAPI))
	mux.Handle("POST /written/a/{id}/submit", h.student(h.writtenSubmit))
	mux.Handle("POST /written/a/{id}/abandon", h.student(h.writtenAbandon))
	mux.Handle("GET /notebook", h.student(h.notebookPage))
	mux.Handle("POST /notebook/practice", h.student(h.notebookPractice))
	mux.Handle("POST /notebook/weak", h.student(h.weakPractice))
	mux.Handle("POST /bookmarks/{id}", h.student(h.bookmark))
	mux.Handle("GET /current-affairs", h.student(h.currentAffairs))
	mux.Handle("POST /current-affairs/start", h.student(h.currentAffairsStart))
	mux.Handle("GET /plan", h.student(h.planPage))
	mux.Handle("POST /plan", h.student(h.planSave))
}

// student requires any logged-in user.
func (h *Handler) student(fn http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if auth.FromContext(r.Context()) == nil {
			if r.Method == http.MethodGet {
				http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
			} else {
				http.Error(w, "please log in again", http.StatusUnauthorized)
			}
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		fn(w, r)
	})
}

// ── rendering ──────────────────────────────────────────────────────────

type Page struct {
	Title string
	Nav   string
	Lang  string            // "en" or "bn": the site's own text, not the questions
	Path  string            // current URL, for the language switch to come back to
	I18N  map[string]string // strings for the browser scripts (nil in English)
	User  *auth.User
	Flash *view.Flash
	Data  any
}

func (h *Handler) lang(r *http.Request) string { return i18n.FromRequest(r) }

// t translates the site's own text for this visitor.
func (h *Handler) t(r *http.Request, s string) string { return i18n.T(h.lang(r), s) }

func (h *Handler) render(w http.ResponseWriter, r *http.Request, status int, name, title, nav string, data any) {
	files := []string{"app/layout.html", "app/head.html", "app/" + name + ".html"}
	switch name { // full-screen pages with their own <html>
	case "landing", "auth", "take":
		files = []string{"app/" + name + ".html", "app/head.html"}
	case "syllabus", "syllabus_exam":
		files = append(files, "app/syllabus_parts.html")
	case "prep", "prep_exam", "home", "global", "schedule", "plan":
		files = append(files, "app/syllabus_parts.html", "app/prep_parts.html")
	}
	lang := h.lang(r)
	p := Page{Title: title, Nav: nav, Lang: lang, Path: r.URL.RequestURI(), I18N: i18n.JS(lang),
		User: auth.FromContext(r.Context()), Flash: view.TakeFlash(w, r), Data: data}
	funcs := i18n.Funcs(lang)
	funcs["subj"] = func(s string) string { return content.SubjectName(s, lang) }
	if err := h.View.RenderWith(w, status, files, p, funcs); err != nil {
		h.fail(w, r, err)
	}
}

// setLang switches the site language and goes back to the page the visitor was on.
func (h *Handler) setLang(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	i18n.Set(w, code, h.Auth.Secure)
	if u := auth.FromContext(r.Context()); u != nil { // follow the student to other devices
		if code != i18n.BN {
			code = i18n.EN
		}
		if err := h.Profile.SetLang(r.Context(), u.ID, code); err != nil {
			h.Log.Warn("save language", "err", err)
		}
	}
	http.Redirect(w, r, safeNext(r.URL.Query().Get("next")), http.StatusSeeOther)
}

func (h *Handler) redirect(w http.ResponseWriter, r *http.Request, to, kind, msg string) {
	if msg != "" {
		view.SetFlash(w, h.Auth.Secure, kind, msg)
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	h.Log.Error("app", "path", r.URL.Path, "err", err)
	http.Error(w, h.t(r, "Something went wrong. Please try again."), http.StatusInternalServerError)
}

func (h *Handler) notFound(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, http.StatusNotFound, "error", "Not found", "", map[string]any{"Code": 404, "Message": h.t(r, "That page doesn't exist, or it isn't yours.")})
}

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

func safeNext(s string) string {
	if strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "//") && !strings.HasPrefix(s, "/\\") {
		return s
	}
	return "/"
}

// ── auth pages ─────────────────────────────────────────────────────────

func (h *Handler) signupPage(w http.ResponseWriter, r *http.Request) {
	if auth.FromContext(r.Context()) != nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	h.render(w, r, http.StatusOK, "auth", "Sign up", "", map[string]any{"Mode": "signup", "Next": r.FormValue("next")})
}

func (h *Handler) signupSubmit(w http.ResponseWriter, r *http.Request) {
	name, email := r.FormValue("name"), r.FormValue("email")
	u, err := h.Auth.SignUp(r.Context(), w, r, name, email, r.FormValue("password"))
	if err != nil {
		h.render(w, r, http.StatusUnprocessableEntity, "auth", "Sign up", "", map[string]any{
			"Mode": "signup", "Next": r.FormValue("next"), "Name": name, "Email": email, "Error": h.t(r, err.Error())})
		return
	}
	h.syncLang(w, r, u.ID, true)
	h.redirect(w, r, safeNext(r.FormValue("next")), "green", i18n.Tf(h.lang(r), "Welcome, %s! Your account is ready.", u.FirstName()))
}

func (h *Handler) loginPage(w http.ResponseWriter, r *http.Request) {
	if auth.FromContext(r.Context()) != nil {
		http.Redirect(w, r, safeNext(r.URL.Query().Get("next")), http.StatusSeeOther)
		return
	}
	h.render(w, r, http.StatusOK, "auth", "Log in", "", map[string]any{"Mode": "login", "Next": r.FormValue("next")})
}

func (h *Handler) loginSubmit(w http.ResponseWriter, r *http.Request) {
	email := r.FormValue("email")
	u, err := h.Auth.Login(r.Context(), w, r, email, r.FormValue("password"))
	if err != nil {
		h.render(w, r, http.StatusUnauthorized, "auth", "Log in", "", map[string]any{
			"Mode": "login", "Next": r.FormValue("next"), "Email": email, "Error": h.t(r, err.Error())})
		return
	}
	h.syncLang(w, r, u.ID, false)
	h.redirect(w, r, safeNext(r.FormValue("next")), "green", i18n.Tf(h.lang(r), "Welcome back, %s.", u.FirstName()))
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	h.Auth.Logout(w, r)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// featuredExams picks exam patterns by key for the landing page's showcase.
func featuredExams(keys ...string) []content.Exam {
	var out []content.Exam
	for _, k := range keys {
		if e, ok := content.ExamByKey(k); ok {
			out = append(out, e)
		}
	}
	return out
}

// ── home ───────────────────────────────────────────────────────────────

func (h *Handler) home(w http.ResponseWriter, r *http.Request) {
	u := auth.FromContext(r.Context())
	if u == nil {
		var exams, questions int
		_ = h.DB.QueryRow(r.Context(), `SELECT (SELECT count(*) FROM exams WHERE published AND mode <> 'custom'),
			(SELECT count(*) FROM questions WHERE status = 'published')`).Scan(&exams, &questions)
		h.render(w, r, http.StatusOK, "landing", "shothik. · সঠিক", "", map[string]any{
			"Exams": exams, "Questions": questions,
			"Patterns": content.Exams(), "Featured": featuredExams("bcs", "bbad", "primary", "ntrca"),
			"Topics": len(content.Topics()),
			"Year":   strconv.Itoa(time.Now().Year()), // a string: no thousands comma
		})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	exams, err := h.Exams.ListForStudent(r.Context(), u.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	stats, err := h.Exams.Stats(r.Context(), u.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	recent, err := h.Exams.History(r.Context(), u.ID, 0, 5)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	subjects, err := catalog.Subjects(r.Context(), h.DB)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	ins, err := h.Exams.Insights(r.Context(), u.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	globals, err := h.Exams.Globals(r.Context(), u.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var liveGlobal, nextGlobal *exam.GlobalCard
	for i := range globals {
		g := &globals[i]
		if g.MyRank > 0 {
			ins.Globals++
			if ins.BestGlobal == 0 || g.MyRank < ins.BestGlobal {
				ins.BestGlobal = g.MyRank
			}
		}
		switch g.Window() {
		case exam.WindowOpen:
			if liveGlobal == nil && !g.Used {
				liveGlobal = g
			}
		case exam.WindowUpcoming:
			if nextGlobal == nil || g.StartsAt.Before(*nextGlobal.StartsAt) {
				nextGlobal = g
			}
		}
	}
	plan, err := h.plan(r.Context(), u.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	weak, err := h.Exams.WeakTopics(r.Context(), u.ID, 3)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	lang := h.lang(r)
	for i := range weak {
		weak[i].Name = content.TopicName(weak[i].Subject, weak[i].Name, lang)
	}
	for i := range ins.Subjects {
		ins.Subjects[i].Name = content.SubjectName(ins.Subjects[i].Name, lang)
	}
	var running []exam.HistoryRow
	for _, a := range recent {
		if a.Status == "running" {
			running = append(running, a)
		}
	}
	h.render(w, r, http.StatusOK, "home", "Home", "home", map[string]any{
		"Exams": exams, "Stats": stats, "Recent": recent, "Running": running, "Subjects": subjects,
		"In": ins, "LiveGlobal": liveGlobal, "NextGlobal": nextGlobal, "Plan": plan, "Weak": weak})
}

// ── exams ──────────────────────────────────────────────────────────────

func (h *Handler) examIntro(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.notFound(w, r)
		return
	}
	u := auth.FromContext(r.Context())
	e, err := h.Exams.Get(r.Context(), id)
	if err != nil || (!e.Published && !u.IsStaff()) || e.Mode == "custom" {
		h.notFound(w, r)
		return
	}
	mine, err := h.Exams.History(r.Context(), u.ID, id, 20)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	data := map[string]any{"E": e, "Mine": mine}
	if e.Global {
		top, me, n, err := h.Exams.Ranking(r.Context(), id, u.ID, 5)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		data["Top"], data["MyRank"], data["Ranked"], data["Used"] = top, me, n, len(mine) > 0
	}
	h.render(w, r, http.StatusOK, "exam_intro", e.Title, "home", data)
}

func (h *Handler) examStart(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.notFound(w, r)
		return
	}
	u := auth.FromContext(r.Context())
	aid, err := h.Exams.Start(r.Context(), u.ID, id, r.FormValue("practice") == "1", u.IsStaff())
	if errors.Is(err, exam.ErrNotFound) {
		h.notFound(w, r)
		return
	}
	if errors.Is(err, exam.ErrNotOpen) {
		h.redirect(w, r, fmt.Sprintf("/exams/%d", id), "", h.t(r, "This exam hasn't opened yet. Come back when the countdown ends."))
		return
	}
	if err != nil {
		h.redirect(w, r, fmt.Sprintf("/exams/%d", id), "red", h.t(r, err.Error()))
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/attempts/%d", aid), http.StatusSeeOther)
}

func (h *Handler) practiceStart(w http.ResponseWriter, r *http.Request) {
	u := auth.FromContext(r.Context())
	sid, _ := strconv.ParseInt(r.FormValue("subject_id"), 10, 64)
	tid, _ := strconv.ParseInt(r.FormValue("topic_id"), 10, 64)
	count, _ := strconv.Atoi(r.FormValue("count"))
	back := "/#practice"
	if b := r.FormValue("back"); strings.HasPrefix(b, "/syllabus") {
		back = b
	}
	lang := h.lang(r)
	title := i18n.T(lang, "Quick practice · mixed")
	if tid > 0 {
		var sub, name string
		if err := h.DB.QueryRow(r.Context(), `SELECT s.name, t.name FROM topics t JOIN subjects s ON s.id = t.subject_id WHERE t.id = $1`, tid).Scan(&sub, &name); err == nil {
			title = i18n.Tf(lang, "Topic practice · %s", content.TopicName(sub, name, lang))
		}
	} else if sid > 0 {
		var name string
		if err := h.DB.QueryRow(r.Context(), `SELECT name FROM subjects WHERE id = $1`, sid).Scan(&name); err == nil {
			title = i18n.Tf(lang, "Quick practice · %s", content.SubjectName(name, lang))
		}
	}
	eid, err := h.Exams.CreatePractice(r.Context(), u.ID, sid, tid, count, title)
	if err != nil {
		msg := h.t(r, err.Error())
		if errors.Is(err, exam.ErrNoQuestns) {
			msg = h.t(r, "No questions in that subject yet. Try another one.")
			if tid > 0 {
				msg = h.t(r, "No questions in that topic yet. Try another one.")
			}
		}
		h.redirect(w, r, back, "red", msg)
		return
	}
	aid, err := h.Exams.Start(r.Context(), u.ID, eid, true, false)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/attempts/%d", aid), http.StatusSeeOther)
}

// ── attempts ───────────────────────────────────────────────────────────

func (h *Handler) attemptShow(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.notFound(w, r)
		return
	}
	u := auth.FromContext(r.Context())
	who := u.ID
	if u.IsStaff() {
		who = -1 // staff can open any result
	}
	a, err := h.Exams.Load(r.Context(), id, who, false)
	if errors.Is(err, exam.ErrNotFound) || errors.Is(err, exam.ErrNoAccess) {
		h.notFound(w, r)
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if lang := h.lang(r); lang == i18n.BN { // subject and topic names in Bangla (the questions stay as written)
		for i := range a.Items {
			it := &a.Items[i]
			it.Topic = content.TopicName(it.Subject, it.Topic, lang)
			it.Subject = content.SubjectName(it.Subject, lang)
		}
	}
	if a.Running() && a.UserID == u.ID {
		h.render(w, r, http.StatusOK, "take", a.Title, "", map[string]any{"A": a, "JS": map[string]any{
			"id": a.ID, "practice": a.Practice, "neg": a.NegativeMark, "total": a.TotalMarks,
			"left": a.SecondsLeft(), "duration": a.DurationSec, "items": a.Items,
		}})
		return
	}
	if a.Running() { // staff peeking at someone's running attempt
		h.render(w, r, http.StatusOK, "error", "In progress", "", map[string]any{"Code": "…", "Message": h.t(r, "This attempt is still in progress.")})
		return
	}
	if e, err := h.Exams.Get(r.Context(), a.ExamID); err == nil && e.Global {
		rk, n, err := h.Exams.AttemptRank(r.Context(), a.ExamID, a.ID)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		a.Global, a.RankRow, a.Ranked = true, rk, n
	}
	if strings.HasPrefix(a.PrepKey, "paper|") && !a.Practice && a.UserID == u.ID {
		if a.Beat, a.BeatOf, err = h.Exams.PaperStanding(r.Context(), a.PrepKey, a.ID); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	qids := make([]int64, len(a.Items))
	for i, it := range a.Items {
		qids[i] = it.QuestionID
	}
	if a.Saved, err = h.Exams.Bookmarked(r.Context(), u.ID, qids); err != nil {
		h.fail(w, r, err)
		return
	}
	h.render(w, r, http.StatusOK, "result", a.Title, "history", a)
}

func (h *Handler) attemptSave(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	var in struct {
		Answers []exam.AnswerIn `json:"answers"`
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err == nil {
		err = json.Unmarshal(body, &in)
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad request"})
		return
	}
	reveals, err := h.Exams.Save(r.Context(), id, auth.FromContext(r.Context()).ID, in.Answers)
	switch {
	case errors.Is(err, exam.ErrFinished):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "finished", "redirect": fmt.Sprintf("/attempts/%d", id)})
	case errors.Is(err, exam.ErrNoAccess), errors.Is(err, exam.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not found"})
	case err != nil:
		h.Log.Error("save answers", "attempt", id, "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not save"})
	default:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "reveals": reveals})
	}
}

func (h *Handler) attemptSubmit(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	err := h.Exams.Submit(r.Context(), id, auth.FromContext(r.Context()).ID)
	if err != nil && !errors.Is(err, exam.ErrFinished) {
		if errors.Is(err, exam.ErrNoAccess) || errors.Is(err, exam.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "not found"})
			return
		}
		h.Log.Error("submit", "attempt", id, "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not submit"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"redirect": fmt.Sprintf("/attempts/%d", id)})
}

func (h *Handler) attemptAbandon(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.notFound(w, r)
		return
	}
	if err := h.Exams.Abandon(r.Context(), id, auth.FromContext(r.Context()).ID); err != nil {
		h.fail(w, r, err)
		return
	}
	h.redirect(w, r, "/", "", h.t(r, "Attempt discarded."))
}

func (h *Handler) history(w http.ResponseWriter, r *http.Request) {
	u := auth.FromContext(r.Context())
	list, err := h.Exams.History(r.Context(), u.ID, 0, 200)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	stats, err := h.Exams.Stats(r.Context(), u.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.render(w, r, http.StatusOK, "history", "My results", "history", map[string]any{"List": list, "Stats": stats})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
