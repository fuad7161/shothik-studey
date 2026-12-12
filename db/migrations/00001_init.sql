-- +goose Up
-- Key rules (TODO.md §0):
--   * answers reference question_version_id + stable option_id (never a display position)
--   * marks are numeric, never float
--   * attempt_answers is range-partitioned by month from day one
--   * question text/options are immutable per version: an edit makes a new version
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- ── users & sessions ────────────────────────────────────────────────────
CREATE TABLE users (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    phone         text UNIQUE,
    email         text UNIQUE,
    google_sub    text UNIQUE,
    name          text NOT NULL DEFAULT '',
    password_hash text,                       -- staff only; students use OTP
    role          text NOT NULL DEFAULT 'student' CHECK (role IN ('student','editor','reviewer','admin')),
    disabled      boolean NOT NULL DEFAULT false,
    last_seen_at  timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    token_hash bytea PRIMARY KEY,            -- sha256 of the cookie value; the raw token is never stored
    user_id    bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    user_agent text NOT NULL DEFAULT ''
);
CREATE INDEX sessions_user ON sessions (user_id);
CREATE INDEX sessions_expiry ON sessions (expires_at);

CREATE TABLE user_profiles (
    user_id          bigint PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    target_category  bigint,
    exam_date        date,
    education_level  text,
    daily_goal       int NOT NULL DEFAULT 100,
    lang             text NOT NULL DEFAULT 'bn'
);

-- ── catalog ─────────────────────────────────────────────────────────────
-- Exam categories (BCS, Bank, ...) group exams. Subjects are shared across
-- categories: "GK" is the same subject in BCS and Bank papers.
CREATE TABLE exam_categories (
    id    bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug  text UNIQUE NOT NULL,
    name  text NOT NULL,
    sort_order int NOT NULL DEFAULT 0
);

