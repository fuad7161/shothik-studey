package httpx

import (
	"fmt"
	"io"
	"net/http"
	"runtime"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// Metrics counts requests and their latency and writes them, with Go runtime
// numbers and anything added by Extra, in the Prometheus text format. It has
// no dependencies; scrape GET /metrics.
type Metrics struct {
	start time.Time
	mu    sync.Mutex
	reqs  map[[2]string]uint64 // method, status → count
	hist  [len(buckets) + 1]atomic.Uint64
	sum   atomic.Uint64 // microseconds
	// Extra writes more metrics (database pool, …) in the same format.
	Extra func(w io.Writer)
}

// buckets are the latency histogram bounds, in seconds.
var buckets = [...]float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10}

func NewMetrics() *Metrics { return &Metrics{start: time.Now(), reqs: map[[2]string]uint64{}} }

// Middleware records every request.
func (m *Metrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		d := time.Since(t)
		m.observe(r.Method, sw.status, d)
	})
}

func (m *Metrics) observe(method string, status int, d time.Duration) {
	switch method { // keep label values to a known set
	case http.MethodGet, http.MethodPost, http.MethodHead:
	default:
		method = "OTHER"
	}
	m.mu.Lock()
	m.reqs[[2]string{method, strconv.Itoa(status)}]++
	m.mu.Unlock()
	s := d.Seconds()
	i := sort.SearchFloat64s(buckets[:], s)
	m.hist[i].Add(1)
	m.sum.Add(uint64(d.Microseconds()))
}

// Write prints every metric.
func (m *Metrics) Write(w io.Writer) {
	fmt.Fprintln(w, "# HELP shothik_http_requests_total HTTP requests by method and status.")
	fmt.Fprintln(w, "# TYPE shothik_http_requests_total counter")
	m.mu.Lock()
	keys := make([][2]string, 0, len(m.reqs))
	for k := range m.reqs {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i][0]+keys[i][1] < keys[j][0]+keys[j][1] })
	for _, k := range keys {
		fmt.Fprintf(w, "shothik_http_requests_total{method=%q,status=%q} %d\n", k[0], k[1], m.reqs[k])
	}
	m.mu.Unlock()

	fmt.Fprintln(w, "# HELP shothik_http_request_duration_seconds Time to serve a request.")
	fmt.Fprintln(w, "# TYPE shothik_http_request_duration_seconds histogram")
	var cum uint64
	for i, b := range buckets {
		cum += m.hist[i].Load()
		fmt.Fprintf(w, "shothik_http_request_duration_seconds_bucket{le=%q} %d\n", strconv.FormatFloat(b, 'f', -1, 64), cum)
	}
	cum += m.hist[len(buckets)].Load()
	fmt.Fprintf(w, "shothik_http_request_duration_seconds_bucket{le=\"+Inf\"} %d\n", cum)
	fmt.Fprintf(w, "shothik_http_request_duration_seconds_sum %g\n", float64(m.sum.Load())/1e6)
	fmt.Fprintf(w, "shothik_http_request_duration_seconds_count %d\n", cum)

	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	gauge(w, "shothik_uptime_seconds", "Seconds since the server started.", time.Since(m.start).Seconds())
	gauge(w, "go_goroutines", "Goroutines that currently exist.", float64(runtime.NumGoroutine()))
	gauge(w, "go_memstats_heap_alloc_bytes", "Heap bytes allocated and in use.", float64(ms.HeapAlloc))
	gauge(w, "go_memstats_sys_bytes", "Bytes obtained from the OS.", float64(ms.Sys))
	fmt.Fprintln(w, "# HELP go_gc_cycles_total Completed GC cycles.\n# TYPE go_gc_cycles_total counter")
	fmt.Fprintf(w, "go_gc_cycles_total %d\n", ms.NumGC)
	if m.Extra != nil {
		m.Extra(w)
	}
}

// gauge writes one gauge with its HELP and TYPE lines.
func gauge(w io.Writer, name, help string, v float64) {
	fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s gauge\n%s %g\n", name, help, name, name, v)
}

// Gauge is gauge for Extra functions outside this package.
func Gauge(w io.Writer, name, help string, v float64) { gauge(w, name, help, v) }

// Handler serves the metrics. allow decides who may read them.
func (m *Metrics) Handler(allow func(*http.Request) bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allow(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		m.Write(w)
	})
}
