// Package admin is the staff portal: dashboard, question bank, imports,
// catalog and users. Pages are server-rendered html/template; htmx and
// Alpine add live search and the live question preview.
package admin

import (
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"shothik/internal/auth"
	"shothik/internal/exam"
	"shothik/internal/ingest"
	"shothik/internal/platform/view"
	"shothik/internal/prep"
	"shothik/internal/written"
)

type Handler struct {
	DB      *pgxpool.Pool
	Auth    *auth.Service
	Ingest  *ingest.Service
	Log     *slog.Logger
	Exams   *exam.Service
	Prep    *prep.Store
	Written *written.Service
	View    *view.Renderer // templates root holds admin/*.html
}

// Mount registers every admin route.
func (h *Handler) Mount(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin/login", h.loginPage)
	mux.HandleFunc("POST /admin/login", h.loginSubmit)
	mux.HandleFunc("POST /admin/logout", h.logout)

	mux.Handle("GET /admin", h.staff(h.dashboard))
	mux.Handle("GET /admin/{$}", h.staff(h.dashboard))

	mux.Handle("GET /admin/questions", h.staff(h.questionList))
	mux.Handle("POST /admin/questions/bulk", h.reviewer(h.questionBulk))
	mux.Handle("GET /admin/questions/new", h.editor(h.questionNew))
	mux.Handle("POST /admin/questions/new", h.editor(h.questionCreate))
	mux.Handle("GET /admin/questions/{id}", h.staff(h.questionShow))
	mux.Handle("POST /admin/questions/{id}", h.editor(h.questionSave))
	mux.Handle("POST /admin/questions/{id}/status", h.reviewer(h.questionStatus))
	mux.Handle("GET /admin/topics", h.staff(h.topicOptions))

	mux.Handle("GET /admin/import", h.editor(h.importPage))
	mux.Handle("POST /admin/import", h.editor(h.importUpload))
	mux.Handle("GET /admin/import/template.csv", h.staff(h.importTemplate))
	mux.Handle("GET /admin/import/{id}", h.editor(h.importShow))
	mux.Handle("POST /admin/import/{id}/commit", h.editor(h.importCommit))
	mux.Handle("POST /admin/import/{id}/discard", h.editor(h.importDiscard))

	mux.Handle("GET /admin/exams", h.staff(h.examList))
	mux.Handle("GET /admin/exams/new", h.editor(h.examNew))
	mux.Handle("POST /admin/exams/new", h.editor(h.examCreate))
	mux.Handle("GET /admin/exams/{id}", h.staff(h.examShow))
	mux.Handle("POST /admin/exams/{id}", h.editor(h.examAction))

	mux.Handle("GET /admin/written", h.staff(h.writtenList))
	mux.Handle("POST /admin/written/{id}", h.reviewer(h.writtenStatus))
	mux.Handle("GET /admin/events", h.staff(h.eventList))
	mux.Handle("POST /admin/events", h.editor(h.eventCreate))
	mux.Handle("POST /admin/events/{id}/delete", h.editor(h.eventDelete))

	mux.Handle("GET /admin/coverage", h.staff(h.coveragePage))
	mux.Handle("GET /admin/catalog", h.staff(h.catalogPage))
	mux.Handle("POST /admin/catalog/subjects", h.editor(h.subjectAdd))
	mux.Handle("POST /admin/catalog/subjects/{id}", h.editor(h.subjectRename))
	mux.Handle("POST /admin/catalog/topics", h.editor(h.topicAdd))
	mux.Handle("POST /admin/catalog/topics/{id}", h.editor(h.topicEdit))

	mux.Handle("GET /admin/users", h.adminOnly(h.usersPage))
	mux.Handle("POST /admin/users", h.adminOnly(h.userCreate))
	mux.Handle("POST /admin/users/{id}", h.adminOnly(h.userUpdate))
}

// ── access control ─────────────────────────────────────────────────────

func (h *Handler) guard(ok func(*auth.User) bool, fn http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := auth.FromContext(r.Context())
		if !u.IsStaff() {
			next := url.QueryEscape(r.URL.RequestURI())
			http.Redirect(w, r, "/admin/login?next="+next, http.StatusSeeOther)
			return
		}
		if !ok(u) {
			h.render(w, r, http.StatusForbidden, "error", "No access", "", map[string]any{
				"Code": 403, "Message": "Your role (" + u.Role + ") can't open this page."})
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		fn(w, r)
	})
}

