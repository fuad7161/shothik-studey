package content

import (
	"slices"
	"strings"
	"testing"
)

// The syllabus files are edited by hand: these checks keep them consistent.
func TestSyllabusFiles(t *testing.T) {
	if len(Topics()) == 0 || len(Exams()) == 0 {
		t.Fatal("no topics or exams loaded")
	}
	groups := map[string]bool{}
	seen := map[string]bool{}
	for _, tp := range Topics() {
		if !slices.Contains(SubjectOrder, tp.Subject) {
			t.Errorf("%s: unknown subject %q", tp.Name, tp.Subject)
		}
		if tp.Group == "" || tp.Name == "" || tp.Target <= 0 {
			t.Errorf("%s / %s: group, topic and a positive target are required", tp.Subject, tp.Name)
		}
		if !slices.Contains([]string{"High", "Medium", "Low"}, tp.Priority) {
			t.Errorf("%s: priority must be High, Medium or Low", tp.Name)
		}
		k := tp.Subject + "|" + strings.ToLower(tp.Name)
		if seen[k] {
			t.Errorf("duplicate topic %s / %s", tp.Subject, tp.Name)
		}
		seen[k] = true
		if tp.Subject != "English" && tp.NameBn == "" {
			t.Errorf("%s / %s: topic_bn is required (only English-subject topics stay in English)", tp.Subject, tp.Name)
		}
		if tp.Subject != "English" && GroupName(tp.Subject, tp.Group, "bn") == tp.Group {
			t.Errorf("%s: group %q has no Bangla name in groupBn", tp.Subject, tp.Group)
		}
		if SubjectName(tp.Subject, "bn") == tp.Subject {
			t.Errorf("subject %q has no Bangla name in subjectBn", tp.Subject)
		}
		groups[tp.Subject] = true
		groups[tp.Subject+"/"+tp.Group] = true
	}

	cats := map[string]bool{}
	for _, c := range Categories() {
		if c.Key == "" || c.Name == "" || c.NameBn == "" {
			t.Errorf("category %q: key, name and name_bn are required", c.Key)
		}
		cats[c.Key] = true
	}
	for _, e := range Exams() {
		if !cats[e.Category] {
			t.Errorf("%s: category %q is not in categories", e.Key, e.Category)
		}
		if e.Short == "" || e.ShortBn == "" {
			t.Errorf("%s: short and short_bn are required", e.Key)
		}
		if e.Key == "" || e.Name == "" || e.Total <= 0 {
			t.Errorf("exam %q: key, name and total are required", e.Key)
		}
		if e.NameBn == "" || e.AboutBn == "" || e.StatusBn == "" {
			t.Errorf("%s: name_bn, about_bn and status_bn are required", e.Key)
		}
		for _, s := range e.Sections {
			if s.NameBn == "" {
				t.Errorf("%s / %s: name_bn is required", e.Key, s.Name)
			}
		}
		if !slices.Contains([]string{"official", "typical", "proposed"}, e.Tag) {
			t.Errorf("%s: tag must be official, typical or proposed", e.Key)
		}
		sum := 0
		for _, s := range e.Sections {
			sum += s.Marks
			for _, inc := range s.Include {
				if !groups[inc] {
					t.Errorf("%s / %s: include %q matches no subject or group in topics.csv", e.Key, s.Name, inc)
				}
			}
		}
		if sum != e.Total {
			t.Errorf("%s: section marks add up to %d, total is %d", e.Key, sum, e.Total)
		}
		for _, tp := range Topics() {
			l := tp.Level(e.Key)
			if !slices.Contains([]string{High, Medium, Low, None}, l) {
				t.Errorf("%s / %s: level %q for %s must be H, M, L or -", tp.Subject, tp.Name, l, e.Key)
				continue
			}
			n := 0
			for _, s := range e.Sections {
				if s.Has(tp) {
					n++
				}
			}
			if l != None && n != 1 {
				t.Errorf("%s / %s is in the %s syllabus (%s) but belongs to %d of its sections, want 1", tp.Subject, tp.Name, e.Key, l, n)
			}
		}
	}
}

// Every exam has a guide with Bangla text, and paper sources belong to one exam only.
func TestGuides(t *testing.T) {
	owner := map[string]string{}
	for _, e := range Exams() {
		g := GuideFor(e.Key)
		if g.Key == "" {
			t.Errorf("%s: no entry in guides.json", e.Key)
			continue
		}
		if g.Eligibility == "" || g.EligibilityBn == "" || len(g.Stages) == 0 || len(g.Tips) == 0 {
			t.Errorf("%s: eligibility (en+bn), stages and tips are required", e.Key)
		}
		for _, l := range append(slices.Clone(g.Stages), g.Tips...) {
			if l.T == "" || l.TBn == "" {
				t.Errorf("%s: guide line without English or Bangla: %q", e.Key, l.T)
			}
		}
		if g.Site != "" && !strings.HasPrefix(g.Site, "http") {
			t.Errorf("%s: site must be a full URL", e.Key)
		}
		for _, p := range g.Papers {
			if o, ok := owner[strings.ToLower(p)]; ok {
				t.Errorf("paper source %q is listed for both %s and %s", p, o, e.Key)
			}
			owner[strings.ToLower(p)] = e.Key
		}
	}
	if len(guides) != len(Exams()) {
		t.Errorf("guides.json has %d entries for %d exams", len(guides), len(Exams()))
	}
	if e, ok := ExamForPaper("ntrca"); !ok || e.Key != "ntrca" {
		t.Errorf("ExamForPaper(ntrca) = %v, %v", e.Key, ok)
	}
}
