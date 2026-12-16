package admin

import (
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"shothik/internal/auth"
	"shothik/internal/catalog"
	"shothik/internal/ingest"
	"shothik/internal/question"
)

// ── login ──────────────────────────────────────────────────────────────

func (h *Handler) loginPage(w http.ResponseWriter, r *http.Request) {
	if auth.FromContext(r.Context()).IsStaff() {
		http.Redirect(w, r, safeNext(r.URL.Query().Get("next")), http.StatusSeeOther)
		return
	}
	h.renderLogin(w, r, http.StatusOK, "", "")
}

func (h *Handler) renderLogin(w http.ResponseWriter, r *http.Request, status int, email, msg string) {
	var staff int
	_ = h.DB.QueryRow(r.Context(), `SELECT count(*) FROM users WHERE role <> 'student'`).Scan(&staff)
	h.render(w, r, status, "login", "Sign in", "", map[string]any{
		"Next": r.FormValue("next"), "Email": email, "Error": msg, "NoStaff": staff == 0})
}

func (h *Handler) loginSubmit(w http.ResponseWriter, r *http.Request) {
	email := strings.TrimSpace(r.FormValue("email"))
	u, err := h.Auth.Login(r.Context(), w, r, email, r.FormValue("password"))
	if err != nil {
		h.renderLogin(w, r, http.StatusUnauthorized, email, err.Error())
		return
	}
	if !u.IsStaff() {
		h.Auth.Logout(w, r)
		h.renderLogin(w, r, http.StatusForbidden, email, "This account has no admin access.")
		return
	}
	h.redirect(w, r, safeNext(r.FormValue("next")), "green", "Welcome back, "+firstName(u))
}

func firstName(u *auth.User) string {
	if f := strings.Fields(u.Name); len(f) > 0 {
		return f[0]
	}
	return u.Email
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	h.Auth.Logout(w, r)
	http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
}

// ── dashboard ──────────────────────────────────────────────────────────

func (h *Handler) dashboard(w http.ResponseWriter, r *http.Request) {
	st, err := loadStats(r.Context(), h.DB)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	imports, err := h.Ingest.Recent(r.Context(), 5)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	recent, _, err := question.List(r.Context(), h.DB, question.Filter{PerPage: 6})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.render(w, r, http.StatusOK, "dashboard", "Dashboard", "dashboard", map[string]any{
		"S": st, "Imports": imports, "Recent": recent})
}

// ── questions ──────────────────────────────────────────────────────────

func (h *Handler) questionList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := question.Filter{
		Search: q.Get("q"), Status: q.Get("status"), Lang: q.Get("lang"), Source: strings.TrimSpace(q.Get("source")),
		NoExplanation: q.Get("noexpl") == "1", PerPage: 50,
	}
	f.SubjectID, _ = strconv.ParseInt(q.Get("subject"), 10, 64)
	f.TopicID, _ = strconv.ParseInt(q.Get("topic"), 10, 64)
	f.ImportID, _ = strconv.ParseInt(q.Get("import"), 10, 64)
	f.Page, _ = strconv.Atoi(q.Get("page"))
	if f.Page < 1 {
		f.Page = 1
	}
	switch q.Get("diff") {
	case "none":
		f.Difficulty = -1
	case "1", "2", "3":
		f.Difficulty, _ = strconv.Atoi(q.Get("diff"))
	}
	subjects, err := catalog.Subjects(r.Context(), h.DB)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var topics []catalog.Topic
	if f.SubjectID > 0 {
		if topics, err = catalog.Topics(r.Context(), h.DB, f.SubjectID); err != nil {
			h.fail(w, r, err)
			return
		}
		// after a subject change the old topic may belong to another subject: drop it
		if f.TopicID > 0 && !slices.ContainsFunc(topics, func(t catalog.Topic) bool { return t.ID == f.TopicID }) {
			f.TopicID = 0
		}
	}
	rows, total, err := question.List(r.Context(), h.DB, f)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	pages := (total + f.PerPage - 1) / f.PerPage
	title := "Questions"
	if f.Status == "review" {
		title = "Review queue"
	}
	h.render(w, r, http.StatusOK, "questions", title, "questions", map[string]any{
		"Rows": rows, "Total": total, "F": f, "Subjects": subjects, "Topics": topics,
		"Page": f.Page, "Pages": pages, "From": (f.Page-1)*f.PerPage + 1, "To": (f.Page-1)*f.PerPage + len(rows),
		"Statuses": question.Statuses,
	})
}

