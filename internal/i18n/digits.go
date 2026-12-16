package i18n

import (
	"fmt"
	"strconv"
	"strings"
)

// Bangla digits (০-৯) for numbers the site itself prints: counts, scores,
// dates, timers. Text from questions and explanations is never changed.

var bnDigits = strings.NewReplacer("0", "০", "1", "১", "2", "২", "3", "৩", "4", "৪",
	"5", "৫", "6", "৬", "7", "৭", "8", "৮", "9", "৯")

// Digits writes the ASCII digits of s as Bangla digits when lang is Bangla.
func Digits(lang, s string) string {
	if lang != BN {
		return s
	}
	return bnDigits.Replace(s)
}

// Num prints a number in the visitor's digits. Whole numbers of 1,000 and up
// get thousands separators; floats print without trailing zeros.
func Num(lang string, v any) string {
	var s string
	switch n := v.(type) {
	case int:
		s = group(int64(n))
	case int64:
		s = group(n)
	case int32:
		s = group(int64(n))
	case float64:
		s = strconv.FormatFloat(n, 'f', -1, 64)
	case string:
		s = n
	default:
		s = fmt.Sprint(v)
	}
	return Digits(lang, s)
}

func group(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if neg {
		s = "-" + s
	}
	return s
}

// bnNum formats a numeric argument of Tf as usual, then in Bangla digits, so
// only the numbers change and names or exam years passed as %s stay as they are.
type bnNum struct{ v any }

func (b bnNum) Format(f fmt.State, verb rune) {
	_, _ = f.Write([]byte(bnDigits.Replace(fmt.Sprintf(fmt.FormatString(f, verb), b.v))))
}

func numericArgs(a []any) []any {
	out := make([]any, len(a))
	for i, v := range a {
		switch v.(type) {
		case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
			out[i] = bnNum{v}
		default:
			out[i] = v
		}
	}
	return out
}
