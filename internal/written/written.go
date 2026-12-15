// Package written is the written-exam section: descriptive questions with a
// model answer and a checklist of key points. A student writes an answer
// (typed, or on paper), then opens the model answer, ticks the points they
// covered and gives themselves marks. Nothing is graded automatically.
package written

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"shothik/internal/catalog"
	"shothik/internal/platform/db"
	"shothik/internal/question"
)

var (
	ErrNotFound = errors.New("not found")
	ErrFinished = errors.New("this written test is already finished")
	ErrNone     = errors.New("no written questions match")
)

// Kinds of written questions, in display order, with English labels.
var Kinds = []string{"focus", "essay", "broad", "short", "translation", "letter", "math", "code", "other"}

var KindLabels = map[string]string{
	"focus": "Focus writing", "essay": "Essay", "broad": "Broad question", "short": "Short question",
	"translation": "Translation", "letter": "Letter & application", "math": "Math problem",
	"code": "Programming & CSE problem", "other": "Other",
}

// MinutesPerMark is the default time for timed tests: BCS-style written
// papers give about 1.2 minutes a mark (200 marks in 4 hours).
const MinutesPerMark = 1.2

// Grace allows for network lag after the deadline.
const Grace = 30 * time.Second

type Service struct{ DB *pgxpool.Pool }

// ── import ─────────────────────────────────────────────────────────────

// Header of the written CSV format (content/WRITTEN_FORMAT.md).
var Header = []string{"subject", "topic", "lang", "source", "year", "kind", "marks", "word_limit", "question", "answer", "points", "note"}

// Row is one written question as imported.
type Row struct {
	Line                   int
	Subject, Topic, Lang   string
	Source, Year, Kind     string
	Marks                  float64
	WordLimit              int
	Question, Answer, Note string
	Points                 []string
	Errors                 []string
}

// Parse reads the CSV and checks every row; rows with problems carry Errors.
func Parse(raw []byte) ([]Row, error) {
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))))
	r.FieldsPerRecord = -1
	head, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("can't read the header: %w", err)
	}
	col := map[string]int{}
	for i, h := range head {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}
	for _, h := range Header {
		if _, ok := col[h]; !ok {
			return nil, fmt.Errorf("missing column %q (header must be: %s)", h, strings.Join(Header, ","))
		}
	}
	var rows []Row
	for line := 2; ; line++ {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		get := func(k string) string {
			if i := col[k]; i < len(rec) {
				return strings.TrimSpace(rec[i])
			}
			return ""
		}
		row := Row{Line: line, Subject: question.Clean(get("subject")), Topic: question.Clean(get("topic")),
			Lang: strings.ToLower(get("lang")), Source: question.Clean(get("source")), Year: question.Clean(get("year")),
			Kind: strings.ToLower(get("kind")), Question: get("question"), Answer: get("answer"), Note: get("note")}
		for _, p := range strings.Split(get("points"), "|") {
			if p = strings.TrimSpace(p); p != "" {
				row.Points = append(row.Points, p)
			}
		}
		var errs []string
		if row.Subject == "" || row.Topic == "" {
			errs = append(errs, "subject and topic are required")
		}
		if row.Lang != "bn" && row.Lang != "en" {
			errs = append(errs, "lang must be bn or en")
		}
		if KindLabels[row.Kind] == "" {
			errs = append(errs, "kind must be one of: "+strings.Join(Kinds, ", "))
		}
		if m, err := strconv.ParseFloat(get("marks"), 64); err != nil || m <= 0 || m > 200 {
			errs = append(errs, "marks must be a number from 0.5 to 200")
		} else {
			row.Marks = m
		}
		if w := get("word_limit"); w != "" {
			if n, err := strconv.Atoi(w); err != nil || n <= 0 {
				errs = append(errs, "word_limit must be a whole number (or empty)")
			} else {
				row.WordLimit = n
			}
		}
		if row.Question == "" {
			errs = append(errs, "question is empty")
		}
		if row.Answer == "" {
			errs = append(errs, "answer (the model answer) is empty")
		}
		if len(row.Points) == 0 {
			errs = append(errs, "points: give at least one key point (separate them with |)")
		}
		row.Errors = errs
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil, errors.New("no questions in the file")
	}
	return rows, nil
}

// ImportResult counts what an import did (or would do).
type ImportResult struct {
	New, Updated, Errors int
}

