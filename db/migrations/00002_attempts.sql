-- +goose Up
-- Student exams. One row per question per attempt (attempt_items) holds both
-- the frozen question set (version + option display order) and the student's
-- answer. It replaces the unused attempt_answers draft and keeps the plan's
-- rule: partitioned by month from day one (TODO §0 #6). created_at is always
-- the attempt's start time, so all rows of an attempt sit in one partition.
DROP TABLE IF EXISTS attempt_answers CASCADE;

CREATE TABLE attempt_items (
    attempt_id   bigint   NOT NULL,
    position     smallint NOT NULL,          -- 0-based order shown to the student
    question_id  bigint   NOT NULL,
    version_id   bigint   NOT NULL,          -- exactly what the student saw
    option_ids   bigint[] NOT NULL,          -- display order (shuffled per attempt)
    marks        numeric(5,2) NOT NULL DEFAULT 1,
    option_id    bigint,                     -- NULL = not answered
    is_correct   boolean,
    time_ms      int      NOT NULL DEFAULT 0,
    changes      smallint NOT NULL DEFAULT 0,
    marked       boolean  NOT NULL DEFAULT false,
    client_seq   bigint   NOT NULL DEFAULT 0, -- client timestamp-based; older autosaves are ignored
    answered_at  timestamptz,
    created_at   timestamptz NOT NULL,
    PRIMARY KEY (attempt_id, position, created_at)
) PARTITION BY RANGE (created_at);
CREATE TABLE attempt_items_default PARTITION OF attempt_items DEFAULT;
CREATE INDEX attempt_items_question ON attempt_items (question_id);

ALTER TABLE attempts
    ADD COLUMN practice      boolean NOT NULL DEFAULT false,  -- instant feedback, no timer
    ADD COLUMN total_marks   numeric(7,2),
    ADD COLUMN time_spent_ms bigint;
CREATE INDEX attempts_exam ON attempts (exam_id, status);

ALTER TABLE exams
    ADD COLUMN description text NOT NULL DEFAULT '',
    ADD COLUMN shuffle     boolean NOT NULL DEFAULT true;    -- shuffle options per attempt
CREATE INDEX exams_listing ON exams (published, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS exams_listing;
ALTER TABLE exams DROP COLUMN IF EXISTS description, DROP COLUMN IF EXISTS shuffle;
DROP INDEX IF EXISTS attempts_exam;
ALTER TABLE attempts DROP COLUMN IF EXISTS practice, DROP COLUMN IF EXISTS total_marks, DROP COLUMN IF EXISTS time_spent_ms;
DROP TABLE IF EXISTS attempt_items;
CREATE TABLE attempt_answers (
    attempt_id bigint NOT NULL, question_id bigint NOT NULL, question_version_id bigint NOT NULL,
    option_id bigint, is_correct boolean, time_spent_ms int NOT NULL DEFAULT 0,
    answer_changes smallint NOT NULL DEFAULT 0, marked_for_review boolean NOT NULL DEFAULT false,
    client_seq int NOT NULL DEFAULT 0, answered_at timestamptz, created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (attempt_id, question_id, created_at)
) PARTITION BY RANGE (created_at);
CREATE TABLE attempt_answers_default PARTITION OF attempt_answers DEFAULT;