func (h *Handler) questionBulk(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	var ids []int64
	for _, s := range r.Form["ids"] {
		if id, err := strconv.ParseInt(s, 10, 64); err == nil {
			ids = append(ids, id)
		}
	}
	back := "/admin/questions"
	if ref := r.FormValue("back"); strings.HasPrefix(ref, "/admin/questions") {
		back = ref
	}
	if len(ids) == 0 {
		h.redirect(w, r, back, "red", "Select at least one question.")
		return
	}
	status := r.FormValue("status")
	n, skipped, err := question.BulkStatus(r.Context(), h.DB, ids, status)
	if err != nil {
		h.redirect(w, r, back, "red", err.Error())
		return
	}
	if skipped > 0 {
		h.redirect(w, r, back, "red", fmt.Sprintf("%d question(s) marked %s. %d not published: set a difficulty first (filter: difficulty “Not set”).", n, status, skipped))
		return
	}
	h.redirect(w, r, back, "green", fmt.Sprintf("%d question(s) marked %s.", n, status))
}

type questionForm struct {
	ID          int64
	Q           *question.Question
	Subjects    []catalog.Subject
	Topics      []catalog.Topic
	SubjectID   int64
	TopicID     int64
	NewTopic    string
	Lang        string
	Stem        string
	Options     []string
	Correct     int
	Explanation string
	Difficulty  int
	Status      string
	ReviewNote  string
	Sources     []question.Source
	Errors      []string
	Versions    []question.VersionInfo
	Similar     []question.SimilarRow
	Statuses    []string
	NextReview  int64
}

// Live is the state the Alpine preview starts from.
func (f *questionForm) Live() map[string]any {
	return map[string]any{"lang": f.Lang, "stem": f.Stem, "opts": f.Options, "correct": f.Correct, "expl": f.Explanation}
}

func (h *Handler) loadFormLists(r *http.Request, f *questionForm) error {
	var err error
	if f.Subjects, err = catalog.Subjects(r.Context(), h.DB); err != nil {
		return err
	}
	if f.SubjectID == 0 && len(f.Subjects) > 0 {
		f.SubjectID = f.Subjects[0].ID
	}
	if f.Topics, err = catalog.Topics(r.Context(), h.DB, f.SubjectID); err != nil {
		return err
	}
	for len(f.Sources) < 2 || f.Sources[len(f.Sources)-1].Exam != "" {
		f.Sources = append(f.Sources, question.Source{})
	}
	f.Statuses = question.Statuses
	return nil
}

func (h *Handler) questionNew(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := &questionForm{Lang: "bn", Options: make([]string, question.NumOptions), Correct: -1, Status: "published"}
	if l := q.Get("lang"); l == "en" || l == "bn" {
		f.Lang = l
	}
	f.SubjectID, _ = strconv.ParseInt(q.Get("subject"), 10, 64)
	f.TopicID, _ = strconv.ParseInt(q.Get("topic"), 10, 64)
	if e := q.Get("exam"); e != "" {
		f.Sources = []question.Source{{Exam: e, Year: q.Get("year")}}
	}
	if err := h.loadFormLists(r, f); err != nil {
		h.fail(w, r, err)
		return
	}
	h.render(w, r, http.StatusOK, "question_edit", "New question", "new", f)
}

func (h *Handler) questionShow(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.notFound(w, r)
		return
	}
	q, err := question.Get(r.Context(), h.DB, id)
	if errors.Is(err, question.ErrNotFound) {
		h.notFound(w, r)
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	f := &questionForm{ID: id, Q: q, SubjectID: q.SubjectID, TopicID: q.TopicID, Lang: q.Lang, Stem: q.Stem,
		Correct: q.CorrectIndex(), Explanation: q.Explanation, Difficulty: q.Difficulty, Status: q.Status,
		ReviewNote: q.ReviewNote, Sources: q.Sources}
	for _, o := range q.Options {
		f.Options = append(f.Options, o.Body)
	}
	h.renderQuestion(w, r, http.StatusOK, f)
}

