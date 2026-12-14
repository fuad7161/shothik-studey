// Package question stores MCQs as an identity plus immutable versions.
// Editing the text, options, answer or explanation creates a new version, so
// old attempts and reports keep pointing at exactly what the student saw.
package question

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// SearchKey normalizes text for duplicate detection and search:
// Unicode NFC, no zero-width joiners, Bangla digits → ASCII, lower case,
// punctuation dropped, whitespace collapsed.
func SearchKey(s string) string {
	s = norm.NFC.String(s)
	var b strings.Builder
	b.Grow(len(s))
	space := false
	var prev rune
	for _, r := range s {
		switch {
		case r == '\u200c' || r == '\u200d' || r == '\u200b' || r == '\ufeff':
			continue
		case r >= '০' && r <= '৯':
			r = '0' + (r - '০')
		case r == '−' || r == '–':
			r = '-' // the minus sign and en dash count as a hyphen-minus: −81 and -81 are the same
		case strings.ContainsRune(keepMarks, r):
			// meaningful in maths and money: 3/4, 12%, x^2, √2, ৳800
		case r == '.' && prev >= '0' && prev <= '9':
			// decimal point
		case r == '।' || unicode.IsPunct(r) || unicode.IsSymbol(r):
			r = ' '
		}
		if unicode.IsSpace(r) {
			space = true
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		r = unicode.ToLower(r)
		b.WriteRune(r)
		prev = r
	}
	return b.String()
}

const keepMarks = "%/-+=<>^√°∠×÷৳:±≤≥≠π∞"

// Clean trims text and normalizes it to NFC without changing what it says.
func Clean(s string) string {
	s = norm.NFC.String(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\ufeff", "")
	return s
}

// HasBangla reports whether s contains Bengali script.
func HasBangla(s string) bool {
	for _, r := range s {
		if r >= 0x0980 && r <= 0x09FF {
			return true
		}
	}
	return false
}

var letters = map[string][4]string{
	"bn": {"ক", "খ", "গ", "ঘ"},
	"en": {"A", "B", "C", "D"},
}

// Letter is the option label shown to students: ক খ গ ঘ for Bangla, A B C D for English.
func Letter(lang string, i int) string {
	l, ok := letters[lang]
	if !ok {
		l = letters["en"]
	}
	if i < 0 || i > 3 {
		return "?"
	}
	return l[i]
}
