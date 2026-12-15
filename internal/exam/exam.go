// Package exam holds exams (fixed question sets) and attempts (a student
// taking one). The server owns the clock: answers after the deadline are
// refused, and scoring happens here, never in the browser.
package exam

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"shothik/internal/platform/db"
)

var (
	ErrNotFound  = errors.New("exam not found")
	ErrNoAccess  = errors.New("you can't open this")
	ErrFinished  = errors.New("this attempt is already finished")
	ErrNoQuestns = errors.New("no published questions match: publish some questions or widen the selection")
)

// Modes students see. "custom" is a student's own quick practice set.
var Modes = map[string]string{
	"mock":          "Model test",
	"previous_year": "Past paper",
	"practice":      "Practice set",
	"topic":         "Topic test",
	"custom":        "Quick practice",
}

type Exam struct {
	ID           int64
	Title        string
	Description  string
	Mode         string
	DurationSec  int
	NegativeMark float64
	PassMark     float64 // 0 = no pass mark
	Published    bool
	Shuffle      bool
	CreatedBy    int64
	CreatedAt    time.Time
	Questions    int
	TotalMarks   float64
	Attempts     int     // submitted attempts (all students)
	AvgPct       float64 // average score as % of total, submitted attempts
	MyAttempts   int
	MyBestPct    float64
	MyRunningID  int64
	PrepKey      string     // rules.key of a mock or past-paper set ("" otherwise)
	Global       bool       // set by staff for everyone, with a ranking (rules.global)
	StartsAt     *time.Time // global exam window: ranked attempts start inside it
	EndsAt       *time.Time
}

// Window states of a global exam.
const (
	WindowOpen     = "open"     // no window, or inside it
	WindowUpcoming = "upcoming" // not open yet: nobody can start it
	WindowClosed   = "closed"   // over: still open for practice, but no longer ranked
)

// Window reports where now is relative to the exam's window.
func (e *Exam) Window() string {
	now := time.Now()
	switch {
	case e.StartsAt != nil && now.Before(*e.StartsAt):
		return WindowUpcoming
	case e.EndsAt != nil && now.After(*e.EndsAt):
		return WindowClosed
	}
	return WindowOpen
}

// Live is a global exam with a closing time that is open right now.
func (e *Exam) Live() bool { return e.Global && e.EndsAt != nil && e.Window() == WindowOpen }

func (e *Exam) ModeLabel() string {
	if l, ok := Modes[e.Mode]; ok {
		return l
	}
	return e.Mode
}

type Service struct{ DB *pgxpool.Pool }

const examCols = `e.id, e.title, e.description, e.mode, coalesce(e.duration_sec, 0), e.negative_mark::float8,
	coalesce(e.pass_mark, 0)::float8, e.published, e.shuffle, coalesce(e.created_by, 0), e.created_at,
	(SELECT count(*) FROM exam_questions eq WHERE eq.exam_id = e.id),
	coalesce((SELECT sum(marks) FROM exam_questions eq WHERE eq.exam_id = e.id), 0)::float8,
	(SELECT count(*) FROM attempts a WHERE a.exam_id = e.id AND a.status IN ('submitted','expired')),
	coalesce((SELECT avg(a.score / nullif(a.total_marks, 0)) * 100 FROM attempts a
	          WHERE a.exam_id = e.id AND a.status IN ('submitted','expired')), 0)::float8,
	coalesce(e.rules->>'key', ''), coalesce((e.rules->>'global')::boolean, false), e.starts_at, e.ends_at`

func scanExam(row pgx.Row, extra ...any) (*Exam, error) {
	var e Exam
	dst := []any{&e.ID, &e.Title, &e.Description, &e.Mode, &e.DurationSec, &e.NegativeMark, &e.PassMark,
		&e.Published, &e.Shuffle, &e.CreatedBy, &e.CreatedAt, &e.Questions, &e.TotalMarks, &e.Attempts, &e.AvgPct, &e.PrepKey,
		&e.Global, &e.StartsAt, &e.EndsAt}
	if err := row.Scan(append(dst, extra...)...); err != nil {
		return nil, err
	}
	return &e, nil
}

