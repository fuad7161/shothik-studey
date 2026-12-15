package exam

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// Insights are the numbers on a student's home page: what they've done,
// where they stand among all students, their subjects and their activity.
type Insights struct {
	Solved      int   // questions answered (finished attempts)
	Correct     int   // of those, right
	StudyMs     int64 // time spent in finished attempts
	Mocks       int   // finished mock tests (exam-pattern and custom)
	Papers      int   // finished past papers
	Globals     int   // global exams in which they are ranked
	BestGlobal  int   // best global rank (0 = none)
	Rank        int   // place among students by correct answers (0 = not ranked yet)
	Students    int   // students with at least one finished attempt
	Subjects    []SubjectStat
	Days        []Day // the last 12 weeks, oldest first, starting on a Saturday
	ActiveDays  int   // days with at least one answer in those 12 weeks
	BankQ       int   // published questions on the site
	BankPapers  int   // past papers on the site
	AllStudents int   // registered students
}

// Accuracy is correct answers as a % of answered.
func (in Insights) Accuracy() int {
	if in.Solved == 0 {
		return 0
	}
	return in.Correct * 100 / in.Solved
}

// TopPct is the student's place as "top N%" (1–100), 0 if not ranked.
func (in Insights) TopPct() int {
	if in.Rank == 0 || in.Students == 0 {
		return 0
	}
	return max(1, (in.Rank*100+in.Students-1)/in.Students)
}

// StudyHours is the study time in hours, rounded to one decimal.
func (in Insights) StudyHours() float64 {
	return float64(in.StudyMs/360000) / 10
}

// SubjectStat is one subject's answers.
type SubjectStat struct {
	Name              string
	Answered, Correct int
}

func (s SubjectStat) Pct() int {
	if s.Answered == 0 {
		return 0
	}
	return s.Correct * 100 / s.Answered
}

// Day is one square of the activity calendar.
type Day struct {
	Date     time.Time
	Answered int
	Level    int // 0–4 for the colour
}

var dhaka = time.FixedZone("Asia/Dhaka", 6*3600)

// Insights loads everything in one round trip (a batch of queries).
func (s *Service) Insights(ctx context.Context, userID int64) (Insights, error) {
	var in Insights
	const done = `status IN ('submitted','expired')`
	b := &pgx.Batch{}
	b.Queue(`SELECT coalesce(sum(correct_count + wrong_count), 0), coalesce(sum(correct_count), 0), coalesce(sum(time_spent_ms), 0),
		count(*) FILTER (WHERE e.rules->>'key' LIKE 'mock|%'), count(*) FILTER (WHERE e.rules->>'key' LIKE 'paper|%')
		FROM attempts a JOIN exams e ON e.id = a.exam_id WHERE a.user_id = $1 AND a.`+done, userID).QueryRow(func(r pgx.Row) error {
		return r.Scan(&in.Solved, &in.Correct, &in.StudyMs, &in.Mocks, &in.Papers)
	})
	b.Queue(`WITH t AS (SELECT user_id, sum(correct_count) AS c FROM attempts WHERE `+done+` GROUP BY user_id)
		SELECT CASE WHEN EXISTS (SELECT 1 FROM t WHERE user_id = $1)
		            THEN (SELECT count(*) FROM t WHERE c > (SELECT c FROM t WHERE user_id = $1)) + 1 ELSE 0 END,
		       (SELECT count(*) FROM t)`, userID).QueryRow(func(r pgx.Row) error {
		return r.Scan(&in.Rank, &in.Students)
	})
	b.Queue(`SELECT sj.name, count(*), count(*) FILTER (WHERE ai.is_correct)
		FROM attempts a JOIN attempt_items ai ON ai.attempt_id = a.id
		JOIN questions q ON q.id = ai.question_id JOIN topics t ON t.id = q.topic_id JOIN subjects sj ON sj.id = t.subject_id
		WHERE a.user_id = $1 AND a.`+done+` AND ai.option_id IS NOT NULL
		GROUP BY sj.name, sj.sort_order ORDER BY count(*) DESC`, userID).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			var st SubjectStat
			if err := rows.Scan(&st.Name, &st.Answered, &st.Correct); err != nil {
				return err
			}
			in.Subjects = append(in.Subjects, st)
		}
		return rows.Err()
	})
	start := calendarStart(time.Now())
	counts := map[string]int{}
	b.Queue(`SELECT to_char((ai.answered_at AT TIME ZONE 'Asia/Dhaka')::date, 'YYYY-MM-DD'), count(*)
		FROM attempts a JOIN attempt_items ai ON ai.attempt_id = a.id
		WHERE a.user_id = $1 AND a.started_at >= $2::date - 1 AND ai.answered_at >= $2::date - interval '6 hours' AND ai.option_id IS NOT NULL
		GROUP BY 1`, userID, start).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			var d string
			var n int
			if err := rows.Scan(&d, &n); err != nil {
				return err
			}
			counts[d] = n
		}
		return rows.Err()
	})
	b.Queue(`SELECT (SELECT count(*) FROM questions WHERE status = 'published'),
		(SELECT count(*) FROM (SELECT DISTINCT lower(exam_name), exam_year FROM question_sources WHERE kind = 'previous_year') p),
		(SELECT count(*) FROM users WHERE role = 'student')`).QueryRow(func(r pgx.Row) error {
		return r.Scan(&in.BankQ, &in.BankPapers, &in.AllStudents)
	})
	if err := s.DB.SendBatch(ctx, b).Close(); err != nil {
		return in, err
	}
	in.Days, in.ActiveDays = calendar(start, counts)
	return in, nil
}

// calendarStart is the Saturday 11 weeks before this week's (Bangladesh weeks start on Saturday).
func calendarStart(now time.Time) time.Time {
	t := now.In(dhaka)
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	back := (int(day.Weekday()) + 1) % 7 // days since Saturday
	return day.AddDate(0, 0, -back-77)
}

func calendar(start time.Time, counts map[string]int) ([]Day, int) {
	t := time.Now().In(dhaka)
	today := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	var days []Day
	active := 0
	for d := start; !d.After(today); d = d.AddDate(0, 0, 1) {
		n := counts[d.Format(time.DateOnly)]
		lvl := 0
		switch {
		case n >= 60:
			lvl = 4
		case n >= 30:
			lvl = 3
		case n >= 10:
			lvl = 2
		case n > 0:
			lvl = 1
		}
		if n > 0 {
			active++
		}
		days = append(days, Day{Date: d, Answered: n, Level: lvl})
	}
	return days, active
}
