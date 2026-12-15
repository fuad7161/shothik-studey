package exam

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Global exams: staff set one exam for everyone, optionally inside a window
// (opens / closes), and every student sees where they rank. The ranking stays
// up for good.
//
// Fairness rules:
//   - a student's FIRST attempt on the exam is the only one that can be
//     ranked; later attempts are for practice;
//   - it must be a timed attempt (practice mode shows answers), finished
//     (submitted or timed out), and started inside the window if there is one;
//   - higher score first; on a tie, the one who used less time.

// ErrNotOpen means a global exam's window hasn't opened yet.
var ErrNotOpen = errors.New("this exam hasn't opened yet")

// RankRow is one line of a ranking.
type RankRow struct {
	Rank      int
	AttemptID int64
	UserID    int64
	Name      string
	Score     float64
	Total     float64
	Correct   int
	Wrong     int
	TimeMs    int64
}

// Pct is the score as a percentage of the total.
func (r RankRow) Pct() float64 {
	if r.Total <= 0 {
		return 0
	}
	return max(0, r.Score/r.Total*100)
}

// TopPct is the place as "top N%" of total (1–100, rounded up).
func (r RankRow) TopPct(total int) int {
	if total <= 0 {
		return 0
	}
	return max(1, (r.Rank*100+total-1)/total)
}

// ShortName shows "Fuad H." instead of a full name: enough to recognise
// yourself, not enough to find a stranger.
func ShortName(name string) string {
	f := strings.Fields(name)
	switch {
	case len(f) == 0:
		return "Student"
	case len(f) == 1:
		return f[0]
	}
	last := []rune(f[len(f)-1])
	return f[0] + " " + string(last[0]) + "."
}

// ranked is the ranking of one exam as a SQL fragment: $1 = exam id.
const ranked = `
	WITH firsts AS (
		SELECT DISTINCT ON (a.user_id) a.*
		FROM attempts a WHERE a.exam_id = $1
		ORDER BY a.user_id, a.id
	), ok AS (
		SELECT f.* FROM firsts f JOIN exams e ON e.id = f.exam_id
		WHERE NOT f.practice AND f.status IN ('submitted','expired')
		  AND (e.starts_at IS NULL OR f.started_at >= e.starts_at)
		  AND (e.ends_at IS NULL OR f.started_at <= e.ends_at)
	), ranked AS (
		SELECT ok.id, ok.user_id, coalesce(ok.score, 0)::float8 AS score, coalesce(ok.total_marks, 0)::float8 AS total,
		       coalesce(ok.correct_count, 0) AS correct, coalesce(ok.wrong_count, 0) AS wrong,
		       coalesce(ok.time_spent_ms, 0) AS time_ms,
		       rank() OVER (ORDER BY ok.score DESC NULLS LAST, coalesce(ok.time_spent_ms, 0)) AS r,
		       count(*) OVER () AS n
		FROM ok
	)`

func scanRank(row pgx.Row, n *int) (RankRow, error) {
	var r RankRow
	err := row.Scan(&r.AttemptID, &r.UserID, &r.Name, &r.Score, &r.Total, &r.Correct, &r.Wrong, &r.TimeMs, &r.Rank, n)
	r.Name = ShortName(r.Name)
	return r, err
}

// sweep finishes this exam's attempts whose time ran out, so the ranking is current.
func (s *Service) sweep(ctx context.Context, examID int64) error {
	return s.sweepExams(ctx, []int64{examID})
}

// sweepExams is sweep for several exams in one query (usually nothing is due).
func (s *Service) sweepExams(ctx context.Context, examIDs []int64) error {
	rows, err := s.DB.Query(ctx, `SELECT id, user_id FROM attempts WHERE exam_id = ANY($1) AND status = 'running'
		AND deadline_at < now() - $2::interval`, examIDs, Grace.String())
	if err != nil {
		return err
	}
	type due struct{ id, uid int64 }
	var dues []due
	for rows.Next() {
		var d due
		if err := rows.Scan(&d.id, &d.uid); err != nil {
			return err
		}
		dues = append(dues, d)
	}
	rows.Close()
	for _, d := range dues {
		if _, err := s.Load(ctx, d.id, d.uid, false); err != nil {
			return err
		}
	}
	return rows.Err()
}

// Ranking returns the top limit rows, the student's own row (nil if not
// ranked) and how many are ranked in all.
func (s *Service) Ranking(ctx context.Context, examID, userID int64, limit int) (top []RankRow, mine *RankRow, total int, err error) {
	if err = s.sweep(ctx, examID); err != nil {
		return
	}
	rows, err := s.DB.Query(ctx, ranked+`
		SELECT r.id, r.user_id, coalesce(u.name, ''), r.score, r.total, r.correct, r.wrong, r.time_ms, r.r, r.n
		FROM ranked r JOIN users u ON u.id = r.user_id
		WHERE r.r <= $2 OR r.user_id = $3
		ORDER BY r.r, r.id`, examID, limit, userID)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var r RankRow
		if r, err = scanRank(rows, &total); err != nil {
			return
		}
		if r.UserID == userID {
			m := r
			mine = &m
		}
		if r.Rank <= limit {
			top = append(top, r)
		}
	}
	err = rows.Err()
	return
}

