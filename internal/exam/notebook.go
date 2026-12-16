package exam

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"shothik/internal/platform/db"
)

// The notebook: questions a student got wrong (and hasn't put right since),
// questions they saved, their weakest topics, and practice sets made from
// any of those. Answers count from finished attempts and from practice
// (where the answer is shown at once); a running timed exam never shows
// up here, or the notebook would give its answers away.

// answered is every answer the student has given that may be shown.
const answered = `
	SELECT ai.question_id, ai.version_id, ai.option_id, ai.is_correct,
	       coalesce(ai.answered_at, a.started_at) AS at, a.id AS aid
	FROM attempts a JOIN attempt_items ai ON ai.attempt_id = a.id AND ai.created_at = a.started_at
	WHERE a.user_id = $1 AND a.status <> 'abandoned' AND (a.status <> 'running' OR a.practice)
	  AND ai.option_id IS NOT NULL`

// Notebook lists.
const (
	ListMistakes = "mistakes" // last answer was wrong
	ListSaved    = "saved"    // bookmarked
)

// NoteItem is one question in the notebook.
type NoteItem struct {
	QuestionID  int64
	VersionID   int64
	Lang        string
	Stem        string
	Explanation string
	Subject     string
	Topic       string
	Options     []NoteOption
	MyAnswer    int64 // option id of the last answer to this version, 0 = none
	Wrong       int   // times answered wrong, all attempts
	Saved       bool
	At          time.Time
}

type NoteOption struct {
	ID      int64
	Body    string
	Correct bool
}

// NoteCounts are the badges on the notebook tabs.
type NoteCounts struct{ Mistakes, Saved int }

// Notebook returns up to limit questions of a list, newest first. subjectID
// 0 = all subjects.
func (s *Service) Notebook(ctx context.Context, userID int64, list string, subjectID int64, limit int) ([]NoteItem, error) {
	rows, err := s.DB.Query(ctx, `
		WITH ans AS (`+answered+`),
		last AS (SELECT DISTINCT ON (question_id) * FROM ans ORDER BY question_id, at DESC, aid DESC),
		wrongs AS (SELECT question_id, count(*) FILTER (WHERE NOT is_correct) AS w FROM ans GROUP BY question_id)
		SELECT q.id, v.id, v.lang, v.stem, v.explanation, sj.name, coalesce(pt.name, t.name),
		       CASE WHEN l.version_id = v.id THEN coalesce(l.option_id, 0) ELSE 0 END,
		       coalesce(wr.w, 0), b.user_id IS NOT NULL, coalesce(l.at, b.created_at)
		FROM questions q
		JOIN topics t ON t.id = q.topic_id LEFT JOIN topics pt ON pt.id = t.parent_id
		JOIN subjects sj ON sj.id = t.subject_id
		LEFT JOIN last l ON l.question_id = q.id
		LEFT JOIN wrongs wr ON wr.question_id = q.id
		LEFT JOIN bookmarks b ON b.user_id = $1 AND b.question_id = q.id
		JOIN question_versions v ON v.id = CASE WHEN $2 = 'mistakes' THEN l.version_id ELSE q.current_version_id END
		WHERE q.status <> 'retired'
		  AND CASE WHEN $2 = 'saved' THEN b.user_id IS NOT NULL ELSE l.is_correct = false END
		  AND ($3 = 0 OR sj.id = $3)
		ORDER BY coalesce(l.at, b.created_at) DESC
		LIMIT $4`, userID, list, subjectID, limit)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (NoteItem, error) {
		var it NoteItem
		err := r.Scan(&it.QuestionID, &it.VersionID, &it.Lang, &it.Stem, &it.Explanation, &it.Subject, &it.Topic,
			&it.MyAnswer, &it.Wrong, &it.Saved, &it.At)
		return it, err
	})
	if err != nil || len(items) == 0 {
		return items, err
	}
	ids := make([]int64, len(items))
	at := map[int64][]int{} // version → item indexes
	for i, it := range items {
		ids[i] = it.VersionID
		at[it.VersionID] = append(at[it.VersionID], i)
	}
	orows, err := s.DB.Query(ctx, `SELECT version_id, id, body, is_correct FROM question_options
		WHERE version_id = ANY($1) ORDER BY version_id, position`, ids)
	if err != nil {
		return nil, err
	}
	defer orows.Close()
	for orows.Next() {
		var vid int64
		var o NoteOption
		if err := orows.Scan(&vid, &o.ID, &o.Body, &o.Correct); err != nil {
			return nil, err
		}
		for _, i := range at[vid] {
			items[i].Options = append(items[i].Options, o)
		}
	}
	return items, orows.Err()
}

