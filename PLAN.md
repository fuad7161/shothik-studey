# MCQ Government Job Prep Platform: Plan and Feature List

## 1. Core principles

Three things decide whether this product works:

1. **Correct questions.** One wrong answer key makes students stop trusting every analytic you show them. Question quality matters more than any feature.
2. **Every answer is a data point.** Store each answer a student gives: which option, how long it took, whether they changed it, whether they skipped it. All analytics come from this. If you don't save it from day one, you can't add it later.
3. **Fast question entry.** You will add thousands of questions, so the admin entry pipeline matters as much as the student app.

---

## 2. Content structure (design this first)

Everything else depends on how questions are organized.

```
Exam Category (e.g., Civil Service, Bank, Teacher, Railway)
 └── Subject (Bangla/English, Math, General Knowledge, Science, ICT...)
      └── Topic (e.g., Math → Percentage)
           └── Sub-topic (e.g., Percentage → Profit & Loss)
```

**Each question carries:**

| Field | Why |
|---|---|
| Stem (text + optional image + math formula support) | Content |
| 4 to 5 options (each can have an image) | Content |
| Correct answer(s) | Content |
| Explanation (text/image), optional video link | Learning value; students pay for this |
| Subject / Topic / Sub-topic | Topic analytics |
| **Source tag**: "Previous year: [Exam name], [Year]" or "Model / Practice" | "Previous year question" is the biggest selling point in govt job prep |
| Difficulty: set by you at first, then **recalculated from real student data** | Fair tests, adaptive practice |
| Language (support multiple, e.g., Bangla + English) | Local-language exams |
| Status: Draft → In Review → Published → Retired | Quality control |
| Version history | Fix mistakes without breaking old attempt reports |

---

## 3. Question entry pipeline (image/text → live questions)

This is your main daily workflow, so it needs to be fast.

```
Upload (images / PDF / pasted text)
   → OCR + AI extraction into structured JSON
   → Review screen (side-by-side: original image | extracted MCQs)
   → Auto checks (duplicates, missing answer, formatting)
   → Tagging (AI suggests topic/subject; you confirm)
   → Publish
```

**Features:**

- **Bulk upload:** drag in 50 photos or a PDF; each page becomes an extraction job in a background queue.
- **AI extraction:** a vision-capable LLM reads the image and returns strict JSON (stem, options, answer if present, suggested topic). It handles Bangla and other scripts much better than plain OCR.
- **Review screen** (most important):
  - Original image on the left, editable extracted questions on the right
  - Keyboard shortcuts (approve, next, set answer 1/2/3/4)
  - Confidence highlighting: fields the AI is unsure about show in yellow
- **Duplicate detection:** find near-duplicates by text similarity and offer to merge, or link them as "asked again in [Exam], [Year]". Repeat frequency is itself a valuable statistic.
- **AI-suggested answer + explanation:** the AI drafts these, you verify. Never auto-publish AI answers.
- **Other import paths:** CSV/Excel import, plus a manual form for one-off questions.
- **Two-person review (later):** if you hire content staff, one person enters questions and another approves them.
- **Student error reports:** "Report wrong answer" button. Reports go into a queue, and fixing one notifies the affected students. This builds trust quickly.

---

## 4. Exam system

### Exam modes

| Mode | Description |
|---|---|
| **Practice mode** | No timer; see the answer and explanation right after each question |
| **Topic test** | e.g., 20 questions from "Profit & Loss" |
| **Custom test builder** | Student picks subjects, topics, count, difficulty, time, and "only questions I got wrong before" or "unseen only" |
| **Full mock / model test** | Exact pattern of the real exam: same mark distribution, time, and negative marking |
| **Previous-year paper replay** | Take the real paper of a given year under real conditions |
| **Live exam** | Scheduled start time, everyone takes it together, live merit list. Strongest feature for engagement and retention. |
| **Daily quiz** | 10 to 20 questions a day; builds streaks |
| **Smart revision** | System picks your weak and forgotten questions (see section 6) |

