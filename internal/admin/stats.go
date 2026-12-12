package admin

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type SubjectStat struct {
	ID        int64
	Name      string
	NameBn    string
	Total     int
	Published int
	Review    int
	NoExpl    int
	Topics    int
}

type SourceStat struct {
	Exam string
	Year string
	N    int
}

type DayStat struct {
	Day time.Time
	N   int
}

type ThinTopic struct {
	ID      int64
	Subject string
	Topic   string
	N       int
}

type Stats struct {
	Total, Published, Review, Draft, Retired int
	NoExpl, NoDifficulty                     int
	Bangla, English                          int
	Diff                                     [4]int // [unset, easy, medium, hard]
	TopicsTotal                              int
	Subjects                                 []SubjectStat
	MaxSubject                               int
	Sources                                  []SourceStat
	Daily                                    []DayStat
	Added7d                                  int
	Thin                                     []ThinTopic
	Users                                    map[string]int
	Students                                 int
	Exams, Attempts, Attempts7d              int
	OpenReports                              int
}

func (s Stats) PublishedPct() int {
	if s.Total == 0 {
		return 0
	}
	return s.Published * 100 / s.Total
}

func loadStats(ctx context.Context, db *pgxpool.Pool) (*Stats, error) {
	st := &Stats{Users: map[string]int{}}
	err := db.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE q.status <> 'retired'),
		       count(*) FILTER (WHERE q.status = 'published'),
		       count(*) FILTER (WHERE q.status = 'review'),
		       count(*) FILTER (WHERE q.status = 'draft'),
		       count(*) FILTER (WHERE q.status = 'retired'),
		       count(*) FILTER (WHERE q.status <> 'retired' AND v.explanation = ''),
		       count(*) FILTER (WHERE q.status <> 'retired' AND q.difficulty_manual IS NULL),
		       count(*) FILTER (WHERE q.status <> 'retired' AND v.lang = 'bn'),
		       count(*) FILTER (WHERE q.status <> 'retired' AND v.lang = 'en'),
		       count(*) FILTER (WHERE q.status <> 'retired' AND q.difficulty_manual = 1),
		       count(*) FILTER (WHERE q.status <> 'retired' AND q.difficulty_manual = 2),
		       count(*) FILTER (WHERE q.status <> 'retired' AND q.difficulty_manual = 3),
		       count(*) FILTER (WHERE q.status <> 'retired' AND q.created_at > now() - interval '7 days')
		FROM questions q JOIN question_versions v ON v.id = q.current_version_id`).Scan(
		&st.Total, &st.Published, &st.Review, &st.Draft, &st.Retired, &st.NoExpl, &st.NoDifficulty,
		&st.Bangla, &st.English, &st.Diff[1], &st.Diff[2], &st.Diff[3], &st.Added7d)
	if err != nil {
		return nil, err
	}
	st.Diff[0] = st.NoDifficulty

	rows, err := db.Query(ctx, `
		SELECT s.id, s.name, s.name_bn,
		       count(q.id) FILTER (WHERE q.status <> 'retired'),
		       count(q.id) FILTER (WHERE q.status = 'published'),
		       count(q.id) FILTER (WHERE q.status = 'review'),
		       count(q.id) FILTER (WHERE q.status <> 'retired' AND v.explanation = ''),
		       count(DISTINCT t.id)
		FROM subjects s
		LEFT JOIN topics t ON t.subject_id = s.id
		LEFT JOIN questions q ON q.topic_id = t.id
		LEFT JOIN question_versions v ON v.id = q.current_version_id
		GROUP BY s.id ORDER BY s.sort_order, s.name`)
	if err != nil {
		return nil, err
	}
	st.Subjects, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (SubjectStat, error) {
		var x SubjectStat
		err := r.Scan(&x.ID, &x.Name, &x.NameBn, &x.Total, &x.Published, &x.Review, &x.NoExpl, &x.Topics)
		return x, err
	})
	if err != nil {
		return nil, err
	}
	for _, s := range st.Subjects {
		st.TopicsTotal += s.Topics
		st.MaxSubject = max(st.MaxSubject, s.Total)
	}

	rows, err = db.Query(ctx, `
		SELECT qs.exam_name, qs.exam_year, count(DISTINCT qs.question_id)
		FROM question_sources qs JOIN questions q ON q.id = qs.question_id AND q.status <> 'retired'
		GROUP BY qs.exam_name, qs.exam_year ORDER BY 3 DESC, 1, 2 LIMIT 12`)
	if err != nil {
		return nil, err
	}
	st.Sources, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (SourceStat, error) {
		var x SourceStat
		err := r.Scan(&x.Exam, &x.Year, &x.N)
		return x, err
	})
	if err != nil {
		return nil, err
	}

	rows, err = db.Query(ctx, `
		SELECT d::date, count(q.id)
		FROM generate_series(current_date - 29, current_date, interval '1 day') d
		LEFT JOIN questions q ON q.created_at::date = d::date
		GROUP BY d ORDER BY d`)
	if err != nil {
		return nil, err
	}
	st.Daily, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (DayStat, error) {
		var x DayStat
		err := r.Scan(&x.Day, &x.N)
		return x, err
	})
	if err != nil {
		return nil, err
	}

	rows, err = db.Query(ctx, `
		SELECT t.id, s.name, t.name, count(q.id) FILTER (WHERE q.status = 'published') AS n
		FROM topics t JOIN subjects s ON s.id = t.subject_id
		LEFT JOIN questions q ON q.topic_id = t.id
		GROUP BY t.id, s.name HAVING count(q.id) FILTER (WHERE q.status = 'published') < 20
		ORDER BY n, s.name, t.name LIMIT 8`)
	if err != nil {
		return nil, err
	}
	st.Thin, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (ThinTopic, error) {
		var x ThinTopic
		err := r.Scan(&x.ID, &x.Subject, &x.Topic, &x.N)
		return x, err
	})
	if err != nil {
		return nil, err
	}

	rows, err = db.Query(ctx, `SELECT role, count(*) FROM users GROUP BY role`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var role string
		var n int
		if err := rows.Scan(&role, &n); err != nil {
			return nil, err
		}
		st.Users[role] = n
	}
	rows.Close()
	st.Students = st.Users["student"]

	err = db.QueryRow(ctx, `SELECT (SELECT count(*) FROM exams), (SELECT count(*) FROM attempts),
		(SELECT count(*) FROM attempts WHERE started_at > now() - interval '7 days'),
		(SELECT count(*) FROM error_reports WHERE status = 'open')`).Scan(&st.Exams, &st.Attempts, &st.Attempts7d, &st.OpenReports)
	return st, err
}
