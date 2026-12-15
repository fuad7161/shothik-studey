package admin

import (
	"net/http"

	"shothik/internal/written"
)

// Written-exam questions: list, review and retire. Questions come in with
// `make import-written` (content/WRITTEN_FORMAT.md); rows with a note land in review.
func (h *Handler) writtenList(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	q := r.URL.Query().Get("q")
	list, counts, err := h.Written.AdminList(r.Context(), status, q, 300)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.render(w, r, http.StatusOK, "written", "Written questions", "written", map[string]any{
		"List": list, "Counts": counts, "Status": status, "Q": q, "Kinds": written.KindLabels})
}

func (h *Handler) writtenStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := h.Written.SetStatus(r.Context(), id, r.FormValue("status")); err != nil {
		h.fail(w, r, err)
		return
	}
	back := r.FormValue("back")
	if back == "" || back[0] != '/' {
		back = "/admin/written"
	}
	h.redirect(w, r, back, "green", "Saved.")
}