### Exam engine features

- **Configurable rules per exam:** negative marking (e.g., −0.25, −0.5), section-wise marks, section time limits, pass mark
- **Server-controlled timer:** the client clock can't be trusted; the server records start time and enforces the deadline
- **Autosave every answer** to the server, so a refresh, lost connection, or dead battery never loses an exam
- **Resume** an interrupted exam (except live exams, which have fixed windows)
- **Question palette:** answered / unanswered / marked-for-review / visited, color-coded like real computer-based tests
- **Mark for review**, flag question, adjustable font size, dark mode
- **Shuffle** question and option order per student (live exams)
- **Light anti-cheat for live exams:** tab-switch counting, one active session per account, randomized order. Don't overdo it; strict proctoring annoys honest users.
- **Mobile-first:** most govt job candidates prepare on phones, often on slow networks. Keep pages light.

---

## 5. Post-exam report (the "satisfying" moment)

Show this immediately after submit. It's where students decide whether the platform is worth paying for.

### Summary section

- Score, correct / wrong / skipped, **marks lost to negative marking**
- **Rank and percentile** (for live and common mock tests)
- Comparison: you vs average vs topper
- Pass/fail against the exam's real or estimated cutoff

### Deep analysis

- **Subject- and topic-wise accuracy:** bar chart, weakest topics highlighted
- **Time analysis:** time per question; too fast and wrong (careless) vs too slow and right (needs speed practice)
- **Answer quadrant:**

  | | Fast | Slow |
  |---|---|---|
  | **Correct** | Strong | Knows it, needs speed |
  | **Wrong** | Careless or guessing | Concept gap |

- **Guess analysis:** "Your wrong answers cost you X marks. If you had skipped questions where you weren't sure, your score would be Y." Students rarely see this anywhere else.
- **Answer changes:** how often a changed answer went from right to wrong vs wrong to right
- **Difficulty breakdown:** accuracy on easy / medium / hard
- **Per question:** your answer, the correct answer, explanation, the % of all students who chose each option, and average time taken

### Actions from the report

- "Practice my weak topics": one click creates a test from them
- Add wrong questions to the mistake notebook automatically
- Share the score card as an image (free marketing)

---

## 6. Long-term progress tracking

This is what keeps students subscribed for months.

### Dashboard

- **Overall readiness score** for their target exam (e.g., "68% ready for [Exam]"), calculated from topic mastery weighted by how often each topic appears in real exams
- **Predicted score:** estimated mark in the real exam, with a range
- **Score trend:** mock test scores over time, with percentile trend
- **Topic mastery map:** heatmap of every topic (red, yellow, green). Students love seeing it turn green.
- **Syllabus coverage:** % of topics and questions attempted
- **Study activity:** GitHub-style calendar heatmap, streaks, daily time spent
- **Weak / improving / strong topics** list, updated automatically
- **Weekly report:** "This week: 340 questions, accuracy +6%, Geometry improved, Bangla Grammar dropped" (also send it by email or push)

### Smart learning

- **Mastery model per topic:** start simple (weighted recent accuracy), later move to an Elo/IRT-style model that accounts for question difficulty. Getting a hard question right should count more.
- **Spaced repetition:** wrong questions come back after 1, 3, 7, and 15 days until answered correctly twice. This is "Smart revision" mode.
- **Mistake notebook:** all wrong questions, filterable by topic, with retry
- **Bookmarks and personal notes** on questions
- **Goals:** "Exam date: [date], target: 150 questions/day". The system shows whether the student is on track.
- **Study plan generator (later):** daily plan built from exam date, weak topics, and syllabus weight

### Motivation (keep it modest)

- Streaks, badges (first 1000 questions, 7-day streak, topic mastered)
- Leaderboards: daily / weekly / per live exam, filtered by exam category
- Avoid heavy game mechanics; serious students find them childish

---

## 7. Admin and content analytics

You also need analytics on your own questions and business.

### Question quality analytics (important)

