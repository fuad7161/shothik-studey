package httpx

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMetrics(t *testing.T) {
	m := NewMetrics()
	h := m.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.NotFound(w, r)
		}
	}))
	for _, p := range []string{"/", "/", "/missing"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", p, nil))
	}
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("PATCH", "/", nil))

	rec := httptest.NewRecorder()
	m.Handler(func(*http.Request) bool { return true }).ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	out := rec.Body.String()
	for _, want := range []string{
		`shothik_http_requests_total{method="GET",status="200"} 2`,
		`shothik_http_requests_total{method="GET",status="404"} 1`,
		`shothik_http_requests_total{method="OTHER",status="200"} 1`,
		`shothik_http_request_duration_seconds_bucket{le="+Inf"} 4`,
		`shothik_http_request_duration_seconds_count 4`,
		"go_goroutines ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}

	rec = httptest.NewRecorder()
	m.Handler(func(*http.Request) bool { return false }).ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	if rec.Code != http.StatusForbidden {
		t.Errorf("denied scrape: got %d, want 403", rec.Code)
	}
}