func (h *Handler) renderQuestion(w http.ResponseWriter, r *http.Request, status int, f *questionForm) {
	if err := h.loadFormLists(r, f); err != nil {
		h.fail(w, r, err)
		return
	}
	nav, title := "new", "New question"
	if f.ID > 0 {
		nav, title = "questions", fmt.Sprintf("Question #%d", f.ID)
		var err error
		if f.Versions, err = question.Versions(r.Context(), h.DB, f.ID); err != nil {
			h.fail(w, r, err)
			return
		}
		if f.Similar, err = question.Similar(r.Context(), h.DB, f.ID, f.Stem); err != nil {
			h.fail(w, r, err)
			return
		}
		_ = h.DB.QueryRow(r.Context(), `SELECT id FROM questions WHERE status = 'review' AND id > $1 ORDER BY id LIMIT 1`, f.ID).Scan(&f.NextReview)
	}
	h.render(w, r, status, "question_edit", title, nav, f)
}

// readQuestionForm parses the edit form. The topic is resolved by the caller.
func readQuestionForm(r *http.Request, id int64) (*questionForm, question.Input) {
	_ = r.ParseForm()
	f := &questionForm{
		ID: id, SubjectID: formInt64(r, "subject_id"), TopicID: formInt64(r, "topic_id"),
		NewTopic: strings.TrimSpace(r.FormValue("new_topic")), Lang: r.FormValue("lang"),
		Stem: r.FormValue("stem"), Correct: -1, Explanation: r.FormValue("explanation"),
		Difficulty: formInt(r, "difficulty"), Status: r.FormValue("status"), ReviewNote: r.FormValue("review_note"),
	}
	if c := r.FormValue("correct"); c != "" {
		f.Correct, _ = strconv.Atoi(c)
	}
	for i := range question.NumOptions {
		f.Options = append(f.Options, r.FormValue("opt"+strconv.Itoa(i)))
	}
	exams, years := r.Form["src_exam"], r.Form["src_year"]
	for i := range exams {
		s := question.Source{Exam: exams[i]}
		if i < len(years) {
			s.Year = years[i]
		}
		f.Sources = append(f.Sources, s)
	}
	in := question.Input{TopicID: f.TopicID, Lang: f.Lang, Stem: f.Stem, Options: slices.Clone(f.Options),
		Correct: f.Correct, Explanation: f.Explanation, Difficulty: f.Difficulty, Status: f.Status,
		ReviewNote: f.ReviewNote, Sources: slices.Clone(f.Sources)}
	return f, in
}

// resolveTopic validates the input and, when a new topic name was typed, creates it.
func (h *Handler) resolveTopic(r *http.Request, f *questionForm, in *question.Input) []string {
	if f.NewTopic != "" {
		in.TopicID = 1 // placeholder so Validate checks the rest
	}
	errs := in.Validate()
	if len(errs) > 0 {
		return errs
	}
	if f.NewTopic != "" {
		id, _, err := catalog.EnsureTopic(r.Context(), h.DB, f.SubjectID, f.NewTopic)
		if err != nil {
			return []string{err.Error()}
		}
		in.TopicID, f.TopicID, f.NewTopic = id, id, ""
	}
	return nil
}

