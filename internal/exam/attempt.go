package exam

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	mrand "math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"shothik/internal/platform/db"
)

// Grace allows for network lag: answers sent up to this long after the
// deadline still count. The timer shown to students never includes it.
const Grace = 30 * time.Second

type Option struct {
	ID   int64  `json:"id"`
	Body string `json:"body"`
}

// Item is one question inside an attempt.
type Item struct {
	Pos        int      `json:"pos"`
	QuestionID int64    `json:"qid"`
	Lang       string   `json:"lang"`
	Stem       string   `json:"stem"`
	Subject    string   `json:"subject"`
	Topic      string   `json:"topic"`
	Difficulty int      `json:"diff"`
	Source     string   `json:"source"`
	Options    []Option `json:"options"`
	Marks      float64  `json:"-"`
	// student state
	Answer  int64 `json:"answer"` // option id, 0 = none
	Marked  bool  `json:"marked"`
	TimeMs  int   `json:"time_ms"`
	Changes int   `json:"changes"`
	// only filled once the answer may be shown (finished attempt, or practice after answering)
	CorrectID   int64  `json:"correct,omitempty"`
	Explanation string `json:"expl,omitempty"`
	IsCorrect   *bool  `json:"-"`
}

// Status of the item for the result page.
func (it *Item) Result() string {
	switch {
	case it.Answer == 0:
		return "skipped"
	case it.IsCorrect != nil && *it.IsCorrect:
		return "correct"
	}
	return "wrong"
}

// Index of an option id in the display order, or -1.
func (it *Item) Index(id int64) int {
	for i, o := range it.Options {
		if o.ID == id {
			return i
		}
	}
	return -1
}

type Attempt struct {
	ID           int64
	UserID       int64
	UserName     string
	ExamID       int64
	Title        string
	Mode         string
	Practice     bool
	Status       string
	IsFirst      bool
	StartedAt    time.Time
	Deadline     *time.Time
	SubmittedAt  *time.Time
	DurationSec  int
	NegativeMark float64
	PassMark     float64
	TotalMarks   float64
	Score        float64
	NegativeLost float64
	Correct      int
	Wrong        int
	Skipped      int
	TimeSpentMs  int64
	Back         string         // prep page a mock or past paper came from ("" otherwise)
	PrepKey      string         // rules.key of a prep set: "paper|ntrca|16th", "mock|bcs|full", "ca|2026-12"
	Beat         int            // past paper: % of other students' first attempts this one beat
	BeatOf       int            // how many other students; Beat is shown once this reaches MinPaperTakers
	Saved        map[int64]bool // question id → bookmarked by the viewer
	Global       bool           // a global exam: the result shows the rank
	RankRow      *RankRow       // this attempt's place (nil = not the ranked attempt)
	Ranked       int            // students in the ranking
	Items        []Item
}

func (a *Attempt) Running() bool { return a.Status == "running" }

// SecondsLeft until the deadline (not counting Grace); -1 when untimed.
func (a *Attempt) SecondsLeft() int {
	if a.Deadline == nil {
		return -1
	}
	return max(0, int(time.Until(*a.Deadline).Seconds()))
}

func (a *Attempt) Pct() float64 {
	if a.TotalMarks <= 0 {
		return 0
	}
	return max(0, a.Score/a.TotalMarks*100)
}

func (a *Attempt) Accuracy() int {
	if a.Correct+a.Wrong == 0 {
		return 0
	}
	return a.Correct * 100 / (a.Correct + a.Wrong)
}

func (a *Attempt) Passed() bool { return a.PassMark > 0 && a.Score >= a.PassMark }

// SubjectScore is one row of the per-subject breakdown.
type SubjectScore struct {
	Subject                  string
	Total, Correct, Wrong, N int
}

func (s SubjectScore) Pct() int {
	if s.Total == 0 {
		return 0
	}
	return s.Correct * 100 / s.Total
}

func (a *Attempt) BySubject() []SubjectScore {
	var out []SubjectScore
	idx := map[string]int{}
	for _, it := range a.Items {
		i, ok := idx[it.Subject]
		if !ok {
			i = len(out)
			idx[it.Subject] = i
			out = append(out, SubjectScore{Subject: it.Subject})
		}
		out[i].Total++
		switch it.Result() {
		case "correct":
			out[i].Correct++
		case "wrong":
			out[i].Wrong++
		}
	}
	return out
}

// ── starting ───────────────────────────────────────────────────────────

