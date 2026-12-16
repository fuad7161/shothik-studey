package i18n

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"shothik/internal/exam"
)

var (
	reT    = regexp.MustCompile(`\{\{-?\s*tf? "((?:[^"\\]|\\.)*)"`) // {{t "…"}} and {{tf "…" …}}
	reTP   = regexp.MustCompile(`\(t "((?:[^"\\]|\\.)*)"`)          // (t "…") inside a pipeline
	reJS   = regexp.MustCompile(`\btrf?\('((?:[^'\\]|\\.)*)'`)      // tr('…') / trf('…') in Alpine attributes
	reJS2  = regexp.MustCompile(`\btr\("((?:[^"\\]|\\.)*)"\)`)      // tr("…") in .js files
	reVerb = regexp.MustCompile(`%(\[\d\])?[-+#0]*\d*(\.\d+)?[a-zA-Z%]|\{\d\}`)
)

func read(t *testing.T, glob string) map[string]string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", "..", glob))
	if err != nil || len(files) == 0 {
		t.Fatalf("no files for %s", glob)
	}
	out := map[string]string{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.Base(f)] = string(b)
	}
	return out
}

func unescape(s string) string {
	return strings.NewReplacer(`\'`, `'`, `\"`, `"`, `\\`, `\`).Replace(s)
}

// Every key used in the student templates and scripts has a Bangla translation,
// and every key used by browser code is sent to the browser.
func TestEveryKeyTranslated(t *testing.T) {
	need := map[string]string{} // key → where
	js := map[string]string{}
	for name, src := range read(t, "web/templates/app/*.html") {
		for _, re := range []*regexp.Regexp{reT, reTP} {
			for _, m := range re.FindAllStringSubmatch(src, -1) {
				need[unescape(m[1])] = name
			}
		}
		for _, m := range reJS.FindAllStringSubmatch(src, -1) {
			js[unescape(m[1])] = name
		}
	}
	for name, src := range read(t, "web/static/js/*.js") {
		for _, m := range reJS2.FindAllStringSubmatch(src, -1) {
			js[unescape(m[1])] = name
		}
	}
	// keys that reach {{t …}} through data rather than literals
	for _, l := range exam.Modes {
		need[l] = "exam.Modes"
	}
	for _, k := range []string{"Study first", "Study next", "If time allows", // syllabus levels
		"typical pattern", "proposed pattern", // exams.json tags
		"correct", "wrong", "skipped", // result filters
		"Home", "Sign up", "Log in", "My results", "Not found", "In progress", "Syllabus", // page titles
		"Full mock test", "Mock · %s · %s", "Full mock · %s", "Past paper · %s", "Exam prep", // prep pages (Go code)
		"No questions for this section yet. Try another one.", "That paper has no published questions yet.",
		"Happening now", "shothik. global exams", "Custom mock · %d Q · %d min", "Pick 5 to 200 questions.", // global exams, schedule, custom mock
		"No questions in those subjects yet. Try another one.", "This exam hasn't opened yet. Come back when the countdown ends.",
		"Global exams", "Exam schedule",
		"Written paper · %s", "Written practice · %s", "No written questions match that choice yet.", // written exams (Go code)
		"Submitted. Now compare each answer with the model answer and mark yourself.", "Written test discarded.",
		"Focus writing", "Essay", "Broad question", "Short question", "Translation", "Letter & application", // written.KindLabels
		"Math problem", "Programming & CSE problem", "Other",
		"Circular", "Application", "Admit card", "Exam day", "Result", "Notice", // prep.KindLabels
		"Retry my mistakes", "Saved questions", "Nothing to practise in this list yet.", // notebook (Go code)
		"Those questions are being corrected right now. Try again later.", "Weak topics practice",
		"No weak topics yet: keep practising and they will show up here.", "Saved to your notebook.", "Removed from saved questions.",
		"Current affairs · %s", "No questions for that month yet.", "Notebook", "Current affairs", "Study plan",
		"Study plan removed.", "Pick the exam you are preparing for.", "Pick an exam date between today and three years from now.",
		"Study plan saved. Your daily target is on the home page.",
		"just now", "%dm ago", "%dh ago", "%dd ago", "untimed", "%d min", "%ds", "%dm %02ds"} {
		need[k] = "Go code"
	}
	for k, where := range js {
		need[k] = where
		if !slices.Contains(jsKeys, k) {
			t.Errorf("%s uses tr(%q) but it is not in jsKeys, so the browser never gets the Bangla", where, k)
		}
	}
	var missing []string
	for k, where := range need {
		if _, ok := bn[k]; !ok {
			missing = append(missing, where+": "+k)
		}
	}
	sort.Strings(missing)
	for _, m := range missing {
		t.Errorf("no Bangla for %s", m)
	}
}

// A translation must keep the same placeholders (%d, %s, {0}…) as its key,
// or Sprintf / trf would print garbage.
func TestPlaceholdersMatch(t *testing.T) {
	norm := func(s string) []string {
		var v []string
		for _, m := range reVerb.FindAllString(s, -1) {
			v = append(v, regexp.MustCompile(`^%\[\d\]`).ReplaceAllString(m, "%")) // %[2]s reorders, same verb
		}
		sort.Strings(v)
		return v
	}
	for k, v := range bn {
		if a, b := norm(k), norm(v); !slices.Equal(a, b) {
			t.Errorf("%q → %q: placeholders %v vs %v", k, v, a, b)
		}
	}
	for _, k := range jsKeys {
		if _, ok := bn[k]; !ok {
			t.Errorf("jsKeys has %q but bn doesn't", k)
		}
	}
}

func TestTf(t *testing.T) {
	if got := Tf(BN, "%s correct of %s answered", "3", "5"); got != "5টির মধ্যে 3টি সঠিক" {
		t.Errorf("reordered format: %q", got)
	}
	if got := T(EN, "Home"); got != "Home" {
		t.Errorf("English must pass through, got %q", got)
	}
	if got := T(BN, "not a key"); got != "not a key" {
		t.Errorf("missing keys fall back to English, got %q", got)
	}
}