// Import saves the rows in one transaction: new questions are added, a
// question already there (same prompt and source) gets its answer, points,
// marks and topic updated. Nothing is saved if dryRun or any row has errors.
func (s *Service) Import(ctx context.Context, rows []Row, dryRun bool) (ImportResult, error) {
	var res ImportResult
	for _, r := range rows {
		if len(r.Errors) > 0 {
			res.Errors++
		}
	}
	err := db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		subjects, err := catalog.SubjectIDsByName(ctx, tx)
		if err != nil {
			return err
		}
		for i := range rows {
			r := &rows[i]
			if len(r.Errors) > 0 {
				continue
			}
			sid, ok := subjects[strings.ToLower(r.Subject)]
			if !ok {
				r.Errors = append(r.Errors, fmt.Sprintf("unknown subject %q", r.Subject))
				res.Errors++
				continue
			}
			if dryRun {
				var exists bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM written_questions WHERE prompt_search = $1
					AND lower(exam_name) = lower($2) AND exam_year = $3)`, question.SearchKey(r.Question), r.Source, r.Year).Scan(&exists); err != nil {
					return err
				}
				if exists {
					res.Updated++
				} else {
					res.New++
				}
				continue
			}
			tid, _, err := catalog.EnsureTopic(ctx, tx, sid, r.Topic)
			if err != nil {
				return fmt.Errorf("line %d: %w", r.Line, err)
			}
			status := "published"
			if r.Note != "" {
				status = "review" // a note means something needs a human look first
			}
			var inserted bool
			err = tx.QueryRow(ctx, `
				INSERT INTO written_questions (topic_id, kind, lang, prompt, prompt_search, marks, word_limit,
				       model_answer, key_points, exam_name, exam_year, status, note)
				VALUES ($1, $2, $3, $4, $5, $6, nullif($7, 0), $8, $9, $10, $11, $12, $13)
				ON CONFLICT (prompt_search, lower(exam_name), exam_year) DO UPDATE SET
				       topic_id = EXCLUDED.topic_id, kind = EXCLUDED.kind, lang = EXCLUDED.lang, prompt = EXCLUDED.prompt,
				       marks = EXCLUDED.marks, word_limit = EXCLUDED.word_limit, model_answer = EXCLUDED.model_answer,
				       key_points = EXCLUDED.key_points, note = EXCLUDED.note, updated_at = now()
				RETURNING (xmax = 0)`,
				tid, r.Kind, r.Lang, r.Question, question.SearchKey(r.Question), r.Marks, r.WordLimit,
				r.Answer, r.Points, r.Source, r.Year, status, r.Note).Scan(&inserted)
			if err != nil {
				return fmt.Errorf("line %d: %w", r.Line, err)
			}
			if inserted {
				res.New++
			} else {
				res.Updated++
			}
		}
		if res.Errors > 0 {
			return errRollback
		}
		if dryRun {
			return errRollback
		}
		return nil
	})
	if errors.Is(err, errRollback) {
		err = nil
	}
	return res, err
}

var errRollback = errors.New("rollback")

// ── what there is ──────────────────────────────────────────────────────

// KindCount is how many published questions of one kind there are.
type KindCount struct {
	Kind  string
	N     int
	Marks float64
}

func (k KindCount) Label() string { return KindLabels[k.Kind] }

// SubjectCount is how many published questions a subject has.
type SubjectCount struct {
	ID   int64
	Name string
	N    int
}

// Paper is a past written paper (all questions of one source + year).
type Paper struct {
	Exam, Year string
	N          int
	Marks      float64
	MyBest     float64 // best self-score %, 0 = none
	MyRunning  int64
}

func (p Paper) Label() string { return strings.TrimSpace(p.Exam + " " + p.Year) }

// Overview is the written hub's data; exams limits it to those question sources ("" = all).
type Overview struct {
	Total    int
	Kinds    []KindCount
	Subjects []SubjectCount
	Papers   []Paper
}

func (s *Service) Overview(ctx context.Context, userID int64, sources []string) (Overview, error) {
	var ov Overview
	filter := `wq.status = 'published' AND (cardinality($1::text[]) = 0 OR lower(wq.exam_name) = ANY($1))`
	src := lowerAll(sources)
	b := &pgx.Batch{}
	b.Queue(`SELECT kind, count(*), sum(marks)::float8 FROM written_questions wq WHERE `+filter+` GROUP BY kind`, src).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			var k KindCount
			if err := rows.Scan(&k.Kind, &k.N, &k.Marks); err != nil {
				return err
			}
			ov.Kinds = append(ov.Kinds, k)
			ov.Total += k.N
		}
		return rows.Err()
	})
	b.Queue(`SELECT s.id, s.name, count(*) FROM written_questions wq JOIN topics t ON t.id = wq.topic_id JOIN subjects s ON s.id = t.subject_id
		WHERE `+filter+` GROUP BY s.id, s.name, s.sort_order ORDER BY s.sort_order`, src).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			var c SubjectCount
			if err := rows.Scan(&c.ID, &c.Name, &c.N); err != nil {
				return err
			}
			ov.Subjects = append(ov.Subjects, c)
		}
		return rows.Err()
	})
	b.Queue(`SELECT min(wq.exam_name), wq.exam_year, count(*), sum(wq.marks)::float8,
		       coalesce((SELECT max(sc.pct) FROM (
		           SELECT sum(coalesce(wa.self_marks, 0)) / nullif(a.total_marks, 0) * 100 AS pct
		           FROM written_attempts a JOIN written_answers wa ON wa.attempt_id = a.id
		           WHERE a.user_id = $2 AND a.status = 'submitted' AND a.set_key = 'paper|' || lower(min(wq.exam_name)) || '|' || wq.exam_year
		           GROUP BY a.id, a.total_marks) sc), 0)::float8,
		       coalesce((SELECT max(a.id) FROM written_attempts a WHERE a.user_id = $2 AND a.status = 'running'
		           AND a.set_key = 'paper|' || lower(min(wq.exam_name)) || '|' || wq.exam_year), 0)
		FROM written_questions wq WHERE `+filter+` AND wq.exam_name <> ''
		GROUP BY lower(wq.exam_name), wq.exam_year ORDER BY 1, 2 DESC`, src, userID).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			var p Paper
			if err := rows.Scan(&p.Exam, &p.Year, &p.N, &p.Marks, &p.MyBest, &p.MyRunning); err != nil {
				return err
			}
			ov.Papers = append(ov.Papers, p)
		}
		return rows.Err()
	})
	if err := s.DB.SendBatch(ctx, b).Close(); err != nil {
		return ov, err
	}
	slices.SortStableFunc(ov.Kinds, func(a, b KindCount) int { return slices.Index(Kinds, a.Kind) - slices.Index(Kinds, b.Kind) })
	return ov, nil
}

func lowerAll(ss []string) []string {
	out := make([]string, 0, len(ss))
	for _, s := range ss {
		out = append(out, strings.ToLower(s))
	}
	return out
}

// ── attempts ───────────────────────────────────────────────────────────

// SetSpec chooses the questions of a new written test.
type SetSpec struct {
	Title      string
	Key        string   // continue a running attempt with the same key
	Practice   bool     // model answers can be opened at any time; untimed
	Minutes    int      // timed tests: 0 = MinutesPerMark × total marks
	Exam, Year string   // a past paper (all its questions, in order)
	Sources    []string // practice pool limited to these question sources (an exam's papers)
	Subjects   []int64
	Kinds      []string
	Count      int
}

// Start creates the attempt (or returns a running one with the same key).
func (s *Service) Start(ctx context.Context, userID int64, sp SetSpec) (int64, error) {
	if sp.Key != "" {
		var id int64
		err := s.DB.QueryRow(ctx, `SELECT id FROM written_attempts WHERE user_id = $1 AND set_key = $2 AND status = 'running'
			AND practice = $3 AND (deadline_at IS NULL OR deadline_at > now()) ORDER BY id DESC LIMIT 1`, userID, sp.Key, sp.Practice).Scan(&id)
		if err == nil {
			return id, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return 0, err
		}
	}
	var id int64
	err := db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO written_attempts (user_id, title, set_key, practice) VALUES ($1, $2, $3, $4) RETURNING id`,
			userID, sp.Title, sp.Key, sp.Practice).Scan(&id); err != nil {
			return err
		}
		var tag interface{ RowsAffected() int64 }
		var err error
		if sp.Exam != "" {
			tag, err = tx.Exec(ctx, `
				INSERT INTO written_answers (attempt_id, position, question_id, marks)
				SELECT $1, row_number() OVER (ORDER BY id) - 1, id, marks FROM written_questions
				WHERE status = 'published' AND lower(exam_name) = lower($2) AND exam_year = $3`, id, sp.Exam, sp.Year)
		} else {
			count := sp.Count
			if count < 1 || count > 30 {
				count = 5
			}
			tag, err = tx.Exec(ctx, `
				INSERT INTO written_answers (attempt_id, position, question_id, marks)
				SELECT $1, row_number() OVER () - 1, id, marks FROM (
					SELECT wq.id, wq.marks FROM written_questions wq JOIN topics t ON t.id = wq.topic_id
					WHERE wq.status = 'published'
					  AND (cardinality($2::bigint[]) = 0 OR t.subject_id = ANY($2))
					  AND (cardinality($3::text[]) = 0 OR wq.kind = ANY($3))
					  AND (cardinality($4::text[]) = 0 OR lower(wq.exam_name) = ANY($4))
					ORDER BY EXISTS (SELECT 1 FROM written_answers x JOIN written_attempts a ON a.id = x.attempt_id
					                 WHERE a.user_id = $5 AND x.question_id = wq.id), random()
					LIMIT $6) picked`, id, nonNil(sp.Subjects), nonNilS(sp.Kinds), lowerAll(sp.Sources), userID, count)
		}
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNone
		}
		var total float64
		if err := tx.QueryRow(ctx, `SELECT sum(marks)::float8 FROM written_answers WHERE attempt_id = $1`, id).Scan(&total); err != nil {
			return err
		}
		var deadline *time.Time
		if !sp.Practice {
			mins := sp.Minutes
			if mins <= 0 {
				mins = int(math.Ceil(total * MinutesPerMark))
			}
			d := time.Now().Add(time.Duration(min(mins, 600)) * time.Minute)
			deadline = &d
		}
		_, err = tx.Exec(ctx, `UPDATE written_attempts SET total_marks = $2, deadline_at = $3 WHERE id = $1`, id, total, deadline)
		return err
	})
	return id, err
}

