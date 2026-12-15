package question

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"shothik/internal/platform/db"
)

// Bulk versions of FindDuplicate, HasSource, Create and AddSource for imports.
// The database is far away (Supabase, ~0.12 s per round trip), so an import
// must not talk to it once per question: these do a whole file in a few
// round trips. The rules are the same as the single-question functions.

// DuplicateIndex answers FindDuplicate for many questions from one query.
type DuplicateIndex struct {
	byStem map[string][]dupCandidate // stem search key → questions with it, lowest id first
}

type dupCandidate struct {
	id      int64
	options string // optionKey
}

// FindDuplicates loads every non-retired question whose stem matches one of stems.
func FindDuplicates(ctx context.Context, q db.DBTX, stems []string) (*DuplicateIndex, error) {
	idx := &DuplicateIndex{byStem: map[string][]dupCandidate{}}
	keys := make([]string, 0, len(stems))
	seen := map[string]bool{}
	for _, s := range stems {
		if k := SearchKey(s); !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return idx, nil
	}
	rows, err := q.Query(ctx, `
		SELECT qu.id, v.stem_search, array_agg(o.body ORDER BY o.position)
		FROM questions qu
		JOIN question_versions v ON v.id = qu.current_version_id
		JOIN question_options o ON o.version_id = v.id
		WHERE v.stem_search = ANY($1) AND qu.status <> 'retired'
		GROUP BY qu.id, v.stem_search ORDER BY qu.id`, keys)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var key string
		var opts []string
		if err := rows.Scan(&id, &key, &opts); err != nil {
			return nil, err
		}
		idx.byStem[key] = append(idx.byStem[key], dupCandidate{id: id, options: optionKey(opts)})
	}
	return idx, rows.Err()
}

// Find is FindDuplicate against the loaded questions: the lowest id with the
// same stem and the same set of options, or 0.
func (x *DuplicateIndex) Find(stem string, options []string) int64 {
	want := optionKey(options)
	for _, c := range x.byStem[SearchKey(stem)] {
		if c.options == want {
			return c.id
		}
	}
	return 0
}

// SourceSet answers HasSource for many questions from one query.
type SourceSet map[string]bool

func sourceKey(qid int64, exam, year string) string {
	return fmt.Sprintf("%d\x00%s\x00%s", qid, strings.ToLower(exam), year)
}

// SourcesOf loads the sources (exam + year) of the given questions.
func SourcesOf(ctx context.Context, q db.DBTX, ids []int64) (SourceSet, error) {
	set := SourceSet{}
	if len(ids) == 0 {
		return set, nil
	}
	rows, err := q.Query(ctx, `SELECT question_id, exam_name, exam_year FROM question_sources WHERE question_id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var exam, year string
		if err := rows.Scan(&id, &exam, &year); err != nil {
			return nil, err
		}
		set[sourceKey(id, exam, year)] = true
	}
	return set, rows.Err()
}

// Has is HasSource against the loaded sources.
func (s SourceSet) Has(qid int64, src Source) bool { return s[sourceKey(qid, src.Exam, src.Year)] }

// Creator queues new questions and extra sources, then writes them all in one
// round trip with Flush. Statements run in queue order on the transaction's
// connection, so each question's version, options and sources use currval()
// of the ids just created.
type Creator struct {
	tx    pgx.Tx
	batch pgx.Batch
	reads []func(pgx.BatchResults) error
}

func NewCreator(tx pgx.Tx) *Creator { return &Creator{tx: tx} }

const (
	curQuestion = `currval(pg_get_serial_sequence('questions', 'id'))`
	curVersion  = `currval(pg_get_serial_sequence('question_versions', 'id'))`
)

// Create queues a new question (version 1, with its sources). Its id is
// written to *id by Flush.
func (c *Creator) Create(in Input, id *int64) {
	c.batch.Queue(`
		INSERT INTO questions (topic_id, status, difficulty_manual, review_note, import_id, created_by)
		VALUES ($1, $2, nullif($3, 0), $4, $5, nullif($6, 0)) RETURNING id`,
		in.TopicID, in.Status, in.Difficulty, in.ReviewNote, in.ImportID, in.UserID)
	c.reads = append(c.reads, func(br pgx.BatchResults) error { return br.QueryRow().Scan(id) })
	c.exec(`INSERT INTO question_versions (question_id, version, lang, stem, stem_search, explanation, created_by)
		VALUES (`+curQuestion+`, 1, $1, $2, $3, $4, nullif($5, 0))`,
		in.Lang, in.Stem, SearchKey(in.Stem), in.Explanation, in.UserID)
	correct := make([]bool, len(in.Options))
	if in.Correct >= 0 && in.Correct < len(correct) {
		correct[in.Correct] = true
	}
	c.exec(`INSERT INTO question_options (version_id, position, body, is_correct)
		SELECT `+curVersion+`, t.pos - 1, t.body, t.ok FROM unnest($1::text[], $2::bool[]) WITH ORDINALITY AS t(body, ok, pos)`,
		in.Options, correct)
	c.exec(`UPDATE questions SET current_version_id = ` + curVersion + ` WHERE id = (SELECT ` + curQuestion + `)`) // (SELECT …): bare currval in WHERE runs per row and scans every question
	for _, s := range in.Sources {
		if s.Kind == "" {
			s.Kind = KindFor(s.Exam, s.Year)
		}
		c.exec(`INSERT INTO question_sources (question_id, kind, exam_name, exam_year) VALUES (`+curQuestion+`, $1, $2, $3)
			ON CONFLICT (question_id, lower(exam_name), exam_year) DO NOTHING`, s.Kind, s.Exam, s.Year)
	}
}

// AddSource queues AddSource for a question that exists (or was created by an
// earlier Flush).
func (c *Creator) AddSource(qid int64, s Source) {
	if s.Kind == "" {
		s.Kind = KindFor(s.Exam, s.Year)
	}
	c.exec(`INSERT INTO question_sources (question_id, kind, exam_name, exam_year) VALUES ($1, $2, $3, $4)
		ON CONFLICT (question_id, lower(exam_name), exam_year) DO NOTHING`, qid, s.Kind, s.Exam, s.Year)
}

func (c *Creator) exec(sql string, args ...any) {
	c.batch.Queue(sql, args...)
	c.reads = append(c.reads, func(br pgx.BatchResults) error { _, err := br.Exec(); return err })
}

// Flush sends everything queued and fills in the new ids.
func (c *Creator) Flush(ctx context.Context) error {
	if c.batch.Len() == 0 {
		return nil
	}
	br := c.tx.SendBatch(ctx, &c.batch)
	var err error
	for i, read := range c.reads {
		if err = read(br); err != nil {
			err = fmt.Errorf("statement %d of %d: %w", i+1, len(c.reads), err)
			break
		}
	}
	if cerr := br.Close(); err == nil {
		err = cerr
	}
	c.batch, c.reads = pgx.Batch{}, nil
	return err
}