// AttemptRank is the rank of one attempt, if it is the ranked one (else nil).
func (s *Service) AttemptRank(ctx context.Context, examID, attemptID int64) (*RankRow, int, error) {
	if err := s.sweep(ctx, examID); err != nil {
		return nil, 0, err
	}
	var n int
	r, err := scanRank(s.DB.QueryRow(ctx, ranked+`
		SELECT r.id, r.user_id, coalesce(u.name, ''), r.score, r.total, r.correct, r.wrong, r.time_ms, r.r, r.n
		FROM ranked r JOIN users u ON u.id = r.user_id WHERE r.id = $2`, examID, attemptID), &n)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	return &r, n, nil
}

// GlobalCard is a global exam as one student sees it.
type GlobalCard struct {
	*Exam
	Ranked    int      // students in the ranking
	MyRank    int      // 0 = not ranked
	MyPct     float64  // score of the ranked attempt
	MyDone    bool     // has finished any attempt
	Used      bool     // already used the one ranked chance (any attempt started)
	MyRunning int64    // running attempt id
	Top       []string // first names of the top three
}

// Globals lists published global exams, live and upcoming first, with the
// student's place. It takes a fixed number of round trips however many global
// exams there are (the database is far away).
func (s *Service) Globals(ctx context.Context, userID int64) ([]GlobalCard, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+examCols+` FROM exams e
		WHERE e.published AND e.mode <> 'custom' AND coalesce((e.rules->>'global')::boolean, false)
		ORDER BY coalesce(e.ends_at, 'infinity') < now(), coalesce(e.starts_at, e.created_at) DESC, e.id DESC`)
	if err != nil {
		return nil, err
	}
	var out []GlobalCard
	var ids []int64
	idx := map[int64]int{}
	for rows.Next() {
		e, err := scanExam(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		idx[e.ID] = len(out)
		ids = append(ids, e.ID)
		out = append(out, GlobalCard{Exam: e})
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(out) == 0 {
		return out, err
	}
	if err := s.sweepExams(ctx, ids); err != nil {
		return nil, err
	}
	// every exam's ranking at once: how many are ranked, the student's place, the top three names
	rows, err = s.DB.Query(ctx, `
		WITH firsts AS (
			SELECT DISTINCT ON (a.exam_id, a.user_id) a.*
			FROM attempts a WHERE a.exam_id = ANY($1)
			ORDER BY a.exam_id, a.user_id, a.id
		), ok AS (
			SELECT f.* FROM firsts f JOIN exams e ON e.id = f.exam_id
			WHERE NOT f.practice AND f.status IN ('submitted','expired')
			  AND (e.starts_at IS NULL OR f.started_at >= e.starts_at)
			  AND (e.ends_at IS NULL OR f.started_at <= e.ends_at)
		), r AS (
			SELECT ok.exam_id, ok.user_id, greatest(coalesce(ok.score, 0), 0) / nullif(ok.total_marks, 0) * 100 AS pct,
			       rank() OVER (PARTITION BY ok.exam_id ORDER BY ok.score DESC NULLS LAST, coalesce(ok.time_spent_ms, 0)) AS rk,
			       row_number() OVER (PARTITION BY ok.exam_id ORDER BY ok.score DESC NULLS LAST, coalesce(ok.time_spent_ms, 0), ok.id) AS pos
			FROM ok
		)
		SELECT r.exam_id, count(*),
		       coalesce(min(r.rk) FILTER (WHERE r.user_id = $2), 0),
		       coalesce(max(r.pct) FILTER (WHERE r.user_id = $2), 0)::float8,
		       coalesce(array_agg(coalesce(u.name, '') ORDER BY r.pos) FILTER (WHERE r.pos <= 3), '{}')
		FROM r JOIN users u ON u.id = r.user_id
		GROUP BY r.exam_id`, ids, userID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var c GlobalCard
		var top []string
		if err := rows.Scan(&id, &c.Ranked, &c.MyRank, &c.MyPct, &top); err != nil {
			rows.Close()
			return nil, err
		}
		g := &out[idx[id]]
		g.Ranked, g.MyRank, g.MyPct = c.Ranked, c.MyRank, c.MyPct
		for _, n := range top {
			g.Top = append(g.Top, ShortName(n))
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// the student's own attempts on each
	rows, err = s.DB.Query(ctx, `
		SELECT exam_id, bool_or(status IN ('submitted','expired')), true,
		       coalesce(max(id) FILTER (WHERE status = 'running'), 0)
		FROM attempts WHERE exam_id = ANY($1) AND user_id = $2 GROUP BY exam_id`, ids, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var done, used bool
		var running int64
		if err := rows.Scan(&id, &done, &used, &running); err != nil {
			return nil, err
		}
		g := &out[idx[id]]
		g.MyDone, g.Used, g.MyRunning = done, used, running
	}
	return out, rows.Err()
}

// Opens returns how long until the window opens (0 if open or no window).
func (e *Exam) Opens() time.Duration {
	if e.StartsAt == nil {
		return 0
	}
	return max(0, time.Until(*e.StartsAt))
}
