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
// In Bangla the numeric arguments print in Bangla digits.
func Tf(lang, s string, a ...any) string {
	if lang == BN {
		a = numericArgs(a)
	}
	return fmt.Sprintf(T(lang, s), a...)
}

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
		"when":     func(t time.Time) string { return When(lang, t) },
		"clock":    func(t time.Time) string { return Clock(lang, t) },
		"longdate": func(t time.Time) string { return LongDate(lang, t) },
		// numbers in the visitor's digits: {{n .Count}}, {{n (marks .Score)}}
		"n":   func(v any) string { return Num(lang, v) },
		"num": func(v int) string { return Num(lang, v) },
	}
}

var bdTime = time.FixedZone("Asia/Dhaka", 6*3600)

var monthsShortBn = [...]string{"জানু", "ফেব্রু", "মার্চ", "এপ্রিল", "মে", "জুন", "জুলাই", "আগস্ট", "সেপ্টে", "অক্টো", "নভে", "ডিসে"}

// Clock is the time of day in Bangladesh: "8:30 PM" / "রাত 8:30".
func Clock(lang string, t time.Time) string {
	t = t.In(bdTime)
	if lang != BN {
		return t.Format("3:04 PM")
	}
	part := "রাত"
	switch h := t.Hour(); {
	case h >= 4 && h < 6:
		part = "ভোর"
	case h >= 6 && h < 12:
		part = "সকাল"
	case h >= 12 && h < 15:
		part = "দুপুর"
	case h >= 15 && h < 18:
		part = "বিকেল"
	case h >= 18 && h < 20:
		part = "সন্ধ্যা"
	}
	return part + " " + Digits(lang, t.Format("3:04"))
}

// When is a date and time in Bangladesh: "15 Dec, 8:30 PM" / "15 ডিসে, রাত 8:30".
func When(lang string, t time.Time) string {
	b := t.In(bdTime)
	if lang != BN {
		return b.Format("2 Jan, ") + Clock(lang, t)
	}
	return fmt.Sprintf("%s %s, %s", Digits(lang, fmt.Sprint(b.Day())), monthsShortBn[b.Month()-1], Clock(lang, t))
}

// LongDate is a calendar date: "20 Mar 2027" / "২০ মার্চ ২০২৭" (no time zone shift).
func LongDate(lang string, t time.Time) string {
	if lang != BN {
		return t.Format("2 Jan 2006")
	}
	return Digits(lang, fmt.Sprint(t.Day())) + " " + monthsShortBn[t.Month()-1] + " " + Digits(lang, fmt.Sprint(t.Year()))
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
	return Digits(lang, t.Local().Format("2 Jan 2006"))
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
