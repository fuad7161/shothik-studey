package exam

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"shothik/internal/platform/db"
)

// Exam-prep sets: mock tests built from an exam's pattern and past papers
// built from question sources. Both are private "custom" exams owned by the
// student (like quick practice), but they carry a timer and negative marking,
// so Start runs them as real timed exams unless the student picks practice.
// exams.rules holds {"key", "prep", "back"}: key identifies the set
// ("paper|NTRCA|16th", "mock|bcs|full"), prep is the exam pattern key and
// back is the page to return to from the result.

// Rules is what a prep set stores in exams.rules.
type Rules struct {
	Key  string `json:"key"`
	Prep string `json:"prep"`
	Back string `json:"back"`
}

// MockSection is one section of a mock: how many questions, from which topics.
type MockSection struct {
	Name     string
	TopicIDs []int64
	Count    int
}

// MockSpec is a mock test to build for one student.
type MockSpec struct {
	Title        string
	Rules        Rules
	DurationSec  int
	NegativeMark float64
	Sections     []MockSection
}

// SectionFill reports how many questions a mock section got.
type SectionFill struct {
	Name      string
	Want, Got int
}

// CreateMock builds a timed mock from sections, preferring questions the
// student hasn't answered before. Sections with too few questions get what
// there is; the returned fills say how many each got.
func (s *Service) CreateMock(ctx context.Context, userID int64, sp MockSpec) (int64, []SectionFill, error) {
	rules, _ := json.Marshal(sp.Rules)
	var id int64
	var fills []SectionFill
	err := db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO exams (title, mode, duration_sec, negative_mark, published, shuffle, created_by, rules)
			VALUES ($1, 'custom', nullif($2, 0), $3, false, false, $4, $5) RETURNING id`,
			sp.Title, sp.DurationSec, sp.NegativeMark, userID, rules).Scan(&id); err != nil {
			return err
		}
		pos, total := 0, 0
		for _, sec := range sp.Sections {
			f := SectionFill{Name: sec.Name, Want: sec.Count}
			if len(sec.TopicIDs) > 0 && sec.Count > 0 {
				tag, err := tx.Exec(ctx, `
					INSERT INTO exam_questions (exam_id, question_id, section, position)
					SELECT $1, id, $2, $3 + row_number() OVER () FROM (
						SELECT q.id FROM questions q
						WHERE q.status = 'published' AND q.topic_id = ANY($4)
						  AND NOT EXISTS (SELECT 1 FROM exam_questions x WHERE x.exam_id = $1 AND x.question_id = q.id)
						ORDER BY EXISTS (SELECT 1 FROM attempt_items ai JOIN attempts a ON a.id = ai.attempt_id
						          WHERE a.user_id = $5 AND ai.question_id = q.id AND ai.option_id IS NOT NULL), random()
						LIMIT $6) picked`, id, sec.Name, pos, sec.TopicIDs, userID, sec.Count)
				if err != nil {
					return err
				}
				f.Got = int(tag.RowsAffected())
			}
			pos += f.Got
			total += f.Got
			fills = append(fills, f)
		}
		if total == 0 {
			return ErrNoQuestns
		}
		if sp.DurationSec > 0 { // short sections: scale the time to the questions actually found
			want := 0
			for _, f := range fills {
				want += f.Want
			}
			if want > total {
				d := max(300, sp.DurationSec*total/want)
				_, err := tx.Exec(ctx, `UPDATE exams SET duration_sec = $2 WHERE id = $1`, id, d)
				return err
			}
		}
		return nil
	})
	return id, fills, err
}

// PaperSpec is a past paper (all questions of one source exam + year).
type PaperSpec struct {
	Title        string
	Rules        Rules
	Exam, Year   string
	DurationSec  int // for the full paper; scaled if questions are missing
	FullCount    int // questions in the real paper (0 = use what we have)
	NegativeMark float64
}

// PaperExam returns the student's own exam for a past paper, creating it the
// first time and adding questions imported since.
func (s *Service) PaperExam(ctx context.Context, userID int64, sp PaperSpec) (int64, error) {
	var id int64
	err := db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT id FROM exams WHERE created_by = $1 AND mode = 'custom' AND rules->>'key' = $2
			ORDER BY id DESC LIMIT 1`, userID, sp.Rules.Key).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			rules, _ := json.Marshal(sp.Rules)
			err = tx.QueryRow(ctx, `
				INSERT INTO exams (title, mode, negative_mark, published, shuffle, created_by, rules)
				VALUES ($1, 'custom', $2, false, false, $3, $4) RETURNING id`,
				sp.Title, sp.NegativeMark, userID, rules).Scan(&id)
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO exam_questions (exam_id, question_id, position)
			SELECT $1, q.id, coalesce((SELECT max(position) FROM exam_questions WHERE exam_id = $1), 0) + row_number() OVER (ORDER BY q.id)
			FROM questions q
			WHERE q.status = 'published'
			  AND EXISTS (SELECT 1 FROM question_sources qs WHERE qs.question_id = q.id AND lower(qs.exam_name) = lower($2) AND qs.exam_year = $3)
			  AND NOT EXISTS (SELECT 1 FROM exam_questions x WHERE x.exam_id = $1 AND x.question_id = q.id)`,
			id, sp.Exam, sp.Year); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM exam_questions WHERE exam_id = $1`, id).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return ErrNoQuestns
		}
		dur := sp.DurationSec
		if dur > 0 && sp.FullCount > 0 && n < sp.FullCount {
			dur = max(300, dur*n/sp.FullCount)
		}
		_, err = tx.Exec(ctx, `UPDATE exams SET duration_sec = nullif($2, 0), negative_mark = $3, title = $4 WHERE id = $1`,
			id, dur, sp.NegativeMark, sp.Title)
		return err
	})
	return id, err
}