func (h *Handler) questionCreate(w http.ResponseWriter, r *http.Request) {
	f, in := readQuestionForm(r, 0)
	in.UserID = auth.FromContext(r.Context()).ID
	if f.Errors = h.resolveTopic(r, f, &in); len(f.Errors) > 0 {
		h.renderQuestion(w, r, http.StatusUnprocessableEntity, f)
		return
	}
	if dup, err := question.FindDuplicate(r.Context(), h.DB, in.Stem, in.Options); err == nil && dup > 0 && r.FormValue("allow_dup") != "1" {
		f.Errors = []string{fmt.Sprintf("This question is already in the bank as #%d. Open it and add your source there, or tick “save anyway”.", dup)}
		h.renderQuestion(w, r, http.StatusUnprocessableEntity, f)
		return
	}
	var id int64
	err := pgx.BeginFunc(r.Context(), h.DB, func(tx pgx.Tx) error {
		var err error
		id, err = question.Create(r.Context(), tx, in)
		return err
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	msg := fmt.Sprintf("Question #%d saved (%s).", id, in.Status)
	if r.FormValue("then") == "new" {
		next := fmt.Sprintf("/admin/questions/new?subject=%d&topic=%d&lang=%s", f.SubjectID, in.TopicID, in.Lang)
		if len(in.Sources) > 0 {
			next += "&exam=" + urlq(in.Sources[0].Exam) + "&year=" + urlq(in.Sources[0].Year)
		}
		h.redirect(w, r, next, "green", msg+" Add the next one.")
		return
	}
	h.redirect(w, r, fmt.Sprintf("/admin/questions/%d", id), "green", msg)
}

func (h *Handler) questionSave(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.notFound(w, r)
		return
	}
	f, in := readQuestionForm(r, id)
	in.UserID = auth.FromContext(r.Context()).ID
	if f.Errors = h.resolveTopic(r, f, &in); len(f.Errors) > 0 {
		q, err := question.Get(r.Context(), h.DB, id)
		if err != nil {
			h.notFound(w, r)
			return
		}
		f.Q = q
		h.renderQuestion(w, r, http.StatusUnprocessableEntity, f)
		return
	}
	before, err := question.Get(r.Context(), h.DB, id)
	if err != nil {
		h.notFound(w, r)
		return
	}
	v, err := question.Update(r.Context(), h.DB, id, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	msg := "Saved."
	if v != before.Version {
		msg = fmt.Sprintf("Saved as version %d. Old attempts keep version %d.", v, before.Version)
	}
	if r.FormValue("then") == "next" {
		var next int64
		_ = h.DB.QueryRow(r.Context(), `SELECT id FROM questions WHERE status = 'review' AND id > $1 ORDER BY id LIMIT 1`, id).Scan(&next)
		if next > 0 {
			h.redirect(w, r, fmt.Sprintf("/admin/questions/%d", next), "green", msg+" Next in the review queue.")
			return
		}
		h.redirect(w, r, "/admin/questions?status=review", "green", msg+" Review queue is clear.")
		return
	}
	h.redirect(w, r, fmt.Sprintf("/admin/questions/%d", id), "green", msg)
}

func (h *Handler) questionStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.notFound(w, r)
		return
	}
	status := r.FormValue("status")
	if err := question.SetStatus(r.Context(), h.DB, id, status); err != nil {
		h.redirect(w, r, fmt.Sprintf("/admin/questions/%d", id), "red", err.Error())
		return
	}
	h.redirect(w, r, fmt.Sprintf("/admin/questions/%d", id), "green", "Status changed to "+status+".")
}

// topicOptions returns <option>s for the topic select (htmx swap).
func (h *Handler) topicOptions(w http.ResponseWriter, r *http.Request) {
	sid, _ := strconv.ParseInt(r.URL.Query().Get("subject_id"), 10, 64)
	if sid == 0 {
		sid, _ = strconv.ParseInt(r.URL.Query().Get("subject"), 10, 64)
	}
	topics, err := catalog.Topics(r.Context(), h.DB, sid)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.URL.Query().Get("any") == "1" {
		_, _ = io.WriteString(w, `<option value="">All topics</option>`)
	} else if len(topics) == 0 {
		_, _ = io.WriteString(w, `<option value="">No topics yet: type a new one →</option>`)
	}
	for _, t := range topics {
		fmt.Fprintf(w, `<option value="%d">%s</option>`, t.ID, template.HTMLEscapeString(t.Name))
	}
}

// ── import ─────────────────────────────────────────────────────────────

func (h *Handler) importPage(w http.ResponseWriter, r *http.Request) {
	recent, err := h.Ingest.Recent(r.Context(), 15)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	subjects, err := catalog.Subjects(r.Context(), h.DB)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.render(w, r, http.StatusOK, "import", "Import questions", "import", map[string]any{"Recent": recent, "Subjects": subjects})
}

func (h *Handler) importUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, ingest.MaxBytes+1<<20)
	if err := r.ParseMultipartForm(ingest.MaxBytes); err != nil {
		h.redirect(w, r, "/admin/import", "red", "Upload failed: "+err.Error())
		return
	}
	var raw []byte
	name, format := "pasted.csv", ""
	if file, hdr, err := r.FormFile("file"); err == nil {
		defer file.Close()
		raw, err = io.ReadAll(file)
		if err != nil {
			h.redirect(w, r, "/admin/import", "red", "Could not read the file: "+err.Error())
			return
		}
		name = filepath.Base(hdr.Filename)
		switch strings.ToLower(filepath.Ext(name)) {
		case ".json":
			format = "json"
		case ".csv", ".txt":
			format = "csv"
		default:
			h.redirect(w, r, "/admin/import", "red", "Upload a .csv or .json file.")
			return
		}
	} else if p := strings.TrimSpace(r.FormValue("paste")); p != "" {
		raw = []byte(p)
		if p[0] == '[' || p[0] == '{' {
			name = "pasted.json"
		}
	} else {
		h.redirect(w, r, "/admin/import", "red", "Choose a file or paste some rows first.")
		return
	}
	opt := ingest.Options{Publish: r.FormValue("publish") == "1", CreateTopics: r.FormValue("create_topics") == "1"}
	id, err := h.Ingest.Preview(r.Context(), name, format, raw, opt, auth.FromContext(r.Context()).ID)
	if err != nil {
		h.redirect(w, r, "/admin/import", "red", err.Error())
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/admin/import/%d", id), http.StatusSeeOther)
}