func nonNil(v []int64) []int64 {
	if v == nil {
		return []int64{}
	}
	return v
}

func nonNilS(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

// Item is one question in an attempt.
type Item struct {
	Pos       int
	ID        int64
	Kind      string
	Lang      string
	Subject   string
	Topic     string
	Prompt    string
	Marks     float64
	WordLimit int
	Source    string
	Answer    string
	Checked   []int
	SelfMarks *float64
	Revealed  bool
	// only when the model answer may be shown
	Model  string
	Points []string
}

func (it Item) KindLabel() string { return KindLabels[it.Kind] }

// IsChecked reports whether key point i was ticked.
func (it Item) IsChecked(i int) bool { return slices.Contains(it.Checked, i) }

// Attempt is a written test being taken or finished.
type Attempt struct {
	ID          int64
	UserID      int64
	Title       string
	Practice    bool
	Status      string
	StartedAt   time.Time
	Deadline    *time.Time
	SubmittedAt *time.Time
	TotalMarks  float64
	Items       []Item
}

func (a *Attempt) Running() bool { return a.Status == "running" }

// SecondsLeft until the deadline; -1 when untimed.
func (a *Attempt) SecondsLeft() int {
	if a.Deadline == nil {
		return -1
	}
	return max(0, int(time.Until(*a.Deadline).Seconds()))
}

// Score is the sum of the self-given marks.
func (a *Attempt) Score() float64 {
	var s float64
	for _, it := range a.Items {
		if it.SelfMarks != nil {
			s += *it.SelfMarks
		}
	}
	return s
}

// Marked counts questions the student has marked.
func (a *Attempt) Marked() int {
	n := 0
	for _, it := range a.Items {
		if it.SelfMarks != nil {
			n++
		}
	}
	return n
}

// Pct is the self-score as a % of the total.
func (a *Attempt) Pct() float64 {
	if a.TotalMarks <= 0 {
		return 0
	}
	return a.Score() / a.TotalMarks * 100
}

// Load reads an attempt of this user (finishing it first if its time ran out).
func (s *Service) Load(ctx context.Context, id, userID int64) (*Attempt, error) {
	var a Attempt
	err := s.DB.QueryRow(ctx, `SELECT id, user_id, title, practice, status, started_at, deadline_at, submitted_at, total_marks::float8
		FROM written_attempts WHERE id = $1 AND user_id = $2 AND status <> 'abandoned'`, id, userID).Scan(
		&a.ID, &a.UserID, &a.Title, &a.Practice, &a.Status, &a.StartedAt, &a.Deadline, &a.SubmittedAt, &a.TotalMarks)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if a.Running() && a.Deadline != nil && time.Now().After(a.Deadline.Add(Grace)) {
		if _, err := s.DB.Exec(ctx, `UPDATE written_attempts SET status = 'submitted', submitted_at = deadline_at WHERE id = $1 AND status = 'running'`, id); err != nil {
			return nil, err
		}
		a.Status, a.SubmittedAt = "submitted", a.Deadline
	}
	show := !a.Running() || a.Practice
	rows, err := s.DB.Query(ctx, `
		SELECT wa.position, wq.id, wq.kind, wq.lang, sj.name, t.name, wq.prompt, wa.marks::float8, coalesce(wq.word_limit, 0),
		       trim(wq.exam_name || ' ' || wq.exam_year), wa.answer, wa.checked::int[], wa.self_marks::float8, wa.revealed,
		       CASE WHEN $2 THEN wq.model_answer ELSE '' END, CASE WHEN $2 THEN wq.key_points ELSE '{}' END
		FROM written_answers wa JOIN written_questions wq ON wq.id = wa.question_id
		JOIN topics t ON t.id = wq.topic_id JOIN subjects sj ON sj.id = t.subject_id
		WHERE wa.attempt_id = $1 ORDER BY wa.position`, id, show)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.Pos, &it.ID, &it.Kind, &it.Lang, &it.Subject, &it.Topic, &it.Prompt, &it.Marks, &it.WordLimit,
			&it.Source, &it.Answer, &it.Checked, &it.SelfMarks, &it.Revealed, &it.Model, &it.Points); err != nil {
			return nil, err
		}
		a.Items = append(a.Items, it)
	}
	return &a, rows.Err()
}

