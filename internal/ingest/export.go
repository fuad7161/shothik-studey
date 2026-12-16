package ingest

import (
	"context"
	"encoding/csv"
	"io"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ExportHeader is the import format (content/QUESTION_FORMAT.md) plus the
// subtopic and explanation columns, so an export can be imported again
// unchanged. A question in a sub-topic is written as topic = its parent,
// subtopic = its own topic.
var ExportHeader = []string{"subject", "topic", "subtopic", "lang", "source", "year", "question",
	"a", "b", "c", "d", "answer", "difficulty", "note", "explanation"}

// Export writes every question as CSV in the import format and returns the
// number of questions written.
//
// A question asked in several exams gets one row per exam: on import the
// first row creates it and the others link to it as "asked again", which is
// exactly how it was stored. Retired questions are left out unless
// withRetired is set. Questions that weren't published keep a note, so a
// re-import sends them to the review queue instead of publishing them.
func Export(ctx context.Context, pool *pgxpool.Pool, w io.Writer, withRetired bool) (int, error) {
	rows, err := pool.Query(ctx, `
		SELECT q.id, s.name, coalesce(p.name, t.name), CASE WHEN p.id IS NULL THEN '' ELSE t.name END, v.lang, v.stem, v.explanation, q.status,
		       coalesce(q.difficulty_manual, 0), q.review_note,
		       coalesce((SELECT array_agg(o.body ORDER BY o.position) FROM question_options o WHERE o.version_id = v.id), '{}'),
		       coalesce((SELECT min(o.position) FROM question_options o WHERE o.version_id = v.id AND o.is_correct), -1),
		       coalesce((SELECT array_agg(qs.exam_name ORDER BY qs.id) FROM question_sources qs WHERE qs.question_id = q.id), '{}'),
		       coalesce((SELECT array_agg(qs.exam_year ORDER BY qs.id) FROM question_sources qs WHERE qs.question_id = q.id), '{}')
		FROM questions q
		JOIN question_versions v ON v.id = q.current_version_id
		JOIN topics t ON t.id = q.topic_id
		JOIN subjects s ON s.id = t.subject_id
		LEFT JOIN topics p ON p.id = t.parent_id
		WHERE $1 OR q.status <> 'retired'
		ORDER BY q.id`, withRetired)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	cw := csv.NewWriter(w)
	if err := cw.Write(ExportHeader); err != nil {
		return 0, err
	}
	n := 0
	for rows.Next() {
		var (
			id                                                 int64
			subject, topic, subtopic, lang, stem, expl, status string
			difficulty                                         int
			note                                               string
			opts, exams, years                                 []string
			correct                                            int
		)
		if err := rows.Scan(&id, &subject, &topic, &subtopic, &lang, &stem, &expl, &status, &difficulty, &note,
			&opts, &correct, &exams, &years); err != nil {
			return n, err
		}
		for len(opts) < 4 {
			opts = append(opts, "")
		}
		answer := ""
		if correct >= 0 && correct < 4 {
			answer = string(rune('A' + correct))
		}
		if status == "draft" || status == "retired" {
			note = strings.TrimSpace(note + " [was " + status + "]")
		}
		diff := ""
		if difficulty > 0 {
			diff = strconv.Itoa(difficulty)
		}
		if len(exams) == 0 {
			exams, years = []string{"Model test"}, []string{""}
		}
		for i := range exams {
			rec := []string{subject, topic, subtopic, lang, exams[i], years[i], stem,
				opts[0], opts[1], opts[2], opts[3], answer, diff, note, expl}
			if err := cw.Write(rec); err != nil {
				return n, err
			}
		}
		n++
	}
	if err := rows.Err(); err != nil {
		return n, err
	}
	cw.Flush()
	return n, cw.Error()
}