func (h *Handler) importShow(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.notFound(w, r)
		return
	}
	im, err := h.Ingest.Get(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		h.notFound(w, r)
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	show := r.URL.Query().Get("show")
	var rows []ingest.Result
	for _, res := range im.Results {
		if show == "" || res.Status == show || (show == "warn" && len(res.Warnings) > 0) {
			rows = append(rows, res)
		}
	}
	h.render(w, r, http.StatusOK, "import_show", fmt.Sprintf("Import #%d", id), "import", map[string]any{
		"I": im, "C": im.Counts(), "NewTopics": im.NewTopics(), "Rows": rows, "Show": show})
}

func (h *Handler) importCommit(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.notFound(w, r)
		return
	}
	im, err := h.Ingest.Commit(r.Context(), id, auth.FromContext(r.Context()).ID)
	if err != nil {
		h.redirect(w, r, fmt.Sprintf("/admin/import/%d", id), "red", "Import failed, nothing was saved: "+err.Error())
		return
	}
	h.redirect(w, r, fmt.Sprintf("/admin/import/%d", id), "green",
		fmt.Sprintf("Imported: %d new, %d linked, %d skipped, %d with errors.", im.Inserted, im.Linked, im.Skipped, im.Failed))
}

func (h *Handler) importDiscard(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.notFound(w, r)
		return
	}
	if err := h.Ingest.Discard(r.Context(), id); err != nil {
		h.fail(w, r, err)
		return
	}
	h.redirect(w, r, "/admin/import", "", "Import discarded.")
}

const templateCSV = "\ufeffsubject,topic,lang,source,year,question,a,b,c,d,answer,difficulty,note,explanation\n" +
	"GK,National Symbols & Firsts,bn,BCS Prelim,44th,বাংলাদেশের জাতীয় ফুল কোনটি?,শাপলা,গোলাপ,শিমুল,পদ্ম,A,1,,\n" +
	"Math,Percentage,en,Model test,,\"If 15% of a number is 45, what is the number?\",250,300,350,675,B,1,,\n"