func (s *Service) Get(ctx context.Context, id int64) (*Exam, error) {
	e, err := scanExam(s.DB.QueryRow(ctx, `SELECT `+examCols+` FROM exams e WHERE e.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return e, err
}

// ListAll is the admin list (staff-made exams, newest first).
func (s *Service) ListAll(ctx context.Context) ([]*Exam, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+examCols+` FROM exams e WHERE e.mode <> 'custom' ORDER BY e.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Exam
	for rows.Next() {
		e, err := scanExam(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListForStudent returns published exams with the student's own progress.
func (s *Service) ListForStudent(ctx context.Context, userID int64) ([]*Exam, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+examCols+`,
		(SELECT count(*) FROM attempts a WHERE a.exam_id = e.id AND a.user_id = $1 AND a.status IN ('submitted','expired')),
		coalesce((SELECT max(a.score / nullif(a.total_marks, 0)) * 100 FROM attempts a
		          WHERE a.exam_id = e.id AND a.user_id = $1 AND a.status IN ('submitted','expired')), 0)::float8,
		coalesce((SELECT a.id FROM attempts a WHERE a.exam_id = e.id AND a.user_id = $1 AND a.status = 'running'
		          ORDER BY a.id DESC LIMIT 1), 0)
		FROM exams e WHERE e.published AND e.mode <> 'custom' ORDER BY e.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Exam
	for rows.Next() {
		var mine int
		var best float64
		var running int64
		e, err := scanExam(rows, &mine, &best, &running)
		if err != nil {
			return nil, err
		}
		e.MyAttempts, e.MyBestPct, e.MyRunningID = mine, best, running
		out = append(out, e)
	}
	return out, rows.Err()
}

// ── creating exams ─────────────────────────────────────────────────────

// Spec describes a new exam. Questions come either from one source (a past
// paper: exam name + year) or at random from a subject/topic.
type Spec struct {
	Title        string
	Description  string
	Mode         string
	DurationMin  int
	NegativeMark float64
	PassMark     float64
	Publish      bool
	Shuffle      bool
	SourceExam   string
	SourceYear   string
	SubjectID    int64
	TopicID      int64
	Count        int
	Global       bool       // everyone sees it with a ranking
	StartsAt     *time.Time // optional window for global exams
	EndsAt       *time.Time
}

func (sp *Spec) validate() error {
	sp.Title = strings.Join(strings.Fields(sp.Title), " ")
	switch {
	case sp.Title == "":
		return errors.New("give the exam a title")
	case Modes[sp.Mode] == "" || sp.Mode == "custom":
		return errors.New("pick a valid exam type")
	case sp.DurationMin < 0 || sp.DurationMin > 600:
		return errors.New("duration must be 0–600 minutes (0 = untimed)")
	case sp.NegativeMark < 0 || sp.NegativeMark > 1:
		return errors.New("negative mark must be between 0 and 1")
	case sp.SourceExam == "" && (sp.Count < 1 || sp.Count > 300):
		return errors.New("number of questions must be 1–300")
	case sp.StartsAt != nil && sp.EndsAt != nil && !sp.EndsAt.After(*sp.StartsAt):
		return errors.New("the exam must close after it opens")
	case (sp.StartsAt != nil || sp.EndsAt != nil) && !sp.Global:
		return errors.New("only a global exam can have opening and closing times")
	case sp.Global && sp.DurationMin == 0:
		return errors.New("a global exam needs a time limit, or the ranking isn't fair")
	}
	return nil
}

// Create builds an exam from the spec and returns its id.
func (s *Service) Create(ctx context.Context, sp Spec, userID int64) (int64, error) {
	if err := sp.validate(); err != nil {
		return 0, err
	}
	var id int64
	err := db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		dur := sp.DurationMin * 60
		err := tx.QueryRow(ctx, `
			INSERT INTO exams (title, description, mode, duration_sec, negative_mark, pass_mark, published, shuffle, created_by,
			                   rules, starts_at, ends_at)
			VALUES ($1, $2, $3, nullif($4, 0), $5, nullif($6, 0), $7, $8, nullif($9, 0),
			        CASE WHEN $10 THEN '{"global": true}'::jsonb ELSE '{}'::jsonb END, $11, $12) RETURNING id`,
			sp.Title, strings.TrimSpace(sp.Description), sp.Mode, dur, sp.NegativeMark, sp.PassMark, sp.Publish, sp.Shuffle, userID,
			sp.Global, sp.StartsAt, sp.EndsAt).Scan(&id)
		if err != nil {
			return err
		}
		n, err := s.fill(ctx, tx, id, sp, 0)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNoQuestns
		}
		return nil
	})
	return id, err
}

// fill copies the chosen questions into exam_questions. preferUnseenBy puts
// questions that user hasn't answered before first (quick practice).
func (s *Service) fill(ctx context.Context, tx pgx.Tx, examID int64, sp Spec, preferUnseenBy int64) (int, error) {
	var tag interface{ RowsAffected() int64 }
	var err error
	if sp.SourceExam != "" {
		tag, err = tx.Exec(ctx, `
			INSERT INTO exam_questions (exam_id, question_id, position)
			SELECT $1, q.id, row_number() OVER (ORDER BY q.id)
			FROM questions q
			WHERE q.status = 'published' AND EXISTS (SELECT 1 FROM question_sources qs WHERE qs.question_id = q.id
			      AND lower(qs.exam_name) = lower($2) AND qs.exam_year = $3)`, examID, sp.SourceExam, sp.SourceYear)
	} else {
		tag, err = tx.Exec(ctx, `
			INSERT INTO exam_questions (exam_id, question_id, position)
			SELECT $1, id, row_number() OVER () FROM (
				SELECT q.id FROM questions q JOIN topics t ON t.id = q.topic_id
				WHERE q.status = 'published' AND ($2 = 0 OR t.subject_id = $2) AND ($3 = 0 OR q.topic_id = $3)
				ORDER BY ($4 > 0 AND EXISTS (SELECT 1 FROM attempt_items ai JOIN attempts a ON a.id = ai.attempt_id
				          WHERE a.user_id = $4 AND ai.question_id = q.id AND ai.option_id IS NOT NULL)), random()
				LIMIT $5) picked`, examID, sp.SubjectID, sp.TopicID, preferUnseenBy, sp.Count)
	}
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// CreatePractice makes a private quick-practice set for one student.
func (s *Service) CreatePractice(ctx context.Context, userID, subjectID, topicID int64, count int, title string) (int64, error) {
	if count < 5 || count > 100 {
		count = 20
	}
	var id int64
	err := db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO exams (title, mode, negative_mark, published, shuffle, created_by)
			VALUES ($1, 'custom', 0, false, true, $2) RETURNING id`, title, userID).Scan(&id); err != nil {
			return err
		}
		n, err := s.fill(ctx, tx, id, Spec{SubjectID: subjectID, TopicID: topicID, Count: count}, userID)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNoQuestns
		}
		return nil
	})
	return id, err
}

func (s *Service) SetPublished(ctx context.Context, id int64, on bool) error {
	_, err := s.DB.Exec(ctx, `UPDATE exams SET published = $2 WHERE id = $1 AND mode <> 'custom'`, id, on)
	return err
}

// Delete removes an exam nobody has attempted yet.
func (s *Service) Delete(ctx context.Context, id int64) error {
	var n int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM attempts WHERE exam_id = $1`, id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return errors.New("students have taken this exam: unpublish it instead of deleting")
	}
	_, err := s.DB.Exec(ctx, `DELETE FROM exams WHERE id = $1`, id)
	return err
}

// SourceOption is a past paper that can become an exam.
type SourceOption struct {
	Exam, Year string
	N          int
}

func (s SourceOption) Label() string { return strings.TrimSpace(s.Exam + " " + s.Year) }

func (s *Service) SourceOptions(ctx context.Context) ([]SourceOption, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT qs.exam_name, qs.exam_year, count(DISTINCT q.id)
		FROM question_sources qs JOIN questions q ON q.id = qs.question_id AND q.status = 'published'
		WHERE qs.kind = 'previous_year'
		GROUP BY 1, 2 ORDER BY 1, 2 DESC`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (SourceOption, error) {
		var o SourceOption
		err := r.Scan(&o.Exam, &o.Year, &o.N)
		return o, err
	})
}