// Start returns the student's running attempt on this exam, or creates one.
// allowHidden lets staff try an exam before publishing it.
func (s *Service) Start(ctx context.Context, userID, examID int64, practice, allowHidden bool) (int64, error) {
	e, err := s.Get(ctx, examID)
	if err != nil {
		return 0, err
	}
	if e.Mode == "custom" && e.CreatedBy != userID {
		return 0, ErrNotFound
	}
	if !e.Published && e.Mode != "custom" && !allowHidden {
		return 0, ErrNotFound
	}
	if e.Global && e.Window() == WindowUpcoming && !allowHidden {
		return 0, ErrNotOpen
	}
	if e.Mode == "custom" && e.DurationSec == 0 { // quick practice; prep sets (mocks, papers) have a timer
		practice = true
	}
	var running int64
	err = s.DB.QueryRow(ctx, `SELECT id FROM attempts WHERE user_id = $1 AND exam_id = $2 AND status = 'running' AND practice = $3
		ORDER BY id DESC LIMIT 1`, userID, examID, practice).Scan(&running)
	if err == nil {
		a, err := s.Load(ctx, running, userID, false)
		if err != nil {
			return 0, err
		}
		if a.Running() { // Load expires it if the time ran out
			return running, nil
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}

	var id int64
	err = db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		var seedB [8]byte
		_, _ = rand.Read(seedB[:])
		seed := int64(binary.LittleEndian.Uint64(seedB[:]) >> 1)
		var deadline *time.Time
		now := time.Now().UTC().Truncate(time.Microsecond)
		if !practice && e.DurationSec > 0 {
			d := now.Add(time.Duration(e.DurationSec) * time.Second)
			deadline = &d
		}
		err := tx.QueryRow(ctx, `
			INSERT INTO attempts (user_id, exam_id, is_first, shuffle_seed, started_at, deadline_at, practice, total_marks)
			VALUES ($1, $2, NOT EXISTS (SELECT 1 FROM attempts WHERE user_id = $1 AND exam_id = $2 AND status IN ('submitted','expired')),
			        $3, $4, $5, $6, (SELECT coalesce(sum(marks), 0) FROM exam_questions WHERE exam_id = $2))
			RETURNING id`, userID, examID, seed, now, deadline, practice).Scan(&id)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT eq.question_id, q.current_version_id, eq.marks::float8,
			       array_agg(o.id ORDER BY o.position)
			FROM exam_questions eq
			JOIN questions q ON q.id = eq.question_id
			JOIN question_options o ON o.version_id = q.current_version_id
			WHERE eq.exam_id = $1
			GROUP BY eq.question_id, eq.position, q.current_version_id, eq.marks
			ORDER BY eq.position`, examID)
		if err != nil {
			return err
		}
		type row struct {
			qid, vid int64
			marks    float64
			opts     []int64
		}
		var items []row
		for rows.Next() {
			var r row
			if err := rows.Scan(&r.qid, &r.vid, &r.marks, &r.opts); err != nil {
				return err
			}
			items = append(items, r)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if len(items) == 0 {
			return ErrNoQuestns
		}
		rng := mrand.New(mrand.NewPCG(uint64(seed), 7))
		if (e.Mode == "custom" && e.PrepKey == "") || e.Mode == "practice" || e.Mode == "topic" { // mocks keep section order, papers the paper's
			rng.Shuffle(len(items), func(i, j int) { items[i], items[j] = items[j], items[i] })
		}
		batch := &pgx.Batch{}
		for pos, it := range items {
			if e.Shuffle {
				rng.Shuffle(len(it.opts), func(i, j int) { it.opts[i], it.opts[j] = it.opts[j], it.opts[i] })
			}
			batch.Queue(`INSERT INTO attempt_items (attempt_id, position, question_id, version_id, option_ids, marks, created_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7)`, id, pos, it.qid, it.vid, it.opts, it.marks, now)
		}
		return tx.SendBatch(ctx, batch).Close()
	})
	return id, err
}

// ── loading ────────────────────────────────────────────────────────────

// Load returns an attempt with its questions. reveal adds correct answers and
// explanations; it is forced on for finished attempts and, in practice mode,
// for answered questions. Staff may load anyone's attempt (userID < 0).
func (s *Service) Load(ctx context.Context, id, userID int64, reveal bool) (*Attempt, error) {
	a, err := s.head(ctx, id)
	if err != nil {
		return nil, err
	}
	if userID >= 0 && a.UserID != userID {
		return nil, ErrNoAccess
	}
	if a.Running() && a.Deadline != nil && time.Now().After(a.Deadline.Add(Grace)) {
		if err := s.finish(ctx, a, "expired"); err != nil {
			return nil, err
		}
		if a, err = s.head(ctx, id); err != nil {
			return nil, err
		}
	}
	if !a.Running() {
		reveal = true
	}
	rows, err := s.DB.Query(ctx, `
		SELECT ai.position, ai.question_id, v.lang, v.stem, sj.name, t.name, coalesce(q.difficulty_manual, 0),
		       coalesce((SELECT string_agg(trim(qs.exam_name || ' ' || qs.exam_year), ', ') FROM question_sources qs
		                 WHERE qs.question_id = ai.question_id AND qs.kind = 'previous_year'), ''),
		       ai.option_ids, ai.marks::float8, coalesce(ai.option_id, 0), ai.marked, ai.time_ms, ai.changes, ai.is_correct,
		       v.explanation,
		       (SELECT o.id FROM question_options o WHERE o.version_id = ai.version_id AND o.is_correct LIMIT 1),
		       (SELECT array_agg(o.body ORDER BY array_position(ai.option_ids, o.id)) FROM question_options o WHERE o.id = ANY(ai.option_ids))
		FROM attempt_items ai
		JOIN question_versions v ON v.id = ai.version_id
		JOIN questions q ON q.id = ai.question_id
		JOIN topics t ON t.id = q.topic_id JOIN subjects sj ON sj.id = t.subject_id
		WHERE ai.attempt_id = $1 AND ai.created_at = $2
		ORDER BY ai.position`, id, a.StartedAt)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var it Item
		var optIDs []int64
		var bodies []string
		var expl string
		var correct int64
		if err := rows.Scan(&it.Pos, &it.QuestionID, &it.Lang, &it.Stem, &it.Subject, &it.Topic, &it.Difficulty,
			&it.Source, &optIDs, &it.Marks, &it.Answer, &it.Marked, &it.TimeMs, &it.Changes, &it.IsCorrect,
			&expl, &correct, &bodies); err != nil {
			return nil, err
		}
		for i, oid := range optIDs {
			body := ""
			if i < len(bodies) {
				body = bodies[i]
			}
			it.Options = append(it.Options, Option{ID: oid, Body: body})
		}
		if reveal || (a.Practice && it.Answer != 0) {
			it.CorrectID, it.Explanation = correct, expl
		}
		a.Items = append(a.Items, it)
	}
	return a, rows.Err()
}

func (s *Service) head(ctx context.Context, id int64) (*Attempt, error) {
	var a Attempt
	err := s.DB.QueryRow(ctx, `
		SELECT a.id, a.user_id, coalesce(u.name, u.email, ''), a.exam_id, e.title, e.mode, a.practice, a.status, a.is_first,
		       a.started_at, a.deadline_at, a.submitted_at, coalesce(e.duration_sec, 0), e.negative_mark::float8,
		       coalesce(e.pass_mark, 0)::float8, coalesce(a.total_marks, 0)::float8, coalesce(a.score, 0)::float8,
		       coalesce(a.negative_lost, 0)::float8, coalesce(a.correct_count, 0), coalesce(a.wrong_count, 0),
		       coalesce(a.skipped_count, 0), coalesce(a.time_spent_ms, 0), coalesce(e.rules->>'back', ''),
		       coalesce(e.rules->>'key', '')
		FROM attempts a JOIN exams e ON e.id = a.exam_id JOIN users u ON u.id = a.user_id
		WHERE a.id = $1`, id).Scan(
		&a.ID, &a.UserID, &a.UserName, &a.ExamID, &a.Title, &a.Mode, &a.Practice, &a.Status, &a.IsFirst,
		&a.StartedAt, &a.Deadline, &a.SubmittedAt, &a.DurationSec, &a.NegativeMark, &a.PassMark, &a.TotalMarks,
		&a.Score, &a.NegativeLost, &a.Correct, &a.Wrong, &a.Skipped, &a.TimeSpentMs, &a.Back, &a.PrepKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &a, err
}

// ── saving answers ─────────────────────────────────────────────────────

// AnswerIn is one change sent by the exam page.
type AnswerIn struct {
	Pos     int   `json:"pos"`
	Answer  int64 `json:"answer"` // option id, 0 clears
	Marked  bool  `json:"marked"`
	TimeMs  int   `json:"time_ms"`
	Changes int   `json:"changes"`
	Seq     int64 `json:"seq"`
}

// Reveal is returned in practice mode once a question is answered.
type Reveal struct {
	Pos         int    `json:"pos"`
	CorrectID   int64  `json:"correct"`
	Explanation string `json:"expl"`
}

// Save stores answers. Stale autosaves (lower seq) and changes to an answered
// practice question are ignored. After the deadline (+Grace) nothing is saved.
func (s *Service) Save(ctx context.Context, id, userID int64, in []AnswerIn) ([]Reveal, error) {
	a, err := s.head(ctx, id)
	if err != nil {
		return nil, err
	}
	if a.UserID != userID {
		return nil, ErrNoAccess
	}
	if !a.Running() || (a.Deadline != nil && time.Now().After(a.Deadline.Add(Grace))) {
		return nil, ErrFinished
	}
	var reveals []Reveal
	err = db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		for _, x := range in {
			if x.Pos < 0 || x.Pos > 1000 || x.TimeMs < 0 || x.Changes < 0 || x.Changes > 1000 {
				continue
			}
			var opts []int64
			var cur int64
			err := tx.QueryRow(ctx, `SELECT option_ids, coalesce(option_id, 0) FROM attempt_items
				WHERE attempt_id = $1 AND position = $2 AND created_at = $3 FOR UPDATE`, id, x.Pos, a.StartedAt).Scan(&opts, &cur)
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			if x.Answer != 0 && !slices.Contains(opts, x.Answer) {
				continue // not an option of this question
			}
			if a.Practice && cur != 0 {
				x.Answer = cur // practice answers lock once revealed
			}
			_, err = tx.Exec(ctx, `
				UPDATE attempt_items SET
				    option_id   = nullif($4::bigint, 0),
				    is_correct  = CASE WHEN $4 = 0 THEN NULL ELSE (SELECT is_correct FROM question_options WHERE id = $4) END,
				    answered_at = CASE WHEN coalesce(option_id, 0) <> $4 THEN now() ELSE answered_at END,
				    marked = $5, time_ms = greatest(time_ms, least($6, 3600000)), changes = $7, client_seq = $8
				WHERE attempt_id = $1 AND position = $2 AND created_at = $3 AND client_seq < $8`,
				id, x.Pos, a.StartedAt, x.Answer, x.Marked, x.TimeMs, x.Changes, x.Seq)
			if err != nil {
				return err
			}
			if a.Practice && x.Answer != 0 {
				var r Reveal
				r.Pos = x.Pos
				if err := tx.QueryRow(ctx, `
					SELECT o.id, v.explanation FROM attempt_items ai
					JOIN question_versions v ON v.id = ai.version_id
					JOIN question_options o ON o.version_id = ai.version_id AND o.is_correct
					WHERE ai.attempt_id = $1 AND ai.position = $2 AND ai.created_at = $3 LIMIT 1`, id, x.Pos, a.StartedAt).
					Scan(&r.CorrectID, &r.Explanation); err != nil {
					return err
				}
				reveals = append(reveals, r)
			}
		}
		return nil
	})
	return reveals, err
}

// Submit finishes the attempt and scores it.
func (s *Service) Submit(ctx context.Context, id, userID int64) error {
	a, err := s.head(ctx, id)
	if err != nil {
		return err
	}
	if a.UserID != userID {
		return ErrNoAccess
	}
	if !a.Running() {
		return nil // already scored; submitting twice is fine
	}
	status := "submitted"
	if a.Deadline != nil && time.Now().After(a.Deadline.Add(Grace)) {
		status = "expired"
	}
	return s.finish(ctx, a, status)
}

func (s *Service) finish(ctx context.Context, a *Attempt, status string) error {
	_, err := s.DB.Exec(ctx, `
		WITH t AS (
			SELECT count(*) FILTER (WHERE is_correct)                         AS correct,
			       count(*) FILTER (WHERE option_id IS NOT NULL AND NOT is_correct) AS wrong,
			       count(*) FILTER (WHERE option_id IS NULL)                   AS skipped,
			       coalesce(sum(marks) FILTER (WHERE is_correct), 0)           AS got,
			       coalesce(sum(time_ms), 0)                                   AS ms
			FROM attempt_items WHERE attempt_id = $1 AND created_at = $2)
		UPDATE attempts SET status = $3, submitted_at = now(),
		       correct_count = t.correct, wrong_count = t.wrong, skipped_count = t.skipped,
		       negative_lost = t.wrong * $4::numeric, score = t.got - t.wrong * $4::numeric, time_spent_ms = t.ms
		FROM t WHERE attempts.id = $1 AND attempts.status = 'running'`, a.ID, a.StartedAt, status, a.NegativeMark)
	return err
}

// Abandon ends a running attempt without counting it (e.g. "start over").
func (s *Service) Abandon(ctx context.Context, id, userID int64) error {
	_, err := s.DB.Exec(ctx, `UPDATE attempts SET status = 'abandoned', submitted_at = now()
		WHERE id = $1 AND user_id = $2 AND status = 'running'`, id, userID)
	return err
}

// ── history & stats ────────────────────────────────────────────────────

type HistoryRow struct {
	ID          int64
	ExamID      int64
	Title       string
	Mode        string
	Practice    bool
	Status      string
	StartedAt   time.Time
	Score       float64
	TotalMarks  float64
	Correct     int
	Wrong       int
	Skipped     int
	Questions   int
	TimeSpentMs int64
	UserName    string
}

func (h HistoryRow) Pct() int {
	if h.TotalMarks <= 0 {
		return 0
	}
	return max(0, int(h.Score/h.TotalMarks*100))
}

// History lists attempts, newest first. userID 0 = everyone (admin), examID 0 = all exams.
func (s *Service) History(ctx context.Context, userID, examID int64, limit int) ([]HistoryRow, error) {
	// finish timed-out attempts first so the list is honest
	rows, err := s.DB.Query(ctx, `SELECT id, user_id FROM attempts WHERE status = 'running' AND deadline_at < now() - $1::interval
		AND ($2 = 0 OR user_id = $2)`, Grace.String(), userID)
	if err != nil {
		return nil, err
	}
	type due struct{ id, uid int64 }
	var dues []due
	for rows.Next() {
		var d due
		if err := rows.Scan(&d.id, &d.uid); err != nil {
			return nil, err
		}
		dues = append(dues, d)
	}
	rows.Close()
	for _, d := range dues {
		if _, err := s.Load(ctx, d.id, d.uid, false); err != nil {
			return nil, err
		}
	}

	rows, err = s.DB.Query(ctx, `
		SELECT a.id, a.exam_id, e.title, e.mode, a.practice, a.status, a.started_at, coalesce(a.score, 0)::float8,
		       coalesce(a.total_marks, 0)::float8, coalesce(a.correct_count, 0), coalesce(a.wrong_count, 0),
		       coalesce(a.skipped_count, 0), (SELECT count(*) FROM exam_questions eq WHERE eq.exam_id = a.exam_id),
		       coalesce(a.time_spent_ms, 0), coalesce(u.name, u.email, '')
		FROM attempts a JOIN exams e ON e.id = a.exam_id JOIN users u ON u.id = a.user_id
		WHERE ($1 = 0 OR a.user_id = $1) AND ($2 = 0 OR a.exam_id = $2) AND a.status <> 'abandoned'
		ORDER BY a.id DESC LIMIT $3`, userID, examID, limit)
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

type UserStats struct {
	Finished  int
	Answered  int
	Correct   int
	AvgPct    int
	Streak    int // days in a row with at least one finished attempt, ending today or yesterday
	LastTitle string
}

func (u UserStats) Accuracy() int {
	if u.Answered == 0 {
		return 0
	}
	return u.Correct * 100 / u.Answered
}

func (s *Service) Stats(ctx context.Context, userID int64) (UserStats, error) {
	var st UserStats
	err := s.DB.QueryRow(ctx, `
		SELECT count(*), coalesce(sum(correct_count + wrong_count), 0), coalesce(sum(correct_count), 0),
		       coalesce(avg(greatest(score, 0) / nullif(total_marks, 0)) * 100, 0)::int
		FROM attempts WHERE user_id = $1 AND status IN ('submitted','expired')`, userID).
		Scan(&st.Finished, &st.Answered, &st.Correct, &st.AvgPct)
	if err != nil {
		return st, err
	}
	rows, err := s.DB.Query(ctx, `SELECT DISTINCT (submitted_at AT TIME ZONE 'Asia/Dhaka')::date d FROM attempts
		WHERE user_id = $1 AND status IN ('submitted','expired') ORDER BY d DESC LIMIT 400`, userID)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	dhaka := time.FixedZone("BDT", 6*3600)
	expect := time.Now().In(dhaka).Truncate(24 * time.Hour)
	first := true
	for rows.Next() {
		var d time.Time
		if err := rows.Scan(&d); err != nil {
			return st, err
		}
		day := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, dhaka)
		today := time.Date(expect.Year(), expect.Month(), expect.Day(), 0, 0, 0, 0, dhaka)
		if first && day.Equal(today.AddDate(0, 0, -1)) {
			today = today.AddDate(0, 0, -1) // streak still alive if nothing yet today
		}
		first = false
		if !day.Equal(today.AddDate(0, 0, -st.Streak)) {
			break
		}
		st.Streak++
	}
	return st, rows.Err()
}

// ModeLabel for templates.
func ModeLabel(m string) string {
	if l, ok := Modes[m]; ok {
		return l
	}
	return strings.ReplaceAll(m, "_", " ")
}