func (h *Handler) importTemplate(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="shothik_questions_template.csv"`)
	_, _ = io.WriteString(w, templateCSV)
}

// ── catalog ────────────────────────────────────────────────────────────

func (h *Handler) catalogPage(w http.ResponseWriter, r *http.Request) {
	tree, err := catalog.Tree(r.Context(), h.DB)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.render(w, r, http.StatusOK, "catalog", "Subjects & topics", "catalog", map[string]any{"Tree": tree})
}

func (h *Handler) subjectAdd(w http.ResponseWriter, r *http.Request) {
	if err := catalog.AddSubject(r.Context(), h.DB, r.FormValue("name"), r.FormValue("name_bn")); err != nil {
		h.redirect(w, r, "/admin/catalog", "red", err.Error())
		return
	}
	h.redirect(w, r, "/admin/catalog", "green", "Subject added.")
}

func (h *Handler) subjectRename(w http.ResponseWriter, r *http.Request) {
	id, _ := pathID(r)
	if err := catalog.RenameSubject(r.Context(), h.DB, id, r.FormValue("name"), r.FormValue("name_bn")); err != nil {
		h.redirect(w, r, "/admin/catalog", "red", err.Error())
		return
	}
	h.redirect(w, r, "/admin/catalog", "green", "Subject renamed.")
}

func (h *Handler) topicAdd(w http.ResponseWriter, r *http.Request) {
	sid := formInt64(r, "subject_id")
	if err := catalog.AddTopic(r.Context(), h.DB, sid, r.FormValue("name")); err != nil {
		h.redirect(w, r, fmt.Sprintf("/admin/catalog#s%d", sid), "red", err.Error())
		return
	}
	h.redirect(w, r, fmt.Sprintf("/admin/catalog#s%d", sid), "green", "Topic added.")
}

func (h *Handler) topicEdit(w http.ResponseWriter, r *http.Request) {
	id, _ := pathID(r)
	back := fmt.Sprintf("/admin/catalog#s%d", formInt64(r, "subject_id"))
	var err error
	var msg string
	switch r.FormValue("action") {
	case "rename":
		err, msg = catalog.RenameTopic(r.Context(), h.DB, id, r.FormValue("name")), "Topic renamed."
	case "merge":
		err, msg = catalog.MergeTopic(r.Context(), h.DB, id, formInt64(r, "into")), "Topics merged."
	case "delete":
		err, msg = catalog.DeleteTopic(r.Context(), h.DB, id), "Topic deleted."
	default:
		err = errors.New("unknown action")
	}
	if err != nil {
		h.redirect(w, r, back, "red", err.Error())
		return
	}
	h.redirect(w, r, back, "green", msg)
}

// ── users ──────────────────────────────────────────────────────────────

func (h *Handler) usersPage(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(r.Context(), `
		SELECT u.id, coalesce(u.email,''), coalesce(u.phone,''), u.name, u.role, u.disabled, u.last_seen_at, u.created_at,
		       (SELECT count(*) FROM attempts a WHERE a.user_id = u.id),
		       (SELECT count(*) FROM questions q WHERE q.created_by = u.id)
		FROM users u ORDER BY CASE u.role WHEN 'admin' THEN 0 WHEN 'editor' THEN 1 WHEN 'reviewer' THEN 2 ELSE 3 END, u.id`)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	type userRow struct {
		auth.User
		Attempts, Questions int
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (userRow, error) {
		var u userRow
		err := r.Scan(&u.ID, &u.Email, &u.Phone, &u.Name, &u.Role, &u.Disabled, &u.LastSeen, &u.CreatedAt, &u.Attempts, &u.Questions)
		return u, err
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.render(w, r, http.StatusOK, "users", "Users", "users", map[string]any{"Users": list, "Roles": auth.Roles})
}

func (h *Handler) userCreate(w http.ResponseWriter, r *http.Request) {
	_, err := h.Auth.CreateStaff(r.Context(), r.FormValue("email"), r.FormValue("name"), r.FormValue("password"), r.FormValue("role"))
	if err != nil {
		h.redirect(w, r, "/admin/users", "red", err.Error())
		return
	}
	h.redirect(w, r, "/admin/users", "green", "Staff account saved. Share the password with them privately.")
}

func (h *Handler) userUpdate(w http.ResponseWriter, r *http.Request) {
	id, _ := pathID(r)
	me := auth.FromContext(r.Context())
	if r.FormValue("action") == "password" {
		if err := h.Auth.SetPassword(r.Context(), id, r.FormValue("password")); err != nil {
			h.redirect(w, r, "/admin/users", "red", err.Error())
			return
		}
		h.redirect(w, r, "/admin/users", "green", "Password changed and the user's other sessions were signed out. Share the new password privately.")
		return
	}
	if id == me.ID {
		h.redirect(w, r, "/admin/users", "red", "You can't change your own role or disable yourself.")
		return
	}
	var err error
	switch r.FormValue("action") {
	case "role":
		role := r.FormValue("role")
		if !slices.Contains(auth.Roles, role) {
			err = errors.New("unknown role")
			break
		}
		_, err = h.DB.Exec(r.Context(), `UPDATE users SET role = $2 WHERE id = $1`, id, role)
	case "disable":
		_, err = h.DB.Exec(r.Context(), `UPDATE users SET disabled = NOT disabled WHERE id = $1`, id)
		if err == nil {
			_, err = h.DB.Exec(r.Context(), `DELETE FROM sessions WHERE user_id = $1`, id)
		}
	default:
		err = errors.New("unknown action")
	}
	if err != nil {
		h.redirect(w, r, "/admin/users", "red", err.Error())
		return
	}
	h.redirect(w, r, "/admin/users", "green", "User updated.")
}

func urlq(s string) string { return strings.ReplaceAll(template.URLQueryEscaper(s), "+", "%20") }
