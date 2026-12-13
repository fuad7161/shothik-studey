// Package i18n translates the student site's own text (menus, buttons,
// messages) into Bangla. Questions and explanations are never translated.
//
// Keys are the English text itself: {{t "My results"}} prints the English in
// English mode and bn["My results"] in Bangla mode. A missing translation
// falls back to the English, and i18n_test.go fails if a key used in a
// template has no Bangla entry.
package i18n

import (
	"fmt"
	"html/template"
	"net/http"
	"time"
)

const (
	EN     = "en"
	BN     = "bn"
	Cookie = "shothik_lang"
)

// FromRequest returns the visitor's language: the cookie, else English.
func FromRequest(r *http.Request) string {
	if c, err := r.Cookie(Cookie); err == nil && c.Value == BN {
		return BN
	}
	return EN
}

// Set remembers the language for a year.
func Set(w http.ResponseWriter, lang string, secure bool) {
	if lang != BN {
		lang = EN
	}
	http.SetCookie(w, &http.Cookie{Name: Cookie, Value: lang, Path: "/", MaxAge: 365 * 24 * 3600,
		HttpOnly: false, SameSite: http.SameSiteLaxMode, Secure: secure})
}

// T translates s (the English text) into lang.
func T(lang, s string) string {
	if lang == BN {
		if v, ok := bn[s]; ok {
			return v
		}
	}
	return s
}

// Tf translates a format string, then fills it in like fmt.Sprintf.
func Tf(lang, s string, a ...any) string { return fmt.Sprintf(T(lang, s), a...) }

// JS returns the strings the browser scripts need, for window.I18N
// (nil in English: the scripts fall back to the English text).
func JS(lang string) map[string]string {
	if lang != BN {
		return nil
	}
	m := make(map[string]string, len(jsKeys))
	for _, k := range jsKeys {
		if v, ok := bn[k]; ok {
			m[k] = v
		}
	}
	return m
}

// Funcs are the per-request template functions for lang.
func Funcs(lang string) template.FuncMap {
	return template.FuncMap{
		"t":        func(s string) string { return T(lang, s) },
		"tf":       func(s string, a ...any) string { return Tf(lang, s, a...) },
		"isbn":     func() bool { return lang == BN },
		"ago":      func(t time.Time) string { return Ago(lang, t) },
		"mins":     func(sec int) string { return Mins(lang, sec) },
		"duration": func(ms int64) string { return Duration(lang, ms) },
	}
}

// Ago is a short relative time ("5m ago" / "৫ মিনিট আগে").
func Ago(lang string, t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return T(lang, "just now")
	case d < time.Hour:
		return Tf(lang, "%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return Tf(lang, "%dh ago", int(d.Hours()))
	case d < 30*24*time.Hour:
		return Tf(lang, "%dd ago", int(d.Hours()/24))
	}
	return t.Local().Format("2 Jan 2006")
}

// Mins prints an exam length.
func Mins(lang string, sec int) string {
	if sec <= 0 {
		return T(lang, "untimed")
	}
	return Tf(lang, "%d min", sec/60)
}

// Duration prints time spent.
func Duration(lang string, ms int64) string {
	d := time.Duration(ms) * time.Millisecond
	if d < time.Minute {
		return Tf(lang, "%ds", int(d.Seconds()))
	}
	return Tf(lang, "%dm %02ds", int(d.Minutes()), int(d.Seconds())%60)
}
