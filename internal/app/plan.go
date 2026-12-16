package app

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"shothik/content"
	"shothik/internal/auth"
	"shothik/internal/i18n"
	"shothik/internal/prep"
	"shothik/internal/profile"
)

// Study plan (/plan): the student picks a target exam and date; home then
// shows a countdown, today's question target and what to do today. The
// plan and the site language live in user_profiles, so they follow the
// student to every device.

// PlanView is the plan as home and /plan show it.
type PlanView struct {
	Exam      content.Exam
	Date      *time.Time // the student's date, else the next official one
	Official  bool       // Date comes from the official schedule
	DaysLeft  int        // -1 = no date
	Goal      int        // questions a day
	Today     int        // answered today (Bangladesh time)
	Suggested int        // a daily goal that covers the unseen questions in time
}

// GoalPct is today's progress, capped at 100.
func (p PlanView) GoalPct() int {
	if p.Goal <= 0 {
		return 0
	}
	return min(100, p.Today*100/p.Goal)
}

// Done reports whether today's target is met.
func (p PlanView) Done() bool { return p.Goal > 0 && p.Today >= p.Goal }

func today() time.Time {
	t := time.Now().In(prep.Dhaka)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// plan builds the student's plan view (nil = no plan set).
func (h *Handler) plan(ctx context.Context, userID int64) (*PlanView, error) {
	p, err := h.Profile.Get(ctx, userID)
	if err != nil || !p.HasPlan() {
		return nil, err
	}
	e, ok := content.ExamByKey(p.TargetExam)
	if !ok {
		return nil, nil
	}
	v := &PlanView{Exam: e, Date: p.ExamDate, Goal: p.DailyGoal, DaysLeft: -1}
	if v.Date == nil {
		if d := h.officialDate(ctx, e.Key); d != nil {
			v.Date, v.Official = d, true
		}
	}
	var unseen int
	err = h.DB.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM attempts a JOIN attempt_items ai ON ai.attempt_id = a.id AND ai.created_at = a.started_at
		        WHERE a.user_id = $1 AND a.started_at >= $2::timestamptz - interval '1 day'
		          AND ai.answered_at >= $2::timestamptz AND ai.option_id IS NOT NULL),
		       (SELECT count(*) FROM questions q WHERE q.status = 'published' AND NOT EXISTS (
		          SELECT 1 FROM attempts a JOIN attempt_items ai ON ai.attempt_id = a.id
		          WHERE a.user_id = $1 AND ai.question_id = q.id AND ai.option_id IS NOT NULL))`,
		userID, today().Add(-6*time.Hour)).Scan(&v.Today, &unseen)
	if err != nil {
		return nil, err
	}
	if v.Date != nil {
		v.DaysLeft = max(0, int(v.Date.Sub(today()).Hours()/24))
	}
	v.Suggested = suggestGoal(unseen, v.DaysLeft)
	return v, nil
}

// suggestGoal spreads the unseen questions over the days left (keeping the
// last week for revision), between 20 and 150 a day.
func suggestGoal(unseen, daysLeft int) int {
	if daysLeft < 0 {
		return profile.DefaultGoal
	}
	days := max(1, daysLeft-7)
	return min(150, max(20, (unseen+days-1)/days))
}

// officialDate is the next official exam date staff entered for this exam.
func (h *Handler) officialDate(ctx context.Context, key string) *time.Time {
	evs, err := h.Prep.Upcoming(ctx, key, 20)
	if err != nil {
		return nil
	}
	for _, ev := range evs {
		if ev.Kind == "exam" && !ev.StartsOn.Before(today()) {
			d := ev.StartsOn
			return &d
		}
	}
	return nil
}

func (h *Handler) planPage(w http.ResponseWriter, r *http.Request) {
	u := auth.FromContext(r.Context())
	p, err := h.Profile.Get(r.Context(), u.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	v, err := h.plan(r.Context(), u.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	official := map[string]string{} // exam key → next official date, for the form
	for _, e := range content.Exams() {
		if d := h.officialDate(r.Context(), e.Key); d != nil {
			official[e.Key] = d.Format(time.DateOnly)
		}
	}
	date := ""
	if p.ExamDate != nil {
		date = p.ExamDate.Format(time.DateOnly)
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
	counts, err := h.Exams.NotebookCounts(r.Context(), u.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.render(w, r, http.StatusOK, "plan", "Study plan", "plan", map[string]any{
		"P": p, "Plan": v, "Date": date, "Official": official, "Categories": content.Categories(), "Exams": content.Exams(),
		"Today": today().Format(time.DateOnly), "Weak": weak, "Counts": counts})
}

func (h *Handler) planSave(w http.ResponseWriter, r *http.Request) {
	u := auth.FromContext(r.Context())
	if r.FormValue("clear") == "1" {
		if err := h.Profile.SetPlan(r.Context(), u.ID, "", nil, profile.DefaultGoal); err != nil {
			h.fail(w, r, err)
			return
		}
		h.redirect(w, r, "/plan", "", h.t(r, "Study plan removed."))
		return
	}
	key := r.FormValue("exam")
	if _, ok := content.ExamByKey(key); !ok {
		h.redirect(w, r, "/plan", "red", h.t(r, "Pick the exam you are preparing for."))
		return
	}
	var date *time.Time
	if s := strings.TrimSpace(r.FormValue("date")); s != "" {
		d, err := time.Parse(time.DateOnly, s)
		if err != nil || d.Before(today()) || d.After(today().AddDate(3, 0, 0)) {
			h.redirect(w, r, "/plan", "red", h.t(r, "Pick an exam date between today and three years from now."))
			return
		}
		date = &d
	}
	goal, _ := strconv.Atoi(r.FormValue("goal"))
	if goal == 0 {
		goal = profile.DefaultGoal
	}
	if err := h.Profile.SetPlan(r.Context(), u.ID, key, date, goal); err != nil {
		h.fail(w, r, err)
		return
	}
	h.redirect(w, r, "/", "green", h.t(r, "Study plan saved. Your daily target is on the home page."))
}

// ── language that follows the account ──────────────────────────────────

// RememberLang gives a logged-in student who has no language cookie (a new
// device) the language saved in their profile. Mount it inside auth.Middleware.
func (h *Handler) RememberLang(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u := auth.FromContext(r.Context()); u != nil && r.Method == http.MethodGet {
			if _, err := r.Cookie(i18n.Cookie); err != nil {
				if p, err := h.Profile.Get(r.Context(), u.ID); err == nil && p.Lang != "" {
					i18n.Set(w, p.Lang, h.Auth.Secure)
					r.AddCookie(&http.Cookie{Name: i18n.Cookie, Value: p.Lang})
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// syncLang runs after log-in and sign-up: the saved language wins on log-in
// (the student chose it before), and a new account keeps the one in use.
func (h *Handler) syncLang(w http.ResponseWriter, r *http.Request, userID int64, signup bool) {
	if signup {
		if err := h.Profile.SetLang(r.Context(), userID, h.lang(r)); err != nil {
			h.Log.Warn("save language", "err", err)
		}
		return
	}
	if p, err := h.Profile.Get(r.Context(), userID); err == nil && p.Lang != "" {
		i18n.Set(w, p.Lang, h.Auth.Secure)
	}
}
