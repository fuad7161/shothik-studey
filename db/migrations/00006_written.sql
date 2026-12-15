-- +goose Up
-- Written exams (/written): descriptive questions with a model answer and a
-- checklist of key points. Students answer (typed or on paper), then compare
-- with the model answer and mark themselves: written answers can't be scored
-- automatically, and paid AI grading is out of budget.
CREATE TABLE written_questions (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    topic_id      bigint NOT NULL REFERENCES topics(id),
    kind          text NOT NULL CHECK (kind IN ('short','broad','essay','focus','translation','letter','math','code','other')),
    lang          text NOT NULL DEFAULT 'bn' CHECK (lang IN ('bn','en')),
    prompt        text NOT NULL,
    prompt_search text NOT NULL,                 -- normalised prompt, for duplicate checks
    marks         numeric(6,2) NOT NULL CHECK (marks > 0),
    word_limit    int CHECK (word_limit > 0),
    model_answer  text NOT NULL,
    key_points    text[] NOT NULL DEFAULT '{}',  -- the self-check list
    exam_name     text NOT NULL DEFAULT '',      -- past paper: "Bank Assistant Programmer"; '' = practice
    exam_year     text NOT NULL DEFAULT '',
    status        text NOT NULL DEFAULT 'published' CHECK (status IN ('review','published','retired')),
    note          text NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX written_questions_uq ON written_questions (prompt_search, lower(exam_name), exam_year);
CREATE INDEX written_questions_topic ON written_questions (topic_id) WHERE status = 'published';
CREATE INDEX written_questions_paper ON written_questions (lower(exam_name), exam_year) WHERE status = 'published';

CREATE TABLE written_attempts (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id      bigint NOT NULL REFERENCES users(id),
    title        text NOT NULL,
    set_key      text NOT NULL DEFAULT '',       -- "paper|<exam>|<year>" or "practice|…": to continue a running one
    practice     boolean NOT NULL,               -- model answers can be opened at any time
    started_at   timestamptz NOT NULL DEFAULT now(),
    deadline_at  timestamptz,                    -- timed only
    submitted_at timestamptz,
    status       text NOT NULL DEFAULT 'running' CHECK (status IN ('running','submitted','abandoned')),
    total_marks  numeric(7,2) NOT NULL DEFAULT 0
);
CREATE INDEX written_attempts_user ON written_attempts (user_id, started_at DESC);

CREATE TABLE written_answers (
    attempt_id  bigint NOT NULL REFERENCES written_attempts(id) ON DELETE CASCADE,
    position    smallint NOT NULL,
    question_id bigint NOT NULL REFERENCES written_questions(id),
    marks       numeric(6,2) NOT NULL,
    answer      text NOT NULL DEFAULT '',
    checked     smallint[] NOT NULL DEFAULT '{}', -- key points the student ticked
    self_marks  numeric(6,2),                     -- NULL = not marked yet
    revealed    boolean NOT NULL DEFAULT false,
    updated_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (attempt_id, position)
);

-- keep Supabase's public Data API out (see 00003)
ALTER TABLE written_questions ENABLE ROW LEVEL SECURITY;
ALTER TABLE written_attempts ENABLE ROW LEVEL SECURITY;
ALTER TABLE written_answers ENABLE ROW LEVEL SECURITY;

-- +goose Down
DROP TABLE IF EXISTS written_answers, written_attempts, written_questions;
