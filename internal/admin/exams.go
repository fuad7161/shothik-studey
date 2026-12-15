package admin

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"shothik/internal/auth"
	"shothik/internal/catalog"
	"shothik/internal/exam"
	"shothik/internal/prep"
)

func (h *Handler) examList(w http.ResponseWriter, r *http.Request) {
	list, err := h.Exams.ListAll(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	recent, err := h.Exams.History(r.Context(), 0, 0, 12)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.render(w, r, http.StatusOK, "exams", "Exams", "exams", map[string]any{"Exams": list, "Recent": recent})
}

type examForm struct {
	Spec     exam.Spec
	Opens    string // datetime-local values, Bangladesh time
	Closes   string
	Source   string // "exam|year"
	Errors   []string
	Sources  []exam.SourceOption
	Subjects []catalog.Subject
	Topics   []catalog.Topic
	Modes    map[string]string
}

func (h *Handler) examFormLists(r *http.Request, f *examForm) error {
	var err error
	if f.Sources, err = h.Exams.SourceOptions(r.Context()); err != nil {
		return err
	}
	if f.Subjects, err = catalog.Subjects(r.Context(), h.DB); err != nil {
		return err
	}
	if f.Spec.SubjectID > 0 {
		if f.Topics, err = catalog.Topics(r.Context(), h.DB, f.Spec.SubjectID); err != nil {
			return err
		}
	}
	f.Modes = exam.Modes
	return nil
}

func (h *Handler) examNew(w http.ResponseWriter, r *http.Request) {
	f := &examForm{Spec: exam.Spec{Mode: "mock", DurationMin: 30, NegativeMark: 0.25, Count: 50, Shuffle: true, Publish: true}}
	if err := h.examFormLists(r, f); err != nil {
		h.fail(w, r, err)
		return
	}
	h.render(w, r, http.StatusOK, "exam_new", "New exam", "exams", f)
}

func (h *Handler) examCreate(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	neg, _ := strconv.ParseFloat(strings.TrimSpace(r.FormValue("negative_mark")), 64)
	pass, _ := strconv.ParseFloat(strings.TrimSpace(r.FormValue("pass_mark")), 64)
	f := &examForm{Source: r.FormValue("source"), Spec: exam.Spec{
		Title: r.FormValue("title"), Description: r.FormValue("description"), Mode: r.FormValue("mode"),
		DurationMin: formInt(r, "duration"), NegativeMark: neg, PassMark: pass,
		Publish: r.FormValue("publish") == "1", Shuffle: r.FormValue("shuffle") == "1",
		SubjectID: formInt64(r, "subject_id"), TopicID: formInt64(r, "topic_id"), Count: formInt(r, "count"),
	}}
	f.Spec.Global = r.FormValue("global") == "1"
	f.Opens, f.Closes = r.FormValue("starts_at"), r.FormValue("ends_at")
	for _, w := range []struct {
		in  string
		out **time.Time
		lbl string
	}{{f.Opens, &f.Spec.StartsAt, "opening"}, {f.Closes, &f.Spec.EndsAt, "closing"}} {
		if strings.TrimSpace(w.in) == "" {
			continue
		}
		t, err := time.ParseInLocation("2006-01-02T15:04", strings.TrimSpace(w.in), prep.Dhaka)
		if err != nil {
			f.Errors = append(f.Errors, "the "+w.lbl+" time isn't valid")
			continue
		}
		*w.out = &t
	}
	if r.FormValue("pick") == "source" {
		exm, yr, _ := strings.Cut(f.Source, "|")
		if exm == "" {
			f.Errors = []string{"choose a past paper"}
		}
		f.Spec.SourceExam, f.Spec.SourceYear = exm, yr
	}
	if len(f.Errors) == 0 {
		id, err := h.Exams.Create(r.Context(), f.Spec, auth.FromContext(r.Context()).ID)
		if err == nil {
			e, _ := h.Exams.Get(r.Context(), id)
			msg := "Exam created."
			if e != nil {
				msg = fmt.Sprintf("Exam created with %d questions.", e.Questions)
			}
			h.redirect(w, r, fmt.Sprintf("/admin/exams/%d", id), "green", msg)
			return
		}
		f.Errors = []string{err.Error()}
	}
	if err := h.examFormLists(r, f); err != nil {
		h.fail(w, r, err)
		return
	}
	h.render(w, r, http.StatusUnprocessableEntity, "exam_new", "New exam", "exams", f)
}

func (h *Handler) examShow(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.notFound(w, r)
		return
	}
	e, err := h.Exams.Get(r.Context(), id)
	if errors.Is(err, exam.ErrNotFound) {
		h.notFound(w, r)
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	qs, err := h.Exams.Questions(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	attempts, err := h.Exams.History(r.Context(), 0, id, 100)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.render(w, r, http.StatusOK, "exam_show", e.Title, "exams", map[string]any{"E": e, "Questions": qs, "Attempts": attempts})
}

func (h *Handler) examAction(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.notFound(w, r)
		return
	}
	back := fmt.Sprintf("/admin/exams/%d", id)
	var err error
	msg := ""
	switch r.FormValue("action") {
	case "publish":
		err, msg = h.Exams.SetPublished(r.Context(), id, true), "Published: students can see it now."
	case "unpublish":
		err, msg = h.Exams.SetPublished(r.Context(), id, false), "Unpublished: hidden from students."
	case "delete":
		if err = h.Exams.Delete(r.Context(), id); err == nil {
			h.redirect(w, r, "/admin/exams", "green", "Exam deleted.")
			return
		}
	default:
		err = errors.New("unknown action")
	}
	if err != nil {
		h.redirect(w, r, back, "red", err.Error())
		return
	}
	h.redirect(w, r, back, "green", msg)
}
