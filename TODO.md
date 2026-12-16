# TODO — MCQ Govt Job Prep Platform (**shothik.** · সঠিক · shothik.study)

Ordered build list based on `PLAN.md`. Each task has a short **done when** check.
Legend: `[ ]` todo · `[~]` in progress · `[x]` done · **(P1)** = MVP blocker.

---

## 0. Critical review of PLAN.md: fix these before writing code

PLAN.md is strong. These are gaps or contradictions that will hurt later if not decided now.

| # | Issue | Why it matters | Decision / action |
|---|---|---|---|
| 1 | **KaTeX "pre-rendered on the server"**, but KaTeX is JavaScript and the backend is Go | No native Go KaTeX | Render in the **worker** at publish time with `goja` + `katex.min.js` (or a tiny Node CLI). Store the HTML in `question_versions.stem_html`. Never render math per request. |
| 2 | **Option shuffling vs analytics** | If you store "picked option 2", shuffled orders make distractor stats meaningless | Store a **stable `option_id`**, never a display position. Same for question order. |
| 3 | **Versioning granularity** | Fixing a typo in option C must not corrupt old reports | Options belong to a `question_version`. `attempt_answers` stores `question_version_id` + `option_id`. |
| 4 | **localStorage + batch autosave conflicts** | Two tabs or devices, or a late retry, can overwrite a newer answer | Each answer carries a client `seq` (monotonic counter). The server upsert only accepts `seq > stored seq`. Allow one active attempt session at a time. |
| 5 | **Redis on day 1** | Extra service to run on one VPS | **Defer Redis to Phase 2 (live exams).** MVP: sessions in Postgres (`scs/pgxstore`), SSE fan-out with an in-process hub + Postgres `LISTEN/NOTIFY`, rate limits in memory. |
| 6 | **Partitioning `attempt_answers`** | Hard to add later, and a partitioned table's PK must include the partition key | Range-partition by `created_at` month **from the first migration**. PK = `(attempt_id, question_id, created_at)`. |
| 7 | **Fast/slow quadrant threshold** | A global "slow = 60s" is wrong: math takes longer than GK | Threshold = per-question median time (fallback: per-subject default) from `question_stats`. |
| 8 | **Difficulty / discrimination from noisy data** | Repeat attempts inflate p-values; small N gives garbage | Use **first attempts only**, with a minimum **N ≥ 30** before overriding the manual difficulty. Auto-flag only when N ≥ 50. |
| 9 | **Rank/percentile fairness** | Retakes and leaked answers distort merit lists | Rank only **first attempts**. Show rank only when the attempt count ≥ threshold (cold start, risk #3). |
| 10 | **Money and marks as floats** | −0.25 rounding errors | `numeric(7,2)` in Postgres, `int` hundredths in Go. |
| 11 | **Bangla text handling** | Duplicate detection and search break on Unicode variants | Normalize to NFC, strip ZWJ/ZWNJ for search keys, map Bangla digits ০-৯ ↔ 0-9 in search columns. |
| 12 | **Alpine + strict CSP** | The standard Alpine build uses `new Function` | Either allow `unsafe-eval` for now or use `@alpinejs/csp` and keep logic in `Alpine.data()` components. **Decide early.** (The prototype keeps logic in components, so it can be ported.) |
| 13 | **idiomorph + Alpine islands** | Morph swaps can wipe Alpine state | Don't morph inside `x-data` roots. Use `@alpinejs/morph` or put `hx-preserve` on islands. Never `hx-boost` into the exam page; always do a full load. |
| 14 | **Heavy animation vs "slow 3G, cheap phone"** | You want rich motion, and the plan targets weak devices | Animate with **CSS only, using only `transform`/`opacity`**. Respect `prefers-reduced-motion`. Add a "Lite mode" toggle. Keep motion JS at 0 KB beyond Alpine. |
| 15 | **Bangla web fonts are large** (~200 KB+) | Slow first load | Self-host and **subset** (Bangla + Latin basic), `font-display: swap`, preload one weight only. |
| 16 | **OTP abuse = SMS bill** | Bots can burn your SMS budget | Rate limit per phone and per IP, Cloudflare Turnstile on OTP request, exponential cooldown. |
| 17 | **Client-measured time can be faked** | Mostly harmless | Use it for analytics only, never for scoring. The server deadline is the only timer that counts. |
| 18 | **Country still open** | Affects payments, syllabus, SMS | Assumed **Bangladesh** (Bangla, BCS/Bank/Primary). Payments: bKash, Nagad, SSLCommerz. Confirm. |
| 19 | **Offline practice is in Phase 4** | Students on trains and buses with no signal | Add a minimal service worker in Phase 2 that caches the exam page plus the answer queue. Cheap, and it prevents rage-quits. |
| 20 | **Accessibility** | Animated custom bubbles are easy to make inaccessible | Options are real `<button role="radio">` in a `radiogroup`. Keyboard shortcuts. Visible focus. Status not shown by colour alone. |

---

## Phase 0: Foundations (week 0–1)

### 0.1 Repo and tooling
- [x] Project skeleton (modular monolith layout from PLAN §9.2): `cmd/web`, `cmd/worker`, `internal/*`, `db/*`, `web/*`
- [x] Frontend prototype in `web/prototype/` (static, Alpine). Run it with `make demo`
- [x] `git init` + `.gitignore`
- [x] Push to a remote (GitHub): `origin` = github.com/fuad7161/shothik-studey. Branch protection on `main` is still a GitHub setting to turn on
- [ ] Install toolchain: `templ`, `sqlc`, `goose`, `tailwindcss` standalone CLI, `air` (live reload). Pin versions in `tools.go` / Makefile
- [x] ~~`docker-compose.yml`~~ removed 2026-12-14: no local DB; dev and prod both use Supabase (`.env`). Images later on Backblaze B2. Redis later (see §0 #5)
- [x] CI (`.github/workflows/ci.yml`, 2026-12-16): gofmt, `go vet`, `go test -race`, build, every migration on an empty Postgres, Python scripts compile. (No templ/sqlc in this codebase; staticcheck not added)
- [x] `.env.example` + config loader (`internal/platform/config`). Fail fast on missing vars
- **done when:** `make run` boots web against the Supabase DB in `.env` and live-reloads on templ/Go change

### 0.2 Design system → production (port the prototype)
- [ ] Move CSS tokens from `web/prototype/assets/app.css` into a Tailwind config (`theme.extend`: paper, ink, omr, blue, green, red, hl) **or** keep the hand-written token CSS (recommended: it's already small)
- [x] Self-host fonts (2026-12-16): `web/static/fonts/` + `css/fonts.css`, Latin + Bangla subsets only, one Bangla weight preloaded. No Google Fonts request any more (the `/demo` prototype still uses them)
- [ ] templ components: `Card`, `Bubble`, `OptionRow`, `Stamp`, `Chip`, `Toast`, `Modal`, `Ring`, `Sparkline`, `Heatmap`, `BarList`, `Palette`, `StickyNote`, `TimingMarks`, `Rail`, `Topbar`
- [ ] Server-rendered SVG chart helpers in Go (ring, sparkline, heatmap, bars): pure functions → `templ.Component`
- [ ] Motion rules doc: durations (120/220/450ms), easings (`--ease-spring`, `--ease-out`), reduced-motion fallbacks, Lite mode
- [x] Dark mode via `data-theme` + `prefers-color-scheme`: `theme.js` runs in `<head>` before first paint (localStorage), so there is no flash
- **done when:** a `/styleguide` page renders every component in light and dark

### 0.3 Platform layer
- [x] `internal/platform/db`: pgxpool, health check, tx helper `WithTx(ctx, fn)`
- [ ] `internal/platform/httpx`: router (stdlib mux), middleware: request ID, slog logger, recover, gzip (or let Caddy do it), CSRF, security headers, `IsHTMX(r)`, `Render(w, r, full, partial)`
- [ ] Error pages and the HTMX error toast contract (`HX-Retarget` / `response-targets`)
- [ ] Static asset fingerprinting + `go:embed` + immutable cache headers
- [x] `/healthz`, `/readyz`, `/metrics` (Prometheus text format, no dependency: requests by status, latency histogram, Go runtime, DB pool; staff session or `Authorization: Bearer $METRICS_TOKEN`)
- [ ] `pprof` behind admin auth
- **done when:** a request log line shows request ID, route, status, and duration; `/metrics` scrapes

---

## Phase 1: MVP (weeks 1–10)

### 1.1 Database schema (P1)
- [x] Migration `00001_init.sql`: reviewed and applied (embedded in the binary, runs on server start)
  - [ ] `users`, `user_profiles` (target exams, exam date, education), `sessions`
  - [ ] `exam_categories` → `subjects` → `topics` → `subtopics` (with `sort_order`, `exam_weight`)
  - [ ] `questions` (identity, status, current_version_id) + `question_versions` (stem, stem_html, explanation, lang, difficulty) + `question_options` (per version, stable id, `is_correct`)
  - [ ] `question_sources` (exam name, year, "model") + `question_links` (duplicate / "asked again")
  - [ ] `exams` (rules JSON: negative mark, sections, timing, pass mark), `exam_sections`, `exam_questions`
  - [ ] `attempts` (server `started_at`, `deadline_at`, `submitted_at`, `shuffle_seed`, score, status)
  - [ ] `attempt_answers` **partitioned monthly**: option_id, is_correct, time_spent_ms, answer_changes, marked_for_review, client_seq
  - [ ] `user_topic_mastery`, `question_stats`, `bookmarks`, `notes`, `error_reports`
- [ ] Indexes for every hot query (see §1.11). `EXPLAIN ANALYZE` each one
- [ ] Seed script: 1 category (BCS), 6 subjects, ~40 topics, 200 sample questions
- **done when:** `make migrate && make seed` works from an empty DB

### 1.2 Auth (P1)
- [x] Email + password sign-up/login for students (free). Admin can reset passwords
- [ ] Phone + OTP (later, needs a paid SMS gateway): request → hashed OTP (5 min TTL) → verify → session cookie (`scs`, Postgres store)
- [ ] SMS provider adapter (interface + one BD gateway + a dev "log to console" sender)
- [ ] Google OAuth (`golang.org/x/oauth2`)
- [ ] Rate limits + Turnstile on OTP request
- [x] Roles: `student`, `editor`, `reviewer`, `admin`. Admin route guards (staff login with email + password)
- [ ] Onboarding: pick target exam(s) + exam date (prototype: `login.html` step 2)
- **done when:** a new phone number can sign up, onboard, log out, and log back in; the 6th OTP request in 10 min is blocked

### 1.3 Catalog admin (P1)
- [ ] CRUD for category / subject / topic / subtopic with drag-sort (HTMX + `hx-post` on drop)
- [ ] Topic `exam_weight` (how often it appears in real papers): feeds readiness later
- **done when:** an editor can build the BCS tree in < 10 minutes

### 1.4 Ingest pipeline (P1, the main daily workflow)
- [ ] Upload page: drag many images / a PDF → R2/MinIO → `ingest_batches` row
- [ ] River job `split_pdf` (`pdftoppm` → WebP via govips)
- [ ] River job `extract_page`: vision LLM, strict JSON schema, Bangla-aware prompt, per-field confidence; log tokens and cost per page
- [ ] Validation: 4–5 options, exactly one correct (or flagged), no empty stem
- [x] Duplicate check (import + manual form: exact stem + option set; "looks similar" via pg_trgm on the edit page): `pg_trgm similarity > 0.6` on the normalized stem (see §0 #11). Suggest "merge" or "asked again in X"
- [ ] SSE progress: "Page 12/40 done" (in-process hub)
- [ ] **Review screen** (prototype: `admin-review.html`): scan on the left, editor on the right, yellow low-confidence fields, keys `J/K` (next/prev), `1–5` (answer), `A` (approve), `S` (skip), `D` (mark duplicate), `E` (edit stem)
- [ ] AI-drafted answer + explanation, clearly labelled "AI draft: verify". **Never auto-publish**
- [ ] Publish: KaTeX render (§0 #1) → new `question_version` → cache invalidate
- [x] CSV/JSON import (preview → commit, "asked again" linking) + manual single-question form with live preview and versioning
- **done when:** 40 scanned pages become ~400 reviewed, published questions in one sitting, with < 2 s per approve

### 1.5 Question bank (P1)
- [ ] Admin list: active search (`delay:300ms`), filters in the URL, keyset infinite scroll
- [ ] Status workflow: Draft → In review → Published → Retired
- [ ] Version history view with diff
- [ ] Source tags + "Previous year" badge everywhere a question appears
- **done when:** finding any question by a stem fragment (Bangla or English) takes < 300 ms

### 1.6 Exam engine (P1, the most important code)
- [ ] Exam templates: rules (negative marking, sections, section time, pass mark), question selection (fixed list or rule-based by topic/difficulty)
- [ ] Start attempt: server sets `started_at`, `deadline_at`, `shuffle_seed`. Idempotent (refresh = same attempt)
- [ ] **Exam page** (prototype: `exam.html`): one request renders every question; Alpine handles navigation; OMR palette; mark for review; font size; dark mode; keyboard shortcuts
- [ ] localStorage mirror + batch autosave every 5 s + `sendBeacon` on `visibilitychange`; retry with backoff; status pill (saved / saving / offline)
- [ ] `POST /attempts/{id}/answers` batch upsert (single SQL, `seq` guard §0 #4), reject after deadline + 30 s grace
- [ ] Per-question time tracking (pauses when the tab is hidden) + answer-change counter
- [ ] Submit (HTMX) → scoring in a transaction → redirect to the report
- [ ] River job `expire_attempts`: auto-submit when the deadline passes
- [ ] Modes: **Practice** (instant feedback + explanation), **Topic test**, **Mock test**
- [ ] Resume an interrupted attempt from the dashboard
- **done when:** a Playwright test can kill the network mid-exam, reload, finish, and get the correct score; an expired attempt auto-submits

### 1.7 Post-exam report (P1)
- [ ] Summary: score, correct/wrong/skipped, **marks lost to negative marking**, pass/fail vs cutoff, you vs average vs topper (once N is large enough)
- [ ] Topic-wise accuracy bars, weakest highlighted
- [ ] Time per question + answer strip
- [ ] Per-question review: your answer, correct answer, explanation, option distribution %, average time
- [ ] Actions: "Practice weak topics" (creates a test), auto-add wrong answers to the mistake notebook, share card (server-rendered PNG/SVG → image)
- [ ] Lazy-load heavy sections (`hx-trigger="intersect once"`) after the `compute_report` job finishes
- **done when:** the report shell appears in < 300 ms after submit; all sections load in < 2 s

### 1.8 Dashboard (P1 basic)
- [ ] Score history sparkline, topic accuracy, recent attempts, resume card
- [ ] Mistake notebook (filter by topic, retry), bookmarks, personal notes
- **done when:** dashboard p95 < 100 ms, reading only precomputed rows

### 1.9 Background analytics jobs (P1)
- [ ] `after_submit` job: update `user_topic_mastery` (weighted recent accuracy), `question_stats` (counts, option distribution, median time), the mistake notebook
- [ ] Nightly job: recompute difficulty (§0 #8)

### 1.10 Content target (P1, non-code)
Plan and question rules: [`content/QUESTION_PLAN.md`](content/QUESTION_PLAN.md). Full topic list (301 topics, High/Medium/Low priority):
[`content/TOPICS.md`](content/TOPICS.md), built from [`content/topics.csv`](content/topics.csv).
**Goal: 50,000** (all High topics = 44,250 + the most-asked Medium). Every topic at target = 64,960.

| Section | Subjects | High | Full |
|---|---|---|---|
| Bangla | Bangla | 6,850 | 10,510 |
| English | English | 8,150 | 11,030 |
| General Knowledge | GK | 11,000 | 16,150 |
| Math & Reasoning | Math + Mental Ability | 7,250 | 11,760 |
| Science & Others | Science + ICT + Geography + Ethics | 11,000 | 15,510 |

- [ ] **Launch: 5,000 verified questions**, ≥ 25 in every High topic
- [ ] Stage 2: 20,000, every High topic ≥ 40% of its target, every Medium topic ≥ 25
- [ ] Stage 3: 50,000, all High topics at target, Medium ≥ 60%
- [ ] Stage 4: 64,960, every topic at target
- [ ] All available real past papers (BCS, Bank, Primary, NTRCA) imported and tagged with source + year
- [ ] Every topic: difficulty mix ~30% easy / 50% medium / 20% hard
- [ ] Current-affairs topics: review and retire questions older than ~2 years
- [ ] Seed the subject/topic tree from `content/topics.csv` (topic group, priority, target; `exam_weight` from BCS marks) so imports don't create stray topics
- [x] Student **Syllabus** page (`/syllabus`, `/syllabus/{exam}`): all subjects and topics, each exam's marks per section, topics grouped by importance per exam, practice per topic. Data: `content/topics.csv` (per-exam columns) + `content/exams.json`
- [x] **Bangla version** of the student site (switch: বাংলা / English in the menu, landing and login pages; cookie `shothik_lang`). Dictionary `internal/i18n/bn.go`; Bangla topic names `topic_bn`/`covers_bn` in `content/topics.csv` (English-subject topics stay English). `go test ./internal/i18n` fails if a template string has no Bangla. Questions and explanations are never translated; the admin portal stays English
- [x] Bangla version follow-ups (2026-12-16): Bangla digits (০-৯) for the site's own numbers (`{{n …}}`, `tf`, timer, count-ups; question text untouched); the language is saved in `user_profiles.lang` and restored on log-in and on a new device
- [x] Syllabus covers **12 exams in 5 groups** (from `docs/bangladesh_job_organizations_posts_subjects.md`): BCS, BPSC non-cadre, Bangladesh Bank, govt bank (BSC), private bank & MT, Primary, NTRCA, govt secondary teacher, Police SI, constable/Ansar/BGB/fire/prisons, ministry & directorate, autonomous bodies & state companies. Minimal redesign: exams grouped by category, plain marks bars, "Study first / Study next / If time allows"
- [ ] Out of scope for now (need professional subjects): judicial service (law), engineering, programmer/IT, medical, nursing, agriculture/fisheries/livestock posts, private IT/pharma/garments/NGO jobs
- [ ] Re-check `content/exams.json` when circulars change: only BCS is "official"; NTRCA is "proposed"; the other 10 splits are "typical" estimates
- [ ] Let students pick a target exam in their profile and open its syllabus by default; make `/syllabus` public (needs a layout that works logged out) for search traffic
- [x] Import preview: an unknown topic (not in the DB, not in topics.csv) is an error, with a "did you mean" hint, unless "create new topics" is ticked (`web import -create-topics`)
- [x] Require `difficulty` for publishing: blank-difficulty import rows go to review; single, bulk and form publishing refuse (CSV still allows blank)
- [x] Optional `subtopic` CSV/JSON column (`topics.parent_id`); export writes it back; stats roll subtopics up to their topic
- [x] Admin coverage page `/admin/coverage`: published vs target per topic, difficulty mix, past-paper share, review/draft counts, "High topics below 25" filter
- [ ] Write original explanations (copyright, PLAN risk #2)
- [ ] Two-person check for every previous-year answer key

### 1.11 Quality gates before launch (P1)
- [ ] Playwright: login → start mock → answer → offline → reload → submit → report
- [ ] testcontainers integration tests for scoring (negative marking, sections, grace period)
- [ ] Load test (k6): 2,000 concurrent exam takers autosaving every 5 s on the 4 vCPU box
- [ ] Lighthouse on a Moto-G-class device, throttled 3G: LCP < 2.5 s, JS < 80 KB gz
- [ ] Backups + restore drill (actually restore one)

---

## Phase 2: Engagement and money

### 2.1 Live exams
- [ ] Add Redis (now justified): leaderboard sorted sets, pub/sub for multi-instance SSE
- [ ] Scheduled window, lobby with countdown + participant count (prototype: `live.html`)
- [ ] Shuffle per student, one active session, tab-switch counter (light anti-cheat)
- [ ] Submit storm: write fast, score in workers, throttle SSE leaderboard updates to every 3–5 s
- [ ] Final merit list published after the window closes; rank + percentile
- [ ] Load test: 10k concurrent SSE clients + submit spike

### 2.2 Payments and access
- [ ] Packages per exam category + full access; subscriptions with expiry
- [ ] Gateways: bKash, Nagad, SSLCommerz (cards). Verify webhooks. Idempotent payment records
- [ ] Coupons, referral codes, referral rewards
- [ ] Free vs premium gating middleware

### 2.3 Habit features
- [ ] Daily quiz (same 15 questions for everyone, per category) + streaks
- [ ] Leaderboards: daily / weekly / per live exam, filtered by category
- [ ] Badges (modest): first 1,000 questions, 7-day streak, topic mastered

### 2.4 More exam modes
- [ ] Custom test builder (prototype: `builder.html`): subjects, topics, count, difficulty, time, "wrong before", "unseen only"
- [x] Previous-year paper replay (exact paper, real rules): `/prep/{exam}#papers`, built from question sources (2026-12-15)

### 2.4b Exam prep hub (`/prep`, built 2026-12-15)
- [x] Hub: every exam by category, past-paper count, next date (`internal/app/prep.go`)
- [x] Per exam: mock tests (full, or one section such as BCS › Bangla) built from the exams.json pattern, unseen questions first, pattern time and negative marking, practice mode too
- [x] Per exam: past papers (timed or practice), your best, everyone's average (first attempts)
- [x] Per exam: basic guide (stages, who can apply, tips, official site) from `content/guides.json`, en + bn
- [x] Upcoming dates (circular, application, admit card, exam, result) entered by staff at `/admin/events`; countdown on `/prep`
- [x] ICT & tech jobs category (2026-12-16): Bank Assistant Programmer, Bank (Senior) Officer IT, Govt Assistant Programmer & ICT Officer, Computer Operator & Office Typist; new CSE subject (18 topics) in topics.csv; migration 00005 adds the CSE subject
- [ ] CSE questions: none in the bank yet. Need Assistant Programmer / Officer (IT) past papers (source names "Bank Assistant Programmer", "Bank Officer (IT)", "Assistant Programmer", "Computer Operator" in guides.json)
- [x] Written exams (`/written`, 2026-12-16): written questions with Claude's model answer + key points; practice (open the answer any time) or timed (answers open on submit); self-marking by ticking key points; past written papers; admin review at /admin/written; `make import-written` and `WRITTEN` lists in scripts/sources (content/WRITTEN_FORMAT.md). No AI grading (zero budget)
- [ ] Written questions: none yet. Need written past papers (Bank AP / Officer IT written, BCS written, bank focus writing & translation)
- [ ] Map more paper sources to exams in `guides.json` → `papers` as new papers are imported (Bank, BCS 10th–46th…)
- [x] Global exams set by staff (`/global`): optional open/close window (Bangladesh time), countdown, permanent ranking (`/exams/{id}/ranking`), rank on the result page. Only each student's first timed attempt inside the window counts (2026-12-15)
- [x] Exam schedule page (`/schedule`): official dates + global exams by month, filter by exam (2026-12-15)
- [x] Custom mock builder (`/prep#custom`): subjects, any count, minutes, negative marking; one-tap presets on Home ("10 Q in 8 min") (2026-12-15)
- [x] Home numbers: rank among all students, questions solved, accuracy, study time, mocks & papers, subject strength, 12-week activity calendar (2026-12-15)
- [x] Rank in a past paper ("you beat 62%") on the result page once ≥ 30 other students' first timed attempts exist (2026-12-16)
- [x] Notebook `/notebook` (2026-12-16): my mistakes (last answer wrong; leaves once answered right), saved questions (bookmark on every result), retry either as a practice set
- [x] Weak topics: 3 lowest-accuracy topics (≥ 5 answers, < 80%) on home and the notebook → one-tap practice, unseen and wrong-before questions first
- [x] Current affairs `/current-affairs`: one set per month of current-affairs questions added (timed 36 s/Q, −0.25, or practice)
- [ ] Current affairs content routine: import new current-affairs questions every month
- [x] Study plan `/plan`: target exam + date (or the official date from `/admin/events`) + daily goal with a suggested target → countdown and today's progress on home; stored in `user_profiles`
- [ ] Written-exam help for BCS/Bank (focus writing, translation): later, not MCQ

### 2.5 Quality loop
- [ ] "Report wrong answer" button → queue → fix → **notify affected students** (in-app + push)
- [ ] Question quality dashboard: p-value, discrimination index, distractor analysis, auto-flag
- [ ] Weekly progress report (email/push), generated by a job

### 2.6 PWA-lite
- [ ] Manifest + service worker: cache the shell + the current exam page, queue answers offline (§0 #19)

---

## Phase 3: Intelligence
- [ ] Mastery model v2 (Elo/IRT, difficulty-aware)
- [ ] Readiness score (mastery × topic exam weight) + predicted score with range
- [ ] Spaced repetition (1/3/7/15 days, two correct answers in a row to graduate) → Smart revision mode
- [ ] Guess analysis, answer quadrant (per-question time thresholds §0 #7), answer-change analysis
- [ ] Study plan generator
- [ ] Admin business dashboards: DAU/MAU, cohorts, conversion, churn, abandoned attempts

## Phase 4: Scale
- [ ] Polished PWA or native app, full offline practice
- [ ] ClickHouse for answer analytics
- [ ] Discussion per question, B2B coaching-center accounts

---

## Prototype screens (frontend demo, `web/prototype/`)

| Screen | File | Shows |
|---|---|---|
| Dashboard | `index.html` | readiness ring, predicted score, streak, live countdown, mastery map, activity heatmap, score trend |
| Exam | `exam.html` (`?mode=practice` for practice mode) | OMR answer sheet palette, bubble fill, timer, autosave, mark for review, keyboard, scanner submit |
| Report | `report.html` | score count-up, stamp, answer strip, quadrant, guess analysis, topic bars, per-question review |
| Live | `live.html` | lobby countdown, live leaderboard with animated reordering |
| Notebook | `notebook.html` | mistake cards, flip-to-retry, spaced-repetition timeline |
| Builder | `builder.html` | custom test builder with a live "admit card" |
| Admin review | `admin-review.html` | scan ↔ extracted MCQs, confidence highlights, keyboard approve |
| Login | `login.html` | phone → OTP boxes → target-exam onboarding |