CREATE TABLE subjects (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name        text NOT NULL,
    name_bn     text NOT NULL DEFAULT '',
    sort_order  int NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX subjects_name_uq ON subjects (lower(name));

CREATE TABLE topics (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    subject_id  bigint NOT NULL REFERENCES subjects(id),
    parent_id   bigint REFERENCES topics(id),      -- NULL = topic, set = sub-topic
    name        text NOT NULL,
    exam_weight numeric(5,2) NOT NULL DEFAULT 1,  -- how often this topic appears in real papers
    sort_order  int NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX topics_name_uq ON topics (subject_id, lower(name));

-- ── questions (identity + immutable versions) ───────────────────────────
CREATE TABLE questions (
    id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    topic_id           bigint NOT NULL REFERENCES topics(id),
    status             text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','review','published','retired')),
    current_version_id bigint,
    difficulty_manual  smallint CHECK (difficulty_manual BETWEEN 1 AND 3),
    review_note        text NOT NULL DEFAULT '',   -- e.g. "key may be wrong" from the CSV note column
    import_id          bigint,
    created_by         bigint REFERENCES users(id),
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX questions_topic ON questions (topic_id);
CREATE INDEX questions_status ON questions (status);
CREATE INDEX questions_created ON questions (created_at DESC);

CREATE TABLE question_versions (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    question_id  bigint NOT NULL REFERENCES questions(id),
    version      int NOT NULL,
    lang         text NOT NULL DEFAULT 'bn' CHECK (lang IN ('bn','en')),
    stem         text NOT NULL,
    stem_search  text NOT NULL,        -- normalized: NFC, no ZWJ/ZWNJ, ASCII digits, lower case
    image_key    text,
    explanation  text NOT NULL DEFAULT '',
    video_url    text,
    created_by   bigint REFERENCES users(id),
    created_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (question_id, version)
);
CREATE INDEX question_versions_search_trgm ON question_versions USING gin (stem_search gin_trgm_ops);
CREATE INDEX question_versions_search_eq ON question_versions (stem_search);
ALTER TABLE questions ADD CONSTRAINT questions_current_version_fk
    FOREIGN KEY (current_version_id) REFERENCES question_versions(id);

CREATE TABLE question_options (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,   -- stable option id
    version_id  bigint NOT NULL REFERENCES question_versions(id),
    position    smallint NOT NULL,      -- canonical order only; display order may be shuffled
    body        text NOT NULL,
    image_key   text,
    is_correct  boolean NOT NULL DEFAULT false,
    UNIQUE (version_id, position)
);

CREATE TABLE question_sources (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    question_id bigint NOT NULL REFERENCES questions(id),
    kind        text NOT NULL CHECK (kind IN ('previous_year','model','practice')),
    exam_name   text NOT NULL DEFAULT '',   -- "BCS Prelim", "Bank Officer (Sonali)"
    exam_year   text NOT NULL DEFAULT ''    -- "44th", "2023"
);
CREATE INDEX question_sources_q ON question_sources (question_id);
CREATE UNIQUE INDEX question_sources_uq ON question_sources (question_id, lower(exam_name), exam_year);

CREATE TABLE question_links (           -- duplicates / "asked again in"
    question_id bigint NOT NULL REFERENCES questions(id),
    related_id  bigint NOT NULL REFERENCES questions(id),
    kind        text NOT NULL CHECK (kind IN ('duplicate','asked_again','similar')),
    PRIMARY KEY (question_id, related_id)
);

-- ── imports (CSV / JSON batches) ────────────────────────────────────────
CREATE TABLE imports (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    filename    text NOT NULL,
    format      text NOT NULL CHECK (format IN ('csv','json')),
    raw         text NOT NULL,                 -- kept so a preview can be committed later
    status      text NOT NULL DEFAULT 'preview' CHECK (status IN ('preview','committed','discarded')),
    publish     boolean NOT NULL DEFAULT true, -- publish clean rows straight away
    total_rows  int NOT NULL DEFAULT 0,
    inserted    int NOT NULL DEFAULT 0,
    linked      int NOT NULL DEFAULT 0,        -- same question, new source: "asked again"
    skipped     int NOT NULL DEFAULT 0,        -- exact duplicates
    failed      int NOT NULL DEFAULT 0,
    report      jsonb NOT NULL DEFAULT '[]',   -- per-row result
    created_by  bigint REFERENCES users(id),
    created_at  timestamptz NOT NULL DEFAULT now(),
    committed_at timestamptz
);
ALTER TABLE questions ADD CONSTRAINT questions_import_fk FOREIGN KEY (import_id) REFERENCES imports(id);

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
    published     boolean NOT NULL DEFAULT false,
    created_by    bigint REFERENCES users(id),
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

-- ── seed: the fixed lists from content/QUESTION_FORMAT.md ───────────────
INSERT INTO exam_categories (slug, name, sort_order) VALUES
    ('bcs', 'BCS', 1), ('bank', 'Bank', 2), ('primary', 'Primary Asst. Teacher', 3), ('ntrca', 'NTRCA', 4);

INSERT INTO subjects (name, name_bn, sort_order) VALUES
    ('Bangla', 'বাংলা', 1), ('English', 'ইংরেজি', 2), ('Math', 'গণিত', 3), ('GK', 'সাধারণ জ্ঞান', 4),
    ('Science', 'বিজ্ঞান', 5), ('ICT', 'তথ্য ও যোগাযোগ প্রযুক্তি', 6), ('Mental Ability', 'মানসিক দক্ষতা', 7),
    ('Geography', 'ভূগোল', 8), ('Ethics', 'নৈতিকতা', 9);

-- +goose Down
DROP TABLE IF EXISTS error_reports, bookmarks, review_queue, question_stats, user_topic_mastery,
    attempt_answers, attempts, exam_questions, exams, question_links, question_sources,
    question_options, question_versions, questions, imports, topics, subjects, exam_categories,
    user_profiles, sessions, users CASCADE;