func (h *Handler) staff(fn http.HandlerFunc) http.Handler {
	return h.guard(func(u *auth.User) bool { return true }, fn)
}
func (h *Handler) editor(fn http.HandlerFunc) http.Handler {
	return h.guard((*auth.User).CanEdit, fn)
}
func (h *Handler) reviewer(fn http.HandlerFunc) http.Handler {
	return h.guard(func(u *auth.User) bool { return u.Role != "student" }, fn)
}
func (h *Handler) adminOnly(fn http.HandlerFunc) http.Handler {
	return h.guard((*auth.User).IsAdmin, fn)
}

// ── rendering ──────────────────────────────────────────────────────────

type Page struct {
	Title string
	Nav   string
	User  *auth.User
	Flash *view.Flash
	Path  string
	Query url.Values
	Data  any
	// counters for the nav rail
	ReviewCount int
}

func (h *Handler) redirect(w http.ResponseWriter, r *http.Request, to, kind, msg string) {
	if msg != "" {
		view.SetFlash(w, h.Auth.Secure, kind, msg)
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

// Funcs are the admin-only template helpers.
var Funcs = template.FuncMap{"daybars": dayBars}

func (h *Handler) render(w http.ResponseWriter, r *http.Request, status int, name, title, nav string, data any) {
	files := []string{"admin/layout.html", "admin/partials.html", "admin/" + name + ".html"}
	if name == "login" {
		files = []string{"admin/login.html"}
	}
	p := Page{Title: title, Nav: nav, User: auth.FromContext(r.Context()), Flash: view.TakeFlash(w, r),
		Path: r.URL.Path, Query: r.URL.Query(), Data: data}
	if p.User.IsStaff() {
		_ = h.DB.QueryRow(r.Context(), `SELECT count(*) FROM questions WHERE status = 'review'`).Scan(&p.ReviewCount)
	}
	if err := h.View.Render(w, status, files, p); err != nil {
		h.fail(w, r, err)
	}
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	h.Log.Error("admin", "path", r.URL.Path, "err", err)
	http.Error(w, "Something went wrong: "+err.Error(), http.StatusInternalServerError)
}

func (h *Handler) notFound(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, http.StatusNotFound, "error", "Not found", "", map[string]any{"Code": 404, "Message": "That page or record doesn't exist."})
}

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

func formInt(r *http.Request, k string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(r.FormValue(k)))
	return n
}

func formInt64(r *http.Request, k string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(r.FormValue(k)), 10, 64)
	return n
}

// safeNext keeps login redirects on this site.
func safeNext(s string) string {
	if strings.HasPrefix(s, "/admin") && !strings.HasPrefix(s, "//") {
		return s
	}
	return "/admin"
}

// dayBars draws the "questions added per day" chart as inline SVG.
func dayBars(days []DayStat) template.HTML {
	const w, hgt, gap = 600.0, 120.0, 4.0
	if len(days) == 0 {
		return ""
	}
	maxN := 1
	for _, d := range days {
		maxN = max(maxN, d.N)
	}
	bw := (w - gap*float64(len(days)-1)) / float64(len(days))
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="daybars" viewBox="0 0 %.0f %.0f" preserveAspectRatio="none" role="img" aria-label="Questions added per day, last %d days">`, w, hgt+18, len(days))
	fmt.Fprintf(&b, `<line x1="0" x2="%.0f" y1="%.0f" y2="%.0f" class="base"/>`, w, hgt, hgt)
	for i, d := range days {
		x := float64(i) * (bw + gap)
		h := 0.0
		if d.N > 0 {
			h = max(4, float64(d.N)/float64(maxN)*(hgt-8))
		}
		fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="3" style="--i:%d"><title>%s: %d</title></rect>`,
			x, hgt-h, bw, h, i, d.Day.Format("2 Jan"), d.N)
		if d.N == 0 {
			fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="2" class="zero"/>`, x+bw/2, hgt-4)
		}
	}
	fmt.Fprintf(&b, `<text x="0" y="%.0f">%s</text><text x="%.0f" y="%.0f" text-anchor="end">today</text></svg>`,
		hgt+16, days[0].Day.Format("2 Jan"), w, hgt+16)
	return template.HTML(b.String())
}
