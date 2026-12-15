package admin

import (
	"net/http"
	"strings"
	"time"

	"shothik/content"
	"shothik/internal/auth"
	"shothik/internal/prep"
)

// Upcoming exam dates, copied by staff from official circulars. Students see
// them on /prep and the exam's prep page.

type eventForm struct {
	E      prep.Event
	Start  string
	End    string
	Error  string
	List   []prep.Event
	Exams  []content.Exam
	Kinds  []string
	Labels map[string]string
	Today  string
}

func (h *Handler) renderEvents(w http.ResponseWriter, r *http.Request, status int, f *eventForm) {
	list, err := h.Prep.All(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	f.List, f.Exams, f.Kinds, f.Labels = list, content.Exams(), prep.Kinds, prep.KindLabels
	f.Today = time.Now().In(prep.Dhaka).Format(time.DateOnly)
	h.render(w, r, status, "events", "Upcoming dates", "events", f)
}

func (h *Handler) eventList(w http.ResponseWriter, r *http.Request) {
	h.renderEvents(w, r, http.StatusOK, &eventForm{E: prep.Event{Kind: "exam", ExamKey: r.URL.Query().Get("exam")}})
}

func parseDay(s string) (time.Time, bool) {
	t, err := time.Parse(time.DateOnly, strings.TrimSpace(s))
	return t, err == nil
}

func (h *Handler) eventCreate(w http.ResponseWriter, r *http.Request) {
	f := &eventForm{Start: r.FormValue("starts_on"), End: r.FormValue("ends_on"), E: prep.Event{
		ExamKey: r.FormValue("exam_key"), Kind: r.FormValue("kind"), Title: r.FormValue("title"),
		TitleBn: r.FormValue("title_bn"), Link: r.FormValue("link"), Note: r.FormValue("note"),
	}}
	if t, ok := parseDay(f.Start); ok {
		f.E.StartsOn = t
	}
	if strings.TrimSpace(f.End) != "" {
		t, ok := parseDay(f.End)
		if !ok {
			f.Error = "the end date isn't a valid date"
		}
		f.E.EndsOn = &t
	}
	known := func(k string) bool { _, ok := content.ExamByKey(k); return ok }
	if f.Error == "" {
		if err := f.E.Validate(known); err != nil {
			f.Error = err.Error()
		}
	}
	if f.Error != "" {
		h.renderEvents(w, r, http.StatusUnprocessableEntity, f)
		return
	}
	if err := h.Prep.Create(r.Context(), f.E, auth.FromContext(r.Context()).ID); err != nil {
		h.fail(w, r, err)
		return
	}
	h.redirect(w, r, "/admin/events", "green", "Date added: students see it on the exam's prep page.")
}

func (h *Handler) eventDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := h.Prep.Delete(r.Context(), id); err != nil {
		h.fail(w, r, err)
		return
	}
	h.redirect(w, r, "/admin/events", "", "Date removed.")
}