// SaveAnswer stores the typed answer (autosave). Refused once finished.
func (s *Service) SaveAnswer(ctx context.Context, id, userID int64, pos int, text string) error {
	if len(text) > 50000 {
		text = text[:50000]
	}
	tag, err := s.DB.Exec(ctx, `UPDATE written_answers wa SET answer = $4, updated_at = now()
		FROM written_attempts a WHERE a.id = wa.attempt_id AND a.id = $1 AND a.user_id = $2 AND wa.position = $3
		  AND a.status = 'running' AND (a.deadline_at IS NULL OR a.deadline_at + $5::interval > now())`,
		id, userID, pos, text, Grace.String())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrFinished
	}
	return nil
}

// Reveal records that a practice question's model answer was opened.
func (s *Service) Reveal(ctx context.Context, id, userID int64, pos int) error {
	_, err := s.DB.Exec(ctx, `UPDATE written_answers wa SET revealed = true FROM written_attempts a
		WHERE a.id = wa.attempt_id AND a.id = $1 AND a.user_id = $2 AND wa.position = $3 AND (a.practice OR a.status = 'submitted')`,
		id, userID, pos)
	return err
}

// Check saves the self-assessment of one question: ticked key points and marks.
// Allowed in practice (after opening the answer) and after submitting.
func (s *Service) Check(ctx context.Context, id, userID int64, pos int, checked []int, marks *float64) error {
	var limit float64
	var npoints int
	err := s.DB.QueryRow(ctx, `SELECT wa.marks::float8, cardinality(wq.key_points) FROM written_answers wa
		JOIN written_attempts a ON a.id = wa.attempt_id JOIN written_questions wq ON wq.id = wa.question_id
		WHERE a.id = $1 AND a.user_id = $2 AND wa.position = $3 AND (a.practice OR a.status = 'submitted')`, id, userID, pos).Scan(&limit, &npoints)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	var clean []int16
	for _, c := range checked {
		if c >= 0 && c < npoints && !slices.Contains(clean, int16(c)) {
			clean = append(clean, int16(c))
		}
	}
	if marks != nil {
		m := math.Round(math.Max(0, math.Min(*marks, limit))*2) / 2 // half marks
		marks = &m
	}
	_, err = s.DB.Exec(ctx, `UPDATE written_answers SET checked = $4, self_marks = $5, revealed = true, updated_at = now()
		WHERE attempt_id = $1 AND position = $3 AND EXISTS (SELECT 1 FROM written_attempts WHERE id = $1 AND user_id = $2)`,
		id, userID, pos, nonNil16(clean), marks)
	return err
}