// Paper is a past paper that students can take.
type Paper struct {
	Exam, Year string
	Questions  int
	Takers     int     // students who finished it
	AvgPct     float64 // their average score, first finished attempt each
	MyBestPct  float64
	MyDone     int
	MyRunning  int64 // running attempt id, 0 = none
}

// Label is "NTRCA 16th".
func (p Paper) Label() string { return strings.TrimSpace(p.Exam + " " + p.Year) }

// Key is the rules key of this paper's exams.
func (p Paper) Key() string { return PaperKey(p.Exam, p.Year) }

func PaperKey(examName, year string) string { return "paper|" + strings.ToLower(examName) + "|" + year }

// Papers lists every past paper (from question sources) with the student's progress.
func (s *Service) Papers(ctx context.Context, userID int64) ([]Paper, error) {
	rows, err := s.DB.Query(ctx, `
		WITH p AS (
			SELECT min(qs.exam_name) AS exam_name, qs.exam_year, count(DISTINCT q.id) AS n
			FROM question_sources qs JOIN questions q ON q.id = qs.question_id AND q.status = 'published'
			WHERE qs.kind = 'previous_year'
			GROUP BY lower(qs.exam_name), qs.exam_year
		), done AS (
			SELECT e.rules->>'key' AS k, a.user_id, a.score / nullif(a.total_marks, 0) * 100 AS pct,
			       row_number() OVER (PARTITION BY e.rules->>'key', a.user_id ORDER BY a.id) AS nth
			FROM attempts a JOIN exams e ON e.id = a.exam_id
			WHERE e.mode = 'custom' AND e.rules->>'key' LIKE 'paper|%' AND a.status IN ('submitted','expired') AND NOT a.practice
		)
		SELECT p.exam_name, p.exam_year, p.n,
		       (SELECT count(*) FROM done d WHERE d.k = 'paper|' || lower(p.exam_name) || '|' || p.exam_year AND d.nth = 1),
		       coalesce((SELECT avg(d.pct) FROM done d WHERE d.k = 'paper|' || lower(p.exam_name) || '|' || p.exam_year AND d.nth = 1), 0)::float8,
		       coalesce((SELECT max(d.pct) FROM done d WHERE d.k = 'paper|' || lower(p.exam_name) || '|' || p.exam_year AND d.user_id = $1), 0)::float8,
		       (SELECT count(*) FROM done d WHERE d.k = 'paper|' || lower(p.exam_name) || '|' || p.exam_year AND d.user_id = $1),
		       coalesce((SELECT a.id FROM attempts a JOIN exams e ON e.id = a.exam_id
		                 WHERE e.created_by = $1 AND a.user_id = $1 AND a.status = 'running'
		                   AND e.rules->>'key' = 'paper|' || lower(p.exam_name) || '|' || p.exam_year
		                 ORDER BY a.id DESC LIMIT 1), 0)
		FROM p`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Paper, error) {
		var p Paper
		err := r.Scan(&p.Exam, &p.Year, &p.Questions, &p.Takers, &p.AvgPct, &p.MyBestPct, &p.MyDone, &p.MyRunning)
		return p, err
	})
}

// PrepHistory lists the student's attempts on prep sets of one exam pattern.
func (s *Service) PrepHistory(ctx context.Context, userID int64, prep string, limit int) ([]HistoryRow, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT a.id, a.exam_id, e.title, e.mode, a.practice, a.status, a.started_at, coalesce(a.score, 0)::float8,
		       coalesce(a.total_marks, 0)::float8, coalesce(a.correct_count, 0), coalesce(a.wrong_count, 0),
		       coalesce(a.skipped_count, 0), (SELECT count(*) FROM exam_questions eq WHERE eq.exam_id = a.exam_id),
		       coalesce(a.time_spent_ms, 0), ''
		FROM attempts a JOIN exams e ON e.id = a.exam_id
		WHERE a.user_id = $1 AND e.created_by = $1 AND e.mode = 'custom' AND e.rules->>'prep' = $2 AND a.status <> 'abandoned'
		ORDER BY a.id DESC LIMIT $3`, userID, prep, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (HistoryRow, error) {
		var h HistoryRow
		err := r.Scan(&h.ID, &h.ExamID, &h.Title, &h.Mode, &h.Practice, &h.Status, &h.StartedAt, &h.Score,
			&h.TotalMarks, &h.Correct, &h.Wrong, &h.Skipped, &h.Questions, &h.TimeSpentMs, &h.UserName)
		return h, err
	})
}

// RunningPrep returns the student's running attempt on a prep set with this key (0 = none).
func (s *Service) RunningPrep(ctx context.Context, userID int64, key string, practice bool) (int64, error) {
	var id int64
	err := s.DB.QueryRow(ctx, `SELECT a.id FROM attempts a JOIN exams e ON e.id = a.exam_id
		WHERE a.user_id = $1 AND e.created_by = $1 AND e.mode = 'custom' AND e.rules->>'key' = $2
		  AND a.status = 'running' AND a.practice = $3 AND (a.deadline_at IS NULL OR a.deadline_at > now())
		ORDER BY a.id DESC LIMIT 1`, userID, key, practice).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return id, err
}
