// Package profile keeps a student's settings that follow them across
// devices: site language and study plan (target exam, exam date, daily goal).
package profile

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DefaultGoal is the daily question target before the student picks one.
const DefaultGoal = 40

type Profile struct {
	Lang       string     // "en", "bn", or "" = never chosen
	TargetExam string     // content/exams.json key, "" = no plan
	ExamDate   *time.Time // the student's own exam date (nil = not set)
	DailyGoal  int        // questions a day
}

// HasPlan reports whether the student has set up a study plan.
func (p Profile) HasPlan() bool { return p.TargetExam != "" }

type Store struct{ DB *pgxpool.Pool }

// Get returns the profile; a student without one gets the defaults.
func (s *Store) Get(ctx context.Context, userID int64) (Profile, error) {
	p := Profile{DailyGoal: DefaultGoal}
	err := s.DB.QueryRow(ctx, `SELECT lang, target_exam, exam_date, daily_goal FROM user_profiles WHERE user_id = $1`, userID).
		Scan(&p.Lang, &p.TargetExam, &p.ExamDate, &p.DailyGoal)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, nil
	}
	return p, err
}

// SetLang remembers the site language.
func (s *Store) SetLang(ctx context.Context, userID int64, lang string) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO user_profiles (user_id, lang, daily_goal) VALUES ($1, $2, $3)
		ON CONFLICT (user_id) DO UPDATE SET lang = excluded.lang, updated_at = now()`, userID, lang, DefaultGoal)
	return err
}

// SetPlan saves the study plan. An empty exam key clears it.
func (s *Store) SetPlan(ctx context.Context, userID int64, examKey string, date *time.Time, goal int) error {
	goal = min(500, max(5, goal))
	_, err := s.DB.Exec(ctx, `INSERT INTO user_profiles (user_id, target_exam, exam_date, daily_goal) VALUES ($1, $2, $3, $4)
		ON CONFLICT (user_id) DO UPDATE SET target_exam = excluded.target_exam, exam_date = excluded.exam_date,
		       daily_goal = excluded.daily_goal, updated_at = now()`, userID, examKey, date, goal)
	return err
}
