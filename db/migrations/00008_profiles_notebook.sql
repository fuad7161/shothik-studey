-- +goose Up
-- Student settings that follow them across devices (internal/profile):
-- the site language ('' = never chosen; the cookie decides) and the study
-- plan (target exam from content/exams.json, exam date, daily goal).
ALTER TABLE user_profiles
    ALTER COLUMN lang SET DEFAULT '',
    ALTER COLUMN daily_goal SET DEFAULT 40,
    ADD COLUMN target_exam text NOT NULL DEFAULT '',
    ADD COLUMN updated_at  timestamptz NOT NULL DEFAULT now();

-- the notebook's "saved" list, newest first
CREATE INDEX IF NOT EXISTS bookmarks_user_recent ON bookmarks (user_id, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS bookmarks_user_recent;
ALTER TABLE user_profiles DROP COLUMN IF EXISTS target_exam, DROP COLUMN IF EXISTS updated_at,
    ALTER COLUMN lang SET DEFAULT 'bn', ALTER COLUMN daily_goal SET DEFAULT 100;
