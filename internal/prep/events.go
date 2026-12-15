// Package prep holds upcoming exam dates (circulars, application windows,
// exam days, results) that staff copy from official notices. Students see
// them on the exam prep pages (/prep).
package prep

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Kinds of dates, in the order they usually happen.
var Kinds = []string{"circular", "apply", "admit", "exam", "result", "other"}

// KindLabels are the English labels (translated in the templates).
var KindLabels = map[string]string{
	"circular": "Circular", "apply": "Application", "admit": "Admit card",
	"exam": "Exam day", "result": "Result", "other": "Notice",
}

// Dhaka is the time zone dates are counted in.
var Dhaka = time.FixedZone("Asia/Dhaka", 6*3600)

type Event struct {
	ID       int64
	ExamKey  string
	Kind     string
	Title    string
	TitleBn  string
	StartsOn time.Time
	EndsOn   *time.Time
	Link     string
	Note     string
}

// Name is the title in lang.
func (e Event) Name(lang string) string {
	if lang == "bn" && e.TitleBn != "" {
		return e.TitleBn
	}
	return e.Title
}

func (e Event) KindLabel() string { return KindLabels[e.Kind] }

var monthsBn = [...]string{"জানু", "ফেব্রু", "মার্চ", "এপ্রিল", "মে", "জুন", "জুলাই", "আগস্ট", "সেপ্টে", "অক্টো", "নভে", "ডিসে"}

// Month is the short month name of the first day, in lang.
func (e Event) Month(lang string) string { return month(e.StartsOn, lang) }

// EndMonthDay is "12 Jan" for the last day, in lang.
func (e Event) EndMonthDay(lang string) string {
	l := e.Last()
	return strconv.Itoa(l.Day()) + " " + month(l, lang)
}

func month(t time.Time, lang string) string {
	if lang == "bn" {
		return monthsBn[t.Month()-1]
	}
	return t.Format("Jan")
}

// Last is the last day the event is on.
func (e Event) Last() time.Time {
	if e.EndsOn != nil {
		return *e.EndsOn
	}
	return e.StartsOn
}

// DaysLeft until the event starts (negative once it has started), counted in Dhaka.
func (e Event) DaysLeft() int { return daysBetween(today(), e.StartsOn) }

// DaysToEnd until the last day.
func (e Event) DaysToEnd() int { return daysBetween(today(), e.Last()) }

// Ongoing is true between the first and the last day.
func (e Event) Ongoing() bool { return e.DaysLeft() <= 0 && e.DaysToEnd() >= 0 }

func today() time.Time {
	n := time.Now().In(Dhaka)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

func daysBetween(a, b time.Time) int {
	b = time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.UTC)
	return int(b.Sub(a).Hours() / 24)
}

type Store struct{ DB *pgxpool.Pool }

const cols = `id, exam_key, kind, title, title_bn, starts_on, ends_on, link, note`

func scan(rows pgx.Rows) ([]Event, error) {
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Event, error) {
		var e Event
		err := r.Scan(&e.ID, &e.ExamKey, &e.Kind, &e.Title, &e.TitleBn, &e.StartsOn, &e.EndsOn, &e.Link, &e.Note)
		return e, err
	})
}

// Upcoming lists events not over yet, soonest first. examKey "" = all exams.
func (s *Store) Upcoming(ctx context.Context, examKey string, limit int) ([]Event, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+cols+` FROM exam_events
		WHERE coalesce(ends_on, starts_on) >= $1 AND ($2 = '' OR exam_key = $2)
		ORDER BY starts_on, id LIMIT $3`, today(), examKey, limit)
	if err != nil {
		return nil, err
	}
	return scan(rows)
}

// All lists every event for the admin page, newest date first.
func (s *Store) All(ctx context.Context) ([]Event, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+cols+` FROM exam_events ORDER BY starts_on DESC, id DESC LIMIT 500`)
	if err != nil {
		return nil, err
	}
	return scan(rows)
}

// Validate cleans the event and reports the first problem.
func (e *Event) Validate(known func(string) bool) error {
	e.Title = strings.Join(strings.Fields(e.Title), " ")
	e.TitleBn = strings.Join(strings.Fields(e.TitleBn), " ")
	e.Link, e.Note = strings.TrimSpace(e.Link), strings.TrimSpace(e.Note)
	switch {
	case !known(e.ExamKey):
		return errors.New("pick the exam")
	case KindLabels[e.Kind] == "":
		return errors.New("pick what kind of date this is")
	case e.Title == "":
		return errors.New("give it a title, e.g. \"50th BCS preliminary\"")
	case e.StartsOn.IsZero():
		return errors.New("the date is required")
	case e.EndsOn != nil && e.EndsOn.Before(e.StartsOn):
		return errors.New("the end date is before the start date")
	}
	if e.Link != "" {
		u, err := url.Parse(e.Link)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return errors.New("the link must be a full http(s) address")
		}
	}
	return nil
}

func (s *Store) Create(ctx context.Context, e Event, userID int64) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO exam_events (exam_key, kind, title, title_bn, starts_on, ends_on, link, note, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, nullif($9, 0))`,
		e.ExamKey, e.Kind, e.Title, e.TitleBn, e.StartsOn, e.EndsOn, e.Link, e.Note, userID)
	return err
}

func (s *Store) Delete(ctx context.Context, id int64) error {
	_, err := s.DB.Exec(ctx, `DELETE FROM exam_events WHERE id = $1`, id)
	return err
}