- **Real difficulty:** the % of students who answered correctly. Auto-update the difficulty tag.
- **Discrimination index:** do top students get it right more often than weak students? If not, the question or its answer key is probably wrong. Auto-flag these for review.
- **Distractor analysis:** an option nobody picks is a useless option; an option picked more often than the correct one may mean the key is wrong
- **Most reported questions** queue

### Content coverage

- Questions per topic vs the topic's weight in the real exam, showing where to add more questions
- Previous-year coverage: which exam papers and years are complete

### Business analytics

- Daily/monthly active users, signups, retention cohorts (do week-1 users come back in week 4?)
- Exams taken, completion rate (exams started but abandoned show where the UX hurts)
- Free → paid conversion, revenue, churn
- Live exam participation

---

## 8. Users, access, and monetization

- **Auth:** phone number + OTP (most common for this audience), Google login, email
- **Profile:** target exam(s), exam date, education level. Personalizes the dashboard.
- **Free tier:** daily quiz, limited practice, some previous-year papers, basic report
- **Premium:** unlimited mocks, live exams, full analytics, explanations, smart revision
- **Packages:** sell per exam category ("Bank Job Package – 6 months"), plus a full-access plan
- **Payments:** use local gateways for your country (mobile wallets matter a lot for this audience) plus cards
- **Coupons and referral codes:** referral is a strong growth channel in exam prep
- **Roles:** Student, Content Editor, Reviewer, Admin

---

## 9. Tech architecture: Go + HTMX

**Decision:** Go backend, HTMX frontend. The server renders HTML, and the browser ships almost no JavaScript. This gives a very fast first load on cheap phones and slow networks, one language for all logic, and a single deployable binary.

**The key idea:** HTMX should drive about 90% of the app (navigation, forms, lists, search, dashboards, admin). A few screens need instant client-side state (the exam screen, the timer, the review screen with keyboard shortcuts). Those get small **Alpine.js** blocks inside the HTMX page. Forcing a server round-trip on every click in an exam would feel laggy on 3G. Combining the two means no feature has to be compromised.

### 9.1 Stack

| Layer | Choice | Why |
|---|---|---|
| Language | **Go 1.23+** | Fast, low memory, great concurrency for live exams |
| HTTP router | **stdlib `net/http`** (method + path patterns) or **chi** | No heavy framework; middleware is simple |
| Templates | **templ** (`a-h/templ`) | Type-safe, compiled Go templates; reusable components; very fast rendering; ideal for returning HTMX fragments |
| Interactivity | **HTMX 2** + extensions: `sse`, `preload`, `response-targets`, `idiomorph` (morph swaps) | Server-driven UI with an SPA feel |
| Client state islands | **Alpine.js** (~15 KB) | Exam navigation, timer, palette, keyboard shortcuts, optimistic UI |
| CSS | **Tailwind CSS** via the standalone CLI (no Node.js needed) | Small purged CSS, quick to build |
| Charts | **Server-rendered SVG from templ** for bars, heatmaps, sparklines, mastery map; **uPlot** (~45 KB) only for interactive trend charts | Most charts ship zero JS and render instantly |
| Math | **KaTeX**, pre-rendered to HTML on the server when a question is saved | No math rendering cost in the browser |
| Database | **PostgreSQL 16+** with **pgx** driver + **sqlc** (SQL → type-safe Go code) | Fastest Go Postgres stack; plain SQL, no ORM overhead |
| Migrations | **goose** | Simple, SQL-file based |
| Background jobs | **River** (Postgres-backed job queue for Go) | No extra queue service; jobs can be enqueued in the same transaction as the data |
| Cache / realtime | **Redis** (or Valkey) | Live leaderboards (sorted sets), pub/sub for SSE across servers, rate limiting |
| Sessions / auth | Cookie sessions via **alexedwards/scs** (Redis store); phone OTP + Google OAuth | Cookies fit HTMX naturally; no JWT complexity |
| Search & duplicates | Postgres full-text + **pg_trgm**; later **pgvector** for meaning-based duplicate detection | No separate search engine needed early on |
| Files | S3-compatible storage (**Cloudflare R2** or MinIO) + CDN; images converted to **WebP** on upload (govips/libvips) | Small images, cheap bandwidth |
| PDF → images | `pdftoppm` (poppler), called from a worker | Reliable page splitting for extraction |
| AI extraction | A vision-capable LLM API, called from River jobs, with strict JSON schema output | Image → structured MCQ |
| Reverse proxy | **Caddy** | Automatic HTTPS, HTTP/2 + HTTP/3, compression |
| Observability | `log/slog` structured logs, **Prometheus** metrics + **Grafana**, OpenTelemetry traces | Find slow queries and handlers early |
| Testing | Go tests + **testcontainers** (real Postgres) + **Playwright** for the exam flow end-to-end | The exam flow must never break |
| Analytics (later) | Postgres partitioned tables + precomputed aggregates; **ClickHouse** once answer rows reach hundreds of millions | Don't over-engineer early |

