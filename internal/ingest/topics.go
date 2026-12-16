package ingest

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"shothik/content"
	"shothik/internal/platform/db"
)

// Topic rules for imports:
//   - a topic is known if it is in the catalog (DB) or in content/topics.csv
//     for that subject; topics.csv topics are created on first use
//   - any other topic name is an error, unless the import was started with
//     "create new topics" ticked (a typo would otherwise make a stray topic)
//   - a sub-topic may be new; it is created under its topic

type dbTopic struct {
	ID     int64
	Parent int64 // 0 = top-level topic
	Name   string
}

// topicSet is what an import knows about topics: the catalog plus the
// topics this file will create.
type topicSet struct {
	byName  map[string]dbTopic // topicKey(subject id, name)
	byID    map[int64]dbTopic
	csv     func(subject, name string) (string, bool) // topics.csv lookup → its spelling
	csvList func(subject string) []string             // topics.csv names of a subject
	pending map[string]string                         // new names in this file → lower parent name ("" = topic)
}

func topicKey(sid int64, name string) string { return fmt.Sprint(sid, "|", strings.ToLower(name)) }

func loadTopics(ctx context.Context, q db.DBTX) (*topicSet, error) {
	ts := newTopicSet()
	rows, err := q.Query(ctx, `SELECT id, subject_id, coalesce(parent_id, 0), name FROM topics`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var t dbTopic
		var sid int64
		if err := rows.Scan(&t.ID, &sid, &t.Parent, &t.Name); err != nil {
			return nil, err
		}
		ts.add(sid, t)
	}
	return ts, rows.Err()
}

func newTopicSet() *topicSet {
	return &topicSet{
		byName: map[string]dbTopic{}, byID: map[int64]dbTopic{}, pending: map[string]string{},
		csv: func(subject, name string) (string, bool) {
			t, ok := content.FindTopic(subject, name)
			return t.Name, ok
		},
		csvList: func(subject string) []string {
			var out []string
			for _, t := range content.Topics() {
				if strings.EqualFold(t.Subject, subject) {
					out = append(out, t.Name)
				}
			}
			return out
		},
	}
}

func (ts *topicSet) add(sid int64, t dbTopic) {
	ts.byName[topicKey(sid, t.Name)] = t
	ts.byID[t.ID] = t
}

// resolve checks the topic and sub-topic of a row that will create a
// question: it fixes their spelling to the catalog's (or topics.csv's), marks
// what will be created, and adds an error when a name isn't allowed.
func (ts *topicSet) resolve(res *Result, sid int64, createTopics bool) {
	fail := func(f string, a ...any) { res.Errors = append(res.Errors, fmt.Sprintf(f, a...)) }

	parent, inDB := ts.byName[topicKey(sid, res.Topic)]
	switch {
	case inDB && parent.Parent != 0:
		fail("%q is a sub-topic of %q: write topic %q and subtopic %q", parent.Name, ts.byID[parent.Parent].Name,
			ts.byID[parent.Parent].Name, parent.Name)
		return
	case inDB:
		res.Topic = parent.Name
	default:
		if name, ok := ts.csv(res.Subject, res.Topic); ok {
			res.Topic = name
		} else if !createTopics {
			msg := fmt.Sprintf("unknown topic %q for %s", res.Topic, res.Subject)
			if s := closestTopic(res.Topic, ts.candidates(sid, res.Subject)); s != "" {
				msg += fmt.Sprintf(": did you mean %q?", s)
			} else {
				msg += " (see content/TOPICS.md)."
			}
			fail("%s To add it as a new topic, tick “create new topics” and import again.", msg)
			return
		}
		if p, ok := ts.pending[topicKey(sid, res.Topic)]; ok && p != "" {
			fail("%q is used as a sub-topic of %q elsewhere in this file", res.Topic, p)
			return
		}
		ts.pending[topicKey(sid, res.Topic)] = ""
		res.NewTopic = true
	}

	if res.Subtopic == "" {
		return
	}
	if strings.EqualFold(res.Subtopic, res.Topic) {
		fail("subtopic is the same as the topic: leave subtopic empty")
		return
	}
	if sub, ok := ts.byName[topicKey(sid, res.Subtopic)]; ok {
		switch {
		case sub.Parent == 0:
			fail("subtopic %q is already a topic: use it as the topic, or pick another subtopic name", sub.Name)
		case !inDB || sub.Parent != parent.ID:
			fail("subtopic %q already belongs to topic %q", sub.Name, ts.byID[sub.Parent].Name)
		default:
			res.Subtopic = sub.Name
		}
		return
	}
	if name, ok := ts.csv(res.Subject, res.Subtopic); ok {
		fail("subtopic %q is a topic in content/TOPICS.md: use it as the topic", name)
		return
	}
	k, want := topicKey(sid, res.Subtopic), strings.ToLower(res.Topic)
	if p, ok := ts.pending[k]; ok && p != want {
		if p == "" {
			fail("subtopic %q is used as a topic elsewhere in this file", res.Subtopic)
		} else {
			fail("subtopic %q is under topic %q elsewhere in this file", res.Subtopic, p)
		}
		return
	}
	ts.pending[k] = want
	res.NewSub = true
}

// candidates are the names a mistyped topic may have meant: the subject's
// catalog topics and its topics.csv topics.
func (ts *topicSet) candidates(sid int64, subject string) []string {
	out := ts.csvList(subject)
	prefix := fmt.Sprint(sid, "|")
	for k, t := range ts.byName {
		if t.Parent == 0 && strings.HasPrefix(k, prefix) {
			out = append(out, t.Name)
		}
	}
	return out
}

// closestTopic returns the candidate that name most likely meant, or "".
// Same letters ignoring case, spacing and punctuation wins; otherwise the
// nearest by edit distance, if it is close; otherwise one containing the other.
func closestTopic(name string, candidates []string) string {
	k := []rune(looseKey(name))
	if len(k) == 0 {
		return ""
	}
	best, bestD := "", -1
	for _, c := range candidates {
		ck := []rune(looseKey(c))
		if string(ck) == string(k) {
			return c
		}
		d := editDistance(k, ck)
		if d <= max(2, len(ck)/5) && (bestD < 0 || d < bestD || (d == bestD && c < best)) {
			best, bestD = c, d
		}
	}
	if best != "" {
		return best
	}
	if len(k) >= 4 {
		for _, c := range candidates {
			ck := looseKey(c)
			if len(ck) >= 4 && (strings.Contains(ck, string(k)) || strings.Contains(string(k), ck)) {
				return c
			}
		}
	}
	return ""
}

// looseKey lower-cases s, drops "&" / "and" / "of" / "the" and keeps only
// letters, digits and (Bangla) vowel signs.
func looseKey(s string) string {
	var b strings.Builder
	for _, w := range strings.Fields(strings.ReplaceAll(strings.ToLower(s), "&", " ")) {
		if w == "and" || w == "of" || w == "the" {
			continue
		}
		for _, r := range w {
			if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

// editDistance is the Levenshtein distance between a and b.
func editDistance(a, b []rune) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}
