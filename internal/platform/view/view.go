// Package view renders html/template pages and holds the helpers shared by
// the admin portal and the student app: icons, formatting and flash messages.
package view

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"shothik/internal/question"
)

// Renderer parses template sets from FS and caches them unless Reload is set.
type Renderer struct {
	FS     fs.FS
	Reload bool // re-read templates on every request (dev)
	Funcs  template.FuncMap

	mu    sync.Mutex
	cache map[string]*template.Template
}

// Render executes the first file of files (the layout) with data.
func (r *Renderer) Render(w http.ResponseWriter, status int, files []string, data any) error {
	return r.RenderWith(w, status, files, data, nil)
}

// RenderWith is Render with per-request template functions (for example the
// translation functions t, tf and isbn for the visitor's language) replacing
// the defaults. The cached template set is cloned, so requests don't interfere.
func (r *Renderer) RenderWith(w http.ResponseWriter, status int, files []string, data any, funcs template.FuncMap) error {
	key := strings.Join(files, "|")
	r.mu.Lock()
	t, ok := r.cache[key]
	if !ok || r.Reload {
		var err error
		t, err = template.New(path.Base(files[0])).Funcs(Funcs).Funcs(r.Funcs).ParseFS(r.FS, files...)
		if err != nil {
			r.mu.Unlock()
			return err
		}
		if r.cache == nil {
			r.cache = map[string]*template.Template{}
		}
		r.cache[key] = t
	}
	r.mu.Unlock()
	if len(funcs) > 0 {
		c, err := t.Clone()
		if err != nil {
			return err
		}
		t = c.Funcs(funcs)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, err := buf.WriteTo(w)
	return err
}

// ── flash messages (one-shot toast after a redirect) ──────────────────

const flashCookie = "shothik_flash"

type Flash struct {
	Kind string // "" | green | red | blue
	Msg  string
}

func SetFlash(w http.ResponseWriter, secure bool, kind, msg string) {
	http.SetCookie(w, &http.Cookie{Name: flashCookie, Value: url.QueryEscape(kind + "|" + msg),
		Path: "/", MaxAge: 60, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: secure})
}

func TakeFlash(w http.ResponseWriter, r *http.Request) *Flash {
	c, err := r.Cookie(flashCookie)
	if err != nil {
		return nil
	}
	http.SetCookie(w, &http.Cookie{Name: flashCookie, Value: "", Path: "/", MaxAge: -1})
	v, err := url.QueryUnescape(c.Value)
	if err != nil {
		return nil
	}
	kind, msg, _ := strings.Cut(v, "|")
	if msg == "" {
		return nil
	}
	return &Flash{Kind: kind, Msg: msg}
}

// ── template functions ────────────────────────────────────────────────

var bdTime = time.FixedZone("Asia/Dhaka", 6*3600)

var Funcs = template.FuncMap{
	"icon":   Icon,
	"letter": question.Letter,
	"bn":     question.HasBangla,
	"trunc": func(s string, n int) string {
		r := []rune(strings.Join(strings.Fields(s), " "))
		if len(r) <= n {
			return string(r)
		}
		return string(r[:n-1]) + "…"
	},
	"ago":  Ago,
	"date": func(t time.Time) string { return t.Local().Format("2 Jan 2006, 15:04") },
	"day":  func(t time.Time) string { return t.Format("2 Jan") },
	// bdt: a moment in Bangladesh time, whatever the server's time zone is
	"bdt": func(t time.Time) string { return t.In(bdTime).Format("2 Jan 2006, 3:04 PM") },
	// English versions; student pages replace them with i18n.When / i18n.Clock in the visitor's language
	"when":  func(t time.Time) string { return t.In(bdTime).Format("2 Jan, 3:04 PM") },
	"clock": func(t time.Time) string { return t.In(bdTime).Format("3:04 PM") },
	"add":   func(a, b int) int { return a + b },
	"sub":   func(a, b int) int { return a - b },
	"pct": func(a, b int) int {
		if b <= 0 {
			return 0
		}
		return a * 100 / b
	},
	"num": func(n int) string {
		s := strconv.Itoa(n)
		for i := len(s) - 3; i > 0; i -= 3 {
			s = s[:i] + "," + s[i:]
		}
		return s
	},
	"marks": FormatMarks,
	"json": func(v any) (string, error) {
		b, err := json.Marshal(v)
		return string(b), err
	},
	"seq": func(n int) []int {
		s := make([]int, n)
		for i := range s {
			s[i] = i
		}
		return s
	},
	"statusClass": func(s string) string {
		switch s {
		case "published":
			return "green"
		case "review":
			return "hl"
		case "retired":
			return "red"
		}
		return "dashed"
	},
	"diffLabel": func(d int) string {
		switch d {
		case 1:
			return "Easy"
		case 2:
			return "Medium"
		case 3:
			return "Hard"
		}
		return "—"
	},
	"withQuery": func(q url.Values, kv ...any) string {
		c := url.Values{}
		for k, v := range q {
			c[k] = v
		}
		for i := 0; i+1 < len(kv); i += 2 {
			k, v := fmt.Sprint(kv[i]), fmt.Sprint(kv[i+1])
			if v == "" {
				c.Del(k)
			} else {
				c.Set(k, v)
			}
		}
		if len(c) == 0 {
			return "?"
		}
		return "?" + c.Encode()
	},
	"dict": func(kv ...any) map[string]any {
		m := map[string]any{}
		for i := 0; i+1 < len(kv); i += 2 {
			m[fmt.Sprint(kv[i])] = kv[i+1]
		}
		return m
	},
	"eq64": func(a, b int64) bool { return a == b },
	"i64":  func(n int) int64 { return int64(n) },
	// translation defaults (English); the student app replaces them per request
	"t":        func(s string) string { return s },
	"tf":       func(s string, a ...any) string { return fmt.Sprintf(s, a...) },
	"isbn":     func() bool { return false },
	"n":        func(v any) string { return fmt.Sprint(v) }, // numbers; Bangla digits in the student app
	"longdate": func(t time.Time) string { return t.Format("2 Jan 2006") },
	"subj":     func(s string) string { return s },
	"str":      func(v any) string { return fmt.Sprint(v) },
	"lower":    strings.ToLower,
	"mins": func(sec int) string {
		if sec <= 0 {
			return "untimed"
		}
		return strconv.Itoa(sec/60) + " min"
	},
	"duration": func(ms int64) string {
		d := time.Duration(ms) * time.Millisecond
		if d < time.Minute {
			return fmt.Sprintf("%ds", int(d.Seconds()))
		}
		return fmt.Sprintf("%dm %02ds", int(d.Minutes()), int(d.Seconds())%60)
	},
}

// FormatMarks prints a mark like 62.25 or 40 without trailing zeros.
func FormatMarks(v float64) string {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "-0" {
		s = "0"
	}
	return s
}

func Ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
	return t.Local().Format("2 Jan 2006")
}