### 9.2 Project layout (modular monolith)

One codebase, one binary, run in two modes (`web` and `worker`). It's split into clear modules, so a module can become its own service later if ever needed.

```
mcq-exam/
├── cmd/
│   ├── web/            # HTTP server
│   └── worker/         # River job workers (extraction, analytics, emails)
├── internal/
│   ├── auth/           # OTP, OAuth, sessions, roles
│   ├── catalog/        # exam categories, subjects, topics
│   ├── question/       # question bank, versions, sources, duplicates
│   ├── ingest/         # upload → extraction → review pipeline
│   ├── exam/           # exam templates, attempts, timer, scoring
│   ├── live/           # live exams, leaderboard, SSE hub
│   ├── analytics/      # reports, mastery, readiness, question stats
│   ├── revision/       # spaced repetition, mistake notebook
│   ├── billing/        # packages, payments, coupons
│   ├── admin/          # admin pages
│   └── platform/       # db, redis, storage, config, middleware, logging
├── db/
│   ├── migrations/     # goose SQL files
│   └── queries/        # sqlc SQL files
├── web/
│   ├── components/     # templ components (buttons, cards, charts as SVG)
│   ├── pages/          # templ full pages
│   ├── partials/       # templ HTMX fragments
│   └── static/         # htmx, alpine, css, uplot (embedded into binary)
└── Makefile
```

Static files are embedded into the binary with `go:embed`, so deployment means copying one file.

### 9.3 Advanced HTMX patterns to use

| Pattern | Where | How |
|---|---|---|
| **Same handler, full page or fragment** | Everywhere | Check the `HX-Request` header: return just the partial for HTMX, the full layout for direct visits and refreshes. Every URL stays shareable and bookmarkable. |
| **`hx-boost` + `preload`** | All navigation links | Links swap only the body, and pages start loading on `mousedown`/`touchstart`. Navigation feels instant. |
| **Morph swaps (idiomorph)** | Dashboards, lists | Updates only what changed, keeping scroll position, focus, and open dropdowns |
| **Out-of-band swaps (`hx-swap-oob`)** | Bookmark, report error, purchase | One response updates several places (button state + counter + toast) |
| **Lazy-loaded widgets** (`hx-trigger="load"` / `"intersect once"`) | Dashboard, exam report | The page shell renders in milliseconds; heavy analytics cards load in parallel as they come into view |
| **Active search** (`hx-trigger="input changed delay:300ms"`) | Question search, admin filters | Live results without a search button |
| **Infinite scroll** (`hx-trigger="revealed"`) | Question bank, mistake notebook, history | Keyset pagination in SQL (no slow `OFFSET`) |
| **Server-Sent Events** (`sse` extension) | Live exam leaderboard, extraction progress, live exam countdown | Server pushes ready-made HTML fragments; Redis pub/sub fans out across servers |
| **`hx-sync`** | Autosave, rapid clicks | Prevents racing requests (`hx-sync="this:queue last"`) |
| **`response-targets`** | Forms | 422 validation errors go to an inline error box; 5xx goes to a global toast |
| **`hx-push-url` / `hx-replace-url`** | Filters, tabs, custom test builder | Filter state lives in the URL, so back/forward and sharing work |
| **`HX-Trigger` response header** | After submit, purchase, etc. | The server fires client events (e.g., `examSubmitted`) that other parts of the page listen to |
| **Loading indicators** (`hx-indicator`, `hx-disabled-elt`) | All buttons/forms | No double submits; clear feedback on slow networks |
| **CSRF** | Global | Token set once on `<body hx-headers='{"X-CSRF-Token": "..."}'>` |

