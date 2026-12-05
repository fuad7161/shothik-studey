-- +goose Up
-- DRAFT schema. Review before applying. Key rules (TODO.md §0):
--   * answers reference question_version_id + stable option_id (never a display position)
--   * marks are numeric, never float
--   * attempt_answers is range-partitioned by month from day one
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- ── users ───────────────────────────────────────────────────────────────
CREATE TABLE users (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    phone        text UNIQUE,
    email        text UNIQUE,
    google_sub   text UNIQUE,
    name         text NOT NULL DEFAULT '',
    role         text NOT NULL DEFAULT 'student' CHECK (role IN ('student','editor','reviewer','admin')),
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE user_profiles (
    user_id          bigint PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    target_category  bigint,
    exam_date        date,
    education_level  text,
    daily_goal       int NOT NULL DEFAULT 100,
    lang             text NOT NULL DEFAULT 'bn'
);

-- ── catalog ─────────────────────────────────────────────────────────────
CREATE TABLE exam_categories (
    id    bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug  text UNIQUE NOT NULL,
    name  text NOT NULL,
    sort_order int NOT NULL DEFAULT 0
);

CREATE TABLE subjects (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    category_id bigint NOT NULL REFERENCES exam_categories(id),
    name        text NOT NULL,
    sort_order  int NOT NULL DEFAULT 0
);

CREATE TABLE topics (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    subject_id  bigint NOT NULL REFERENCES subjects(id),
    parent_id   bigint REFERENCES topics(id),      -- NULL = topic, set = sub-topic
    name        text NOT NULL,
    exam_weight numeric(5,2) NOT NULL DEFAULT 1,  -- how often this topic appears in real papers
    sort_order  int NOT NULL DEFAULT 0
);

-- ── questions (identity + immutable versions) ───────────────────────────
CREATE TABLE questions (
    id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    topic_id           bigint NOT NULL REFERENCES topics(id),
    status             text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','review','published','retired')),
    current_version_id bigint,
    difficulty_manual  smallint CHECK (difficulty_manual BETWEEN 1 AND 3),
    created_by         bigint REFERENCES users(id),
    created_at         timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE question_versions (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    question_id  bigint NOT NULL REFERENCES questions(id),
    version      int NOT NULL,
    lang         text NOT NULL DEFAULT 'bn',
    stem         text NOT NULL,
    stem_html    text NOT NULL,        -- KaTeX pre-rendered at publish
    stem_search  text NOT NULL,        -- normalized: NFC, no ZWJ/ZWNJ, ASCII digits
    image_key    text,
    explanation_html text,
    video_url    text,
    created_by   bigint REFERENCES users(id),
    created_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (question_id, version)
);
CREATE INDEX question_versions_search_trgm ON question_versions USING gin (stem_search gin_trgm_ops);
ALTER TABLE questions ADD CONSTRAINT questions_current_version_fk
    FOREIGN KEY (current_version_id) REFERENCES question_versions(id);

CREATE TABLE question_options (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,   -- stable option id
    version_id  bigint NOT NULL REFERENCES question_versions(id),
    position    smallint NOT NULL,      -- canonical order only; display order may be shuffled
    body_html   text NOT NULL,
    image_key   text,
    is_correct  boolean NOT NULL DEFAULT false,
    UNIQUE (version_id, position)
);

CREATE TABLE question_sources (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    question_id bigint NOT NULL REFERENCES questions(id),
    kind        text NOT NULL CHECK (kind IN ('previous_year','model','practice')),
    exam_name   text,
    exam_year   int
);

CREATE TABLE question_links (           -- duplicates / "asked again in"
    question_id bigint NOT NULL REFERENCES questions(id),
    related_id  bigint NOT NULL REFERENCES questions(id),
    kind        text NOT NULL CHECK (kind IN ('duplicate','asked_again','similar')),
    PRIMARY KEY (question_id, related_id)
);

-- ── exams & attempts ────────────────────────────────────────────────────
CREATE TABLE exams (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    category_id   bigint REFERENCES exam_categories(id),
    title         text NOT NULL,
    mode          text NOT NULL CHECK (mode IN ('practice','topic','mock','previous_year','live','daily','custom','revision')),
    duration_sec  int,
    negative_mark numeric(4,2) NOT NULL DEFAULT 0,
    pass_mark     numeric(7,2),
    rules         jsonb NOT NULL DEFAULT '{}',   -- sections, section timers, selection rules
    starts_at     timestamptz,                   -- live exams
    ends_at       timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE exam_questions (
    exam_id     bigint NOT NULL REFERENCES exams(id) ON DELETE CASCADE,
    question_id bigint NOT NULL REFERENCES questions(id),
    section     text NOT NULL DEFAULT '',
    marks       numeric(5,2) NOT NULL DEFAULT 1,
    position    int NOT NULL,
    PRIMARY KEY (exam_id, question_id)
);

CREATE TABLE attempts (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id       bigint NOT NULL REFERENCES users(id),
    exam_id       bigint NOT NULL REFERENCES exams(id),
    is_first      boolean NOT NULL,              -- only first attempts count for rank and difficulty
    shuffle_seed  bigint NOT NULL,
    started_at    timestamptz NOT NULL DEFAULT now(),
    deadline_at   timestamptz,
    submitted_at  timestamptz,
    status        text NOT NULL DEFAULT 'running' CHECK (status IN ('running','submitted','expired','abandoned')),
    score         numeric(7,2),
    negative_lost numeric(7,2),
    correct_count int, wrong_count int, skipped_count int
);
CREATE INDEX attempts_user_recent ON attempts (user_id, started_at DESC);
CREATE INDEX attempts_running_deadline ON attempts (deadline_at) WHERE status = 'running';

-- the most important table, partitioned by month
CREATE TABLE attempt_answers (
    attempt_id          bigint NOT NULL,
    question_id         bigint NOT NULL,
    question_version_id bigint NOT NULL,
    option_id           bigint,               -- NULL = skipped / cleared
    is_correct          boolean,
    time_spent_ms       int NOT NULL DEFAULT 0,
    answer_changes      smallint NOT NULL DEFAULT 0,
    marked_for_review   boolean NOT NULL DEFAULT false,
    client_seq          int NOT NULL DEFAULT 0,  -- reject stale autosaves
    answered_at         timestamptz,
    created_at          timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (attempt_id, question_id, created_at)
) PARTITION BY RANGE (created_at);
CREATE TABLE attempt_answers_default PARTITION OF attempt_answers DEFAULT;
-- a monthly job creates attempt_answers_YYYY_MM partitions ahead of time

-- ── precomputed analytics ───────────────────────────────────────────────
CREATE TABLE user_topic_mastery (
    user_id    bigint NOT NULL REFERENCES users(id),
    topic_id   bigint NOT NULL REFERENCES topics(id),
    attempted  int NOT NULL DEFAULT 0,
    correct    int NOT NULL DEFAULT 0,
    mastery    numeric(5,4) NOT NULL DEFAULT 0,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, topic_id)
);

CREATE TABLE question_stats (
    question_id     bigint PRIMARY KEY REFERENCES questions(id),
    first_attempts  int NOT NULL DEFAULT 0,
    p_value         numeric(5,4),
    discrimination  numeric(5,4),
    median_time_ms  int,
    option_counts   jsonb NOT NULL DEFAULT '{}',   -- {option_id: count}
    flagged         boolean NOT NULL DEFAULT false,
    updated_at      timestamptz NOT NULL DEFAULT now()
);

-- ── revision & feedback ─────────────────────────────────────────────────
CREATE TABLE review_queue (
    user_id      bigint NOT NULL REFERENCES users(id),
    question_id  bigint NOT NULL REFERENCES questions(id),
    stage        smallint NOT NULL DEFAULT 0,   -- 0..3 → 1,3,7,15 days
    correct_streak smallint NOT NULL DEFAULT 0,
    due_at       timestamptz NOT NULL,
    PRIMARY KEY (user_id, question_id)
);
CREATE INDEX review_queue_due ON review_queue (user_id, due_at);

CREATE TABLE bookmarks (
    user_id bigint NOT NULL REFERENCES users(id),
    question_id bigint NOT NULL REFERENCES questions(id),
    note text,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, question_id)
);

CREATE TABLE error_reports (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id     bigint NOT NULL REFERENCES users(id),
    question_id bigint NOT NULL REFERENCES questions(id),
    version_id  bigint NOT NULL REFERENCES question_versions(id),
    reason      text NOT NULL,
    status      text NOT NULL DEFAULT 'open' CHECK (status IN ('open','fixed','rejected')),
    created_at  timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS error_reports, bookmarks, review_queue, question_stats, user_topic_mastery,
    attempt_answers, attempts, exam_questions, exams, question_links, question_sources,
    question_options, question_versions, questions, topics, subjects, exam_categories,
    user_profiles, users CASCADE;
