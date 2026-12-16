package admin

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"shothik/content"
)

// Content goals (TODO.md §1.10).
const (
	coverageGoal = 50000 // published questions
	launchMin    = 25    // published questions in every High topic at launch
)

// coverageRow is one topic: its plan from content/topics.csv and what the
// bank has. Sub-topic questions count under their topic.
type coverageRow struct {
	Subject                              string
	Group                                string
	Topic                                string
	TopicID                              int64  // 0 = not in the catalog yet
	Priority                             string // High, Medium, Low; "" = not in topics.csv
	Target                               int
	Published, Easy, Medium, Hard, Unset int // difficulty of the published ones
	PastPaper                            int // published with a previous-year source
	Review, Draft                        int
}

// Pct is published as a share of the target, capped at 100.
func (c coverageRow) Pct() int {
	if c.Target <= 0 {
		return 0
	}
	return min(100, c.Published*100/c.Target)
}

// PastPct is the share of published questions from real past papers.
func (c coverageRow) PastPct() int {
	if c.Published == 0 {
		return 0
	}
	return c.PastPaper * 100 / c.Published
}

// BelowMin: a High topic without the launch minimum.
func (c coverageRow) BelowMin() bool { return c.Priority == "High" && c.Published < launchMin }

type coverageSubject struct {
	Name      string
	Rows      []coverageRow
	Published int
	Target    int
}

type coverageSummary struct {
	Published, Goal, Target   int
	Review, Draft             int
	Easy, Medium, Hard, Unset int
	PastPaper                 int
	High, HighOK              int // High topics, and those with ≥ launchMin
	Extra                     int // catalog topics not in topics.csv
}

// loadCoverage counts published questions per topic in one query and joins
// them to the plan in content/topics.csv.
func loadCoverage(ctx context.Context, pool *pgxpool.Pool) ([]coverageRow, error) {
	rows, err := pool.Query(ctx, `
		SELECT s.name, coalesce(p.id, t.id), coalesce(p.name, t.name),
		       count(q.id) FILTER (WHERE q.status = 'published'),
		       count(q.id) FILTER (WHERE q.status = 'published' AND q.difficulty_manual = 1),
		       count(q.id) FILTER (WHERE q.status = 'published' AND q.difficulty_manual = 2),
		       count(q.id) FILTER (WHERE q.status = 'published' AND q.difficulty_manual = 3),
		       count(q.id) FILTER (WHERE q.status = 'published' AND q.difficulty_manual IS NULL),
		       count(q.id) FILTER (WHERE q.status = 'published' AND EXISTS (
		           SELECT 1 FROM question_sources qs WHERE qs.question_id = q.id AND qs.kind = 'previous_year')),
		       count(q.id) FILTER (WHERE q.status = 'review'),
		       count(q.id) FILTER (WHERE q.status = 'draft')
		FROM topics t
		JOIN subjects s ON s.id = t.subject_id
		LEFT JOIN topics p ON p.id = t.parent_id
		LEFT JOIN questions q ON q.topic_id = t.id
		GROUP BY s.name, coalesce(p.id, t.id), coalesce(p.name, t.name)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var bank []coverageRow
	for rows.Next() {
		var c coverageRow
		if err := rows.Scan(&c.Subject, &c.TopicID, &c.Topic, &c.Published, &c.Easy, &c.Medium, &c.Hard, &c.Unset,
			&c.PastPaper, &c.Review, &c.Draft); err != nil {
			return nil, err
		}
		bank = append(bank, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return mergeCoverage(content.Topics(), bank), nil
}

// mergeCoverage lists every topics.csv topic in file order with its counts,
// then the catalog topics that topics.csv doesn't have.
func mergeCoverage(plan []content.Topic, bank []coverageRow) []coverageRow {
	key := func(subject, topic string) string { return strings.ToLower(subject) + "|" + strings.ToLower(topic) }
	out := make([]coverageRow, 0, len(plan)+8)
	at := map[string]int{}
	for _, t := range plan {
		at[key(t.Subject, t.Name)] = len(out)
		out = append(out, coverageRow{Subject: t.Subject, Group: t.Group, Topic: t.Name, Priority: t.Priority, Target: t.Target})
	}
	for _, b := range bank {
		i, ok := at[key(b.Subject, b.Topic)]
		if !ok {
			out = append(out, b)
			continue
		}
		c := &out[i]
		c.TopicID = b.TopicID
		c.Published += b.Published
		c.Easy += b.Easy
		c.Medium += b.Medium
		c.Hard += b.Hard
		c.Unset += b.Unset
		c.PastPaper += b.PastPaper
		c.Review += b.Review
		c.Draft += b.Draft
	}
	return out
}

func summarize(rows []coverageRow) coverageSummary {
	s := coverageSummary{Goal: coverageGoal}
	for _, c := range rows {
		s.Published += c.Published
		s.Target += c.Target
		s.Review += c.Review
		s.Draft += c.Draft
		s.Easy += c.Easy
		s.Medium += c.Medium
		s.Hard += c.Hard
		s.Unset += c.Unset
		s.PastPaper += c.PastPaper
		if c.Priority == "High" {
			s.High++
			if !c.BelowMin() {
				s.HighOK++
			}
		}
		if c.Priority == "" {
			s.Extra++
		}
	}
	return s
}

// groupCoverage filters rows and groups them by subject, subjects in
// content.SubjectOrder first.
func groupCoverage(rows []coverageRow, subject string, below bool, sortBy string) []coverageSubject {
	var subs []coverageSubject
	idx := map[string]int{}
	for _, c := range rows {
		if subject != "" && !strings.EqualFold(c.Subject, subject) {
			continue
		}
		if below && !c.BelowMin() {
			continue
		}
		i, ok := idx[c.Subject]
		if !ok {
			i = len(subs)
			idx[c.Subject] = i
			subs = append(subs, coverageSubject{Name: c.Subject})
		}
		subs[i].Rows = append(subs[i].Rows, c)
		subs[i].Published += c.Published
		subs[i].Target += c.Target
	}
	rank := func(name string) int {
		if i := slices.Index(content.SubjectOrder, name); i >= 0 {
			return i
		}
		return len(content.SubjectOrder)
	}
	slices.SortStableFunc(subs, func(a, b coverageSubject) int { return rank(a.Name) - rank(b.Name) })
	for _, s := range subs {
		switch sortBy {
		case "pct": // furthest from target first; topics without a target last
			slices.SortStableFunc(s.Rows, func(a, b coverageRow) int {
				if (a.Target > 0) != (b.Target > 0) {
					if a.Target > 0 {
						return -1
					}
					return 1
				}
				return a.Pct() - b.Pct()
			})
		case "count":
			slices.SortStableFunc(s.Rows, func(a, b coverageRow) int { return a.Published - b.Published })
		}
	}
	return subs
}

func (h *Handler) coveragePage(w http.ResponseWriter, r *http.Request) {
	rows, err := loadCoverage(r.Context(), h.DB)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	q := r.URL.Query()
	subject, below, sortBy := q.Get("subject"), q.Get("below") == "1", q.Get("sort")
	var names []string
	for _, s := range groupCoverage(rows, "", false, "") {
		names = append(names, s.Name)
	}
	h.render(w, r, http.StatusOK, "coverage", "Coverage", "coverage", map[string]any{
		"S": summarize(rows), "Subjects": groupCoverage(rows, subject, below, sortBy), "Names": names,
		"Subject": subject, "Below": below, "Sort": sortBy, "LaunchMin": launchMin})
}