### 9.4 The exam screen (the most important design)

A naive HTMX exam (one request per question) would be slow and fragile. Instead:

1. **One request loads the whole exam.** All questions are rendered server-side into a single HTML page (a 100-question exam is roughly 40 to 80 KB compressed). Moving between questions happens in Alpine, with zero network calls.
2. **Answers are kept locally first.** Each click updates Alpine state and is mirrored to `localStorage`, so a refresh or crash loses nothing.
3. **Autosave in batches.** Changed answers are sent every few seconds, and on every page hide event (`visibilitychange` + `navigator.sendBeacon`), as one small batch request. The server upserts them in a single query. This is far cheaper than one request per click, and it survives flaky networks (it retries until the server confirms).
4. **The server owns the timer.** The page receives `deadline` (server time). Alpine shows the countdown, but the server rejects answers after the deadline plus a small grace period, and auto-submits expired attempts with a River job.
5. **Per-question time tracking.** Alpine measures how long each question is visible, pausing when the tab is hidden, and counts answer changes. These are sent with the batch and feed the time analysis and the answer quadrant.
6. **Submit is a normal HTMX request** that redirects to the report page. The report shell appears immediately, and heavy analytics sections lazy-load once the background job finishes computing them.
7. **Shuffling** of questions and options is seeded per attempt on the server, so a refresh shows the same order.

### 9.5 Performance targets and techniques

**Targets**
- Server response: **under 30 ms p95** for normal pages, **under 100 ms** for dashboards
- First load on a slow 3G phone: **under 2 s**; total JS **under 80 KB** (htmx + Alpine + extensions)
- Live exam: **10,000+ concurrent students** on a modest server

**Techniques**
- **sqlc + pgx with connection pooling** (`pgxpool`); every hot query checked with `EXPLAIN ANALYZE` and indexed
- **Partition `attempt_answers` by month.** It will be the biggest table by far.
- **Precompute, don't recompute.** After each submit, a River job updates `user_topic_mastery`, `question_stats`, and the report. Dashboards read small precomputed rows.
- **Cache published questions** in memory (they rarely change) and HTML fragments in Redis where useful. Use `ETag` / `Cache-Control` for question images and static assets.
- **Static assets fingerprinted** (`app.3f9a.css`) with year-long immutable caching
- **Brotli/gzip** compression and HTTP/2/3 through Caddy
- **Live exam submit storm:** submissions are written quickly and scored by workers; ranks come from a Redis sorted set; the SSE leaderboard is throttled to update every few seconds, not on every submit
- **Bulk inserts with `COPY`** for imports and batch answer saving
- **Rate limiting** per user/IP in Redis (OTP, login, autosave)
- **Profile in production** with `pprof` behind an admin-only route

### 9.6 Ingest pipeline in Go

```
Upload (HTMX form, multipart)
  → store original in R2 → create ingest_batch row
  → River job: split PDF into pages (pdftoppm), convert to WebP
  → River job per page: call vision LLM → validate JSON against schema
      → save as draft questions with confidence scores
      → pg_trgm / pgvector duplicate check → mark possible duplicates
  → SSE pushes progress ("Page 12/40 done") to the admin screen
  → Review screen: image on left, Alpine-powered editor on right,
    keyboard shortcuts, HTMX save/approve per question
  → Publish: KaTeX pre-render, version row created, cache invalidated
```