// QuestionRow is one question of an exam, for the admin detail page.
type QuestionRow struct {
	Position int
	ID       int64
	Stem     string
	Lang     string
	Subject  string
	Topic    string
	Status   string
	Answered int
	Correct  int
}

func (s *Service) Questions(ctx context.Context, examID int64) ([]QuestionRow, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT eq.position, q.id, v.stem, v.lang, sj.name, t.name, q.status,
		       (SELECT count(*) FROM attempt_items ai JOIN attempts a ON a.id = ai.attempt_id
		        WHERE a.exam_id = eq.exam_id AND ai.question_id = q.id AND ai.option_id IS NOT NULL AND a.status <> 'running'),
		       (SELECT count(*) FROM attempt_items ai JOIN attempts a ON a.id = ai.attempt_id
		        WHERE a.exam_id = eq.exam_id AND ai.question_id = q.id AND ai.is_correct AND a.status <> 'running')
		FROM exam_questions eq JOIN questions q ON q.id = eq.question_id
		JOIN question_versions v ON v.id = q.current_version_id
		JOIN topics t ON t.id = q.topic_id JOIN subjects sj ON sj.id = t.subject_id
		WHERE eq.exam_id = $1 ORDER BY eq.position`, examID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (QuestionRow, error) {
		var x QuestionRow
		err := r.Scan(&x.Position, &x.ID, &x.Stem, &x.Lang, &x.Subject, &x.Topic, &x.Status, &x.Answered, &x.Correct)
		return x, err
	})
}