func nonNil16(v []int16) []int16 {
	if v == nil {
		return []int16{}
	}
	return v
}

// Submit finishes the attempt; then the model answers open for self-marking.
func (s *Service) Submit(ctx context.Context, id, userID int64) error {
	_, err := s.DB.Exec(ctx, `UPDATE written_attempts SET status = 'submitted', submitted_at = least(now(), coalesce(deadline_at + $3::interval, now()))
		WHERE id = $1 AND user_id = $2 AND status = 'running'`, id, userID, Grace.String())
	return err
}

// Abandon discards a running attempt.
func (s *Service) Abandon(ctx context.Context, id, userID int64) error {
	_, err := s.DB.Exec(ctx, `UPDATE written_attempts SET status = 'abandoned' WHERE id = $1 AND user_id = $2 AND status = 'running'`, id, userID)
	return err
}

// HistoryRow is one of the student's written tests.
type HistoryRow struct {
	ID         int64
	Title      string
	Practice   bool
	Status     string
	StartedAt  time.Time
	Questions  int
	TotalMarks float64
	Score      float64
	Marked     int
}

func (h HistoryRow) Pct() int {
	if h.TotalMarks <= 0 {
		return 0
	}
	return int(math.Round(h.Score / h.TotalMarks * 100))
}

func (s *Service) History(ctx context.Context, userID int64, limit int) ([]HistoryRow, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT a.id, a.title, a.practice, CASE WHEN a.status = 'running' AND a.deadline_at + $3::interval < now() THEN 'submitted' ELSE a.status END,
		       a.started_at, count(wa.*), a.total_marks::float8, coalesce(sum(wa.self_marks), 0)::float8, count(wa.self_marks)
		FROM written_attempts a LEFT JOIN written_answers wa ON wa.attempt_id = a.id
		WHERE a.user_id = $1 AND a.status <> 'abandoned'
		GROUP BY a.id ORDER BY a.id DESC LIMIT $2`, userID, limit, Grace.String())
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (HistoryRow, error) {
		var h HistoryRow
		err := r.Scan(&h.ID, &h.Title, &h.Practice, &h.Status, &h.StartedAt, &h.Questions, &h.TotalMarks, &h.Score, &h.Marked)
		return h, err
	})
}

// PaperKey is the set key of a past paper.
func PaperKey(exam, year string) string { return "paper|" + strings.ToLower(exam) + "|" + year }

// ── admin ──────────────────────────────────────────────────────────────

// AdminRow is a question in the staff list.
type AdminRow struct {
	ID       int64
	Kind     string
	Subject  string
	Topic    string
	Prompt   string
	Marks    float64
	Source   string
	Status   string
	Note     string
	Points   int
	Answered int
}

func (r AdminRow) KindLabel() string { return KindLabels[r.Kind] }

// AdminList lists written questions for staff, newest first; status "" = all but retired.
func (s *Service) AdminList(ctx context.Context, status, search string, limit int) ([]AdminRow, map[string]int, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT wq.id, wq.kind, sj.name, t.name, wq.prompt, wq.marks::float8, trim(wq.exam_name || ' ' || wq.exam_year),
		       wq.status, wq.note, cardinality(wq.key_points),
		       (SELECT count(*) FROM written_answers wa WHERE wa.question_id = wq.id)
		FROM written_questions wq JOIN topics t ON t.id = wq.topic_id JOIN subjects sj ON sj.id = t.subject_id
		WHERE (($1 = '' AND wq.status <> 'retired') OR wq.status = $1)
		  AND ($2 = '' OR wq.prompt_search LIKE '%' || $2 || '%' OR lower(wq.exam_name) LIKE '%' || lower($2) || '%')
		ORDER BY wq.id DESC LIMIT $3`, status, question.SearchKey(search), limit)
	if err != nil {
		return nil, nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (AdminRow, error) {
		var x AdminRow
		err := r.Scan(&x.ID, &x.Kind, &x.Subject, &x.Topic, &x.Prompt, &x.Marks, &x.Source, &x.Status, &x.Note, &x.Points, &x.Answered)
		return x, err
	})
	if err != nil {
		return nil, nil, err
	}
	counts := map[string]int{}
	crows, err := s.DB.Query(ctx, `SELECT status, count(*) FROM written_questions GROUP BY status`)
	if err != nil {
		return nil, nil, err
	}
	defer crows.Close()
	for crows.Next() {
		var st string
		var n int
		if err := crows.Scan(&st, &n); err != nil {
			return nil, nil, err
		}
		counts[st] = n
	}
	return list, counts, crows.Err()
}

// SetStatus publishes, sends to review or retires a written question.
func (s *Service) SetStatus(ctx context.Context, id int64, status string) error {
	if status != "published" && status != "review" && status != "retired" {
		return errors.New("bad status")
	}
	_, err := s.DB.Exec(ctx, `UPDATE written_questions SET status = $2, updated_at = now() WHERE id = $1`, id, status)
	return err
}