The worker runs a limited number of extraction jobs at once, retries with backoff on API errors, and logs cost per page so you can see extraction spend.

### 9.7 Deployment

- **Start:** one VPS (4 vCPU / 8 GB) running Caddy + `web` binary + `worker` binary + Redis, with **managed PostgreSQL** (or self-hosted with daily backups + point-in-time recovery)
- **Deploy:** build the binary in CI, copy it over, restart with systemd (or a single Docker image); zero-downtime restart via Caddy health checks
- **Scale later:** add more `web` instances behind Caddy (they're stateless; sessions live in Redis), add a Postgres read replica for analytics queries, move heavy analytics to ClickHouse

### Core data model (simplified)

```
users, user_profiles, subscriptions, payments
exam_categories, subjects, topics, subtopics
questions, question_options, question_versions, question_sources
exams (template: rules, sections, timing), exam_questions
attempts (user, exam, started_at, submitted_at, score, rank)
attempt_answers  ← most important table:
    attempt_id, question_id, question_version, selected_option,
    is_correct, time_spent_ms, answer_changes, marked_for_review, answered_at
user_topic_mastery (precomputed, updated after each attempt)
review_queue (spaced repetition schedule)
question_stats (precomputed: p-value, discrimination, option distribution)
reports (error reports), bookmarks, notes
```

### Key architecture decisions

- **Precompute analytics after each submit** (background job). Don't calculate a student's full history on every dashboard load.
- **Link answers to the question version** they saw, so fixing a question doesn't corrupt old reports.
- **Live exam load:** thousands of students submit in the same minute. Put submissions in a queue, compute ranks from Redis, and publish the final merit list after the window closes.

---

## 10. Phased roadmap

Don't build everything at once. Analytics are only meaningful once you have questions and users.

### Phase 1: MVP (about 6 to 10 weeks)

- Content structure + admin panel + **AI extraction & review pipeline**
- Question bank with explanations and previous-year tags
- Practice mode, topic test, mock test (timer, negative marking, autosave)
- Post-exam report: score, topic breakdown, time per question, explanations
- Basic dashboard: score history, topic accuracy, mistake notebook, bookmarks
- Phone/Google login
- **Target: 3,000 to 5,000 verified questions before launch**

### Phase 2: Engagement and money

- Live exams + merit list + percentile
- Payments, packages, coupons
- Daily quiz, streaks, leaderboards
- Custom test builder, previous-year paper replay
- Student error reporting + question quality analytics
- Weekly progress report

### Phase 3: Intelligence

- Mastery model (Elo/IRT), readiness score, predicted score
- Spaced repetition smart revision
- Guess analysis, answer-quadrant report
- Study plan generator
- Admin business dashboards, cohort retention

### Phase 4: Scale

- Mobile app (or polished PWA), offline practice
- ClickHouse for analytics
- Discussion per question, teacher/coaching-center accounts (B2B)

---

## 11. Risks to plan for

1. **Wrong answer keys** will destroy trust. Use human review, the discrimination-index auto-flag, and a visible "report error" button.
2. **Copyright:** official previous-year govt exam questions are generally fair to use, but copying coaching-center books or paid apps' question banks can get you into legal trouble. Write your own explanations.
3. **Cold start:** rank and percentile are meaningless with 20 users. Show them only once enough people have taken a test, and push live exams early to build crowds.
4. **Over-building:** don't build IRT models before you have users. Collect the raw data correctly from day one; the smart features can come later.
5. **Slow phones and networks:** test on a cheap Android phone over 3G. If the exam page lags, users leave.
6. **Overusing HTMX:** don't make a server round-trip for things that must feel instant (moving between exam questions, timer, keyboard shortcuts). Use Alpine there. Server round-trips are for loading and saving data.

---

## 12. Open questions

- **Which country and exams?** This affects the syllabus structure, languages, and payment gateways.
- **How many users are expected** in the first year? This affects how heavy the infrastructure needs to be.
- ~~Which stack?~~ Decided: Go backend + HTMX (with Alpine.js islands) frontend. See section 9.
