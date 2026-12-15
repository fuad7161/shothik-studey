-- +goose Up
-- Exam prep hub (/prep): upcoming dates per exam, entered by staff from the
-- official circulars, and a lookup index for students' own mock tests and
-- past-paper sets (private 'custom' exams tagged in exams.rules).
CREATE TABLE exam_events (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    exam_key    text NOT NULL,                   -- content/exams.json key: bcs, ntrca, primary…
    kind        text NOT NULL CHECK (kind IN ('circular','apply','admit','exam','result','other')),
    title       text NOT NULL,                   -- "50th BCS preliminary"
    title_bn    text NOT NULL DEFAULT '',
    starts_on   date NOT NULL,
    ends_on     date,                            -- for ranges: application window
    link        text NOT NULL DEFAULT '',        -- official notice
    note        text NOT NULL DEFAULT '',
    created_by  bigint REFERENCES users(id),
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX exam_events_upcoming ON exam_events (coalesce(ends_on, starts_on));
ALTER TABLE exam_events ENABLE ROW LEVEL SECURITY; -- see 00003: keep the Supabase Data API out

CREATE INDEX exams_prep_key ON exams (created_by, (rules->>'key')) WHERE mode = 'custom';

-- +goose Down
DROP INDEX IF EXISTS exams_prep_key;
DROP TABLE IF EXISTS exam_events;