// NotebookCounts counts both lists.
func (s *Service) NotebookCounts(ctx context.Context, userID int64) (NoteCounts, error) {
	var c NoteCounts
	err := s.DB.QueryRow(ctx, `
		WITH ans AS (`+answered+`),
		last AS (SELECT DISTINCT ON (question_id) * FROM ans ORDER BY question_id, at DESC, aid DESC)
		SELECT (SELECT count(*) FROM last l JOIN questions q ON q.id = l.question_id WHERE NOT l.is_correct AND q.status <> 'retired'),
		       (SELECT count(*) FROM bookmarks b JOIN questions q ON q.id = b.question_id WHERE b.user_id = $1 AND q.status <> 'retired')`,
		userID).Scan(&c.Mistakes, &c.Saved)
	return c, err
}

// ── bookmarks ──────────────────────────────────────────────────────────

// SetBookmark saves or un-saves a question.
func (s *Service) SetBookmark(ctx context.Context, userID, questionID int64, on bool) error {
	if !on {
		_, err := s.DB.Exec(ctx, `DELETE FROM bookmarks WHERE user_id = $1 AND question_id = $2`, userID, questionID)
		return err
	}
	tag, err := s.DB.Exec(ctx, `INSERT INTO bookmarks (user_id, question_id)
		SELECT $1, id FROM questions WHERE id = $2 ON CONFLICT DO NOTHING`, userID, questionID)
	if err == nil && tag.RowsAffected() == 0 {
		var ok bool
		_ = s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM questions WHERE id = $1)`, questionID).Scan(&ok)
		if !ok {
			return ErrNotFound
		}
	}
	return err
}

// Bookmarked returns which of these questions the student has saved.
func (s *Service) Bookmarked(ctx context.Context, userID int64, questionIDs []int64) (map[int64]bool, error) {
	out := map[int64]bool{}
	if len(questionIDs) == 0 {
		return out, nil
	}
	rows, err := s.DB.Query(ctx, `SELECT question_id FROM bookmarks WHERE user_id = $1 AND question_id = ANY($2)`, userID, questionIDs)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	for _, id := range ids {
		out[id] = true
	}
	return out, err
}

// ── weak topics ────────────────────────────────────────────────────────

// MinTopicAnswers is how many answers a topic needs before it can be called weak.
const MinTopicAnswers = 5

// WeakTopic is a topic where the student is below 80%.
type WeakTopic struct {
	TopicID           int64
	Subject, Name     string
	Answered, Correct int
}

func (w WeakTopic) Pct() int {
	if w.Answered == 0 {
		return 0
	}
	return w.Correct * 100 / w.Answered
}

// WeakTopics returns up to limit topics with the lowest accuracy (sub-topics
// count towards their topic).
func (s *Service) WeakTopics(ctx context.Context, userID int64, limit int) ([]WeakTopic, error) {
	rows, err := s.DB.Query(ctx, `
		WITH ans AS (`+answered+`)
		SELECT coalesce(t.parent_id, t.id), sj.name, coalesce(pt.name, t.name), count(*), count(*) FILTER (WHERE ans.is_correct)
		FROM ans JOIN questions q ON q.id = ans.question_id
		JOIN topics t ON t.id = q.topic_id LEFT JOIN topics pt ON pt.id = t.parent_id
		JOIN subjects sj ON sj.id = t.subject_id
		GROUP BY 1, 2, 3
		HAVING count(*) >= $2 AND count(*) FILTER (WHERE ans.is_correct) < 0.8 * count(*)
		ORDER BY count(*) FILTER (WHERE ans.is_correct)::float8 / count(*), count(*) DESC
		LIMIT $3`, userID, MinTopicAnswers, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (WeakTopic, error) {
		var w WeakTopic
		err := r.Scan(&w.TopicID, &w.Subject, &w.Name, &w.Answered, &w.Correct)
		return w, err
	})
}

// ── practice sets from the notebook ────────────────────────────────────

// CreateSet makes an untimed private practice set from these questions, in
// this order (published ones only).
func (s *Service) CreateSet(ctx context.Context, userID int64, title, key string, questionIDs []int64) (int64, error) {
	rules, _ := json.Marshal(Rules{Key: key, Back: "/notebook"})
	var id int64
	err := db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO exams (title, mode, negative_mark, published, shuffle, created_by, rules)
			VALUES ($1, 'custom', 0, false, true, $2, $3) RETURNING id`, title, userID, rules).Scan(&id); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO exam_questions (exam_id, question_id, position)
			SELECT $1, q.id, row_number() OVER (ORDER BY array_position($2::bigint[], q.id))
			FROM questions q WHERE q.id = ANY($2) AND q.status = 'published'`, id, questionIDs)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNoQuestns
		}
		return nil
	})
	return id, err
}

// CreateWeakSet makes a practice set from these topics (and their
// sub-topics): unseen and previously-wrong questions first, then the rest.
func (s *Service) CreateWeakSet(ctx context.Context, userID int64, title string, topicIDs []int64, count int) (int64, error) {
	rules, _ := json.Marshal(Rules{Key: "weak", Back: "/notebook#weak"})
	var id int64
	err := db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO exams (title, mode, negative_mark, published, shuffle, created_by, rules)
			VALUES ($1, 'custom', 0, false, true, $2, $3) RETURNING id`, title, userID, rules).Scan(&id); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			WITH ans AS (`+answered+`),
			right_now AS (SELECT DISTINCT ON (question_id) question_id, is_correct FROM ans ORDER BY question_id, at DESC, aid DESC)
			INSERT INTO exam_questions (exam_id, question_id, position)
			SELECT $2, id, row_number() OVER () FROM (
				SELECT q.id FROM questions q JOIN topics t ON t.id = q.topic_id
				LEFT JOIN right_now r ON r.question_id = q.id
				WHERE q.status = 'published' AND (t.id = ANY($3) OR t.parent_id = ANY($3))
				ORDER BY coalesce(r.is_correct, false), random()
				LIMIT $4) picked`, userID, id, topicIDs, count)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNoQuestns
		}
		return nil
	})
	return id, err
}

// ── past-paper rank ────────────────────────────────────────────────────

// MinPaperTakers is how many students must have finished a past paper (first
// timed attempt each) before "you beat N%" is shown: below that it means little.
const MinPaperTakers = 30

// PaperStanding compares a finished timed attempt on a past paper with every
// other student's first timed attempt on it. beat is the % of them who scored
// lower; others is how many there are.
func (s *Service) PaperStanding(ctx context.Context, key string, attemptID int64) (beat, others int, err error) {
	var lower int
	err = s.DB.QueryRow(ctx, `
		WITH me AS (SELECT user_id, score / nullif(total_marks, 0) AS pct FROM attempts WHERE id = $2),
		firsts AS (
			SELECT DISTINCT ON (a.user_id) a.user_id, a.score / nullif(a.total_marks, 0) AS pct
			FROM attempts a JOIN exams e ON e.id = a.exam_id
			WHERE e.mode = 'custom' AND e.rules->>'key' = $1 AND a.status IN ('submitted','expired') AND NOT a.practice
			ORDER BY a.user_id, a.id)
		SELECT count(*), count(*) FILTER (WHERE f.pct < me.pct)
		FROM firsts f, me WHERE f.user_id <> me.user_id`, key, attemptID).Scan(&others, &lower)
	if err != nil || others == 0 {
		return 0, others, err
	}
	return lower * 100 / others, others, nil
}

// ── monthly current-affairs sets ───────────────────────────────────────

// CAMonth is one month of current-affairs questions (by when they were added).
type CAMonth struct {
	Month     time.Time // first day of the month, Bangladesh time
	Questions int
	MyBestPct float64
	MyDone    int
	MyRunning int64
}

// Key is the rules key of this month's sets: "ca|2026-12".
func (m CAMonth) Key() string { return CAKey(m.Month) }

func CAKey(month time.Time) string { return "ca|" + month.Format("2006-01") }

// caQuestions selects published questions in the current-affairs topics
// ($1: topic ids, sub-topics included) added in a month ($2, 'YYYY-MM').
const caQuestions = `
	SELECT q.id FROM questions q JOIN topics t ON t.id = q.topic_id
	WHERE q.status = 'published' AND (t.id = ANY($1) OR t.parent_id = ANY($1))
	  AND to_char(q.created_at AT TIME ZONE 'Asia/Dhaka', 'YYYY-MM') = $2`

// CAMonths lists the months that have current-affairs questions, newest first.
func (s *Service) CAMonths(ctx context.Context, userID int64, topicIDs []int64) ([]CAMonth, error) {
	rows, err := s.DB.Query(ctx, `
		WITH m AS (
			SELECT to_char(q.created_at AT TIME ZONE 'Asia/Dhaka', 'YYYY-MM') AS k, count(*) AS n
			FROM questions q JOIN topics t ON t.id = q.topic_id
			WHERE q.status = 'published' AND (t.id = ANY($2) OR t.parent_id = ANY($2))
			GROUP BY 1
		), mine AS (
			SELECT e.rules->>'key' AS k, a.id, a.status, a.score / nullif(a.total_marks, 0) * 100 AS pct
			FROM attempts a JOIN exams e ON e.id = a.exam_id
			WHERE a.user_id = $1 AND e.created_by = $1 AND e.mode = 'custom' AND e.rules->>'key' LIKE 'ca|%'
		)
		SELECT m.k, m.n,
		       coalesce((SELECT max(pct) FROM mine WHERE mine.k = 'ca|' || m.k AND mine.status IN ('submitted','expired')), 0)::float8,
		       (SELECT count(*) FROM mine WHERE mine.k = 'ca|' || m.k AND mine.status IN ('submitted','expired')),
		       coalesce((SELECT max(id) FROM mine WHERE mine.k = 'ca|' || m.k AND mine.status = 'running'), 0)
		FROM m ORDER BY m.k DESC`, userID, topicIDs)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (CAMonth, error) {
		var c CAMonth
		var k string
		if err := r.Scan(&k, &c.Questions, &c.MyBestPct, &c.MyDone, &c.MyRunning); err != nil {
			return c, err
		}
		c.Month, _ = time.ParseInLocation("2006-01", k, dhaka)
		return c, nil
	})
}

// CAExam returns the student's own exam for one month's current affairs,
// creating it the first time and adding questions published since. It is
// timed at secPerQ a question.
func (s *Service) CAExam(ctx context.Context, userID int64, month time.Time, topicIDs []int64, title string, secPerQ int, negative float64) (int64, error) {
	key := CAKey(month)
	var id int64
	err := db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT id FROM exams WHERE created_by = $1 AND mode = 'custom' AND rules->>'key' = $2
			ORDER BY id DESC LIMIT 1`, userID, key).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			rules, _ := json.Marshal(Rules{Key: key, Back: "/current-affairs"})
			err = tx.QueryRow(ctx, `
				INSERT INTO exams (title, mode, negative_mark, published, shuffle, created_by, rules)
				VALUES ($1, 'custom', $2, false, true, $3, $4) RETURNING id`, title, negative, userID, rules).Scan(&id)
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO exam_questions (exam_id, question_id, position)
			SELECT $3, id, coalesce((SELECT max(position) FROM exam_questions WHERE exam_id = $3), 0) + row_number() OVER (ORDER BY id)
			FROM (`+caQuestions+`) picked
			WHERE NOT EXISTS (SELECT 1 FROM exam_questions x WHERE x.exam_id = $3 AND x.question_id = picked.id)`,
			topicIDs, month.Format("2006-01"), id); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM exam_questions WHERE exam_id = $1`, id).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return ErrNoQuestns
		}
		_, err = tx.Exec(ctx, `UPDATE exams SET duration_sec = $2, title = $3 WHERE id = $1`, id, max(300, n*secPerQ), title)
		return err
	})
	return id, err
}
