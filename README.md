# shothik. (সঠিক): MCQ govt job prep for Bangladesh

**shothik.study** · *সঠিক* means "correct", as in সঠিক উত্তর (the correct answer). It names principle #1 in PLAN.md: every answer key must be correct.

Go + HTMX + Alpine modular monolith. See **`PLAN.md`** (product and architecture) and **`TODO.md`** (build list, including a critical review of the plan).

## Run it

Needs Go 1.25+. There is no local database: everything runs against the Supabase database, the same one the live site on Render uses.

```bash
cp .env.example .env                              # then paste your Supabase DATABASE_URL into .env
make migrate                                      # create the tables (also runs on every server start)
make admin EMAIL=fuadul202@gmail.com NAME="Fuad"  # first admin account (asks for a password)
make run                                          # student site → http://localhost:8080   admin → /admin
```

Because local runs use the live database, anything you import or change locally is live. Run `make backup` before big imports.

**Admin account:** `fuadul202@gmail.com` (name: Fuad). The password is never stored in this repo. If you forget it, run the same `make admin` command again to set a new one.

The server applies database migrations when it starts.

**Going live for free** (Supabase + Render + Backblaze, backups and restore): see [`docs/deploy.md`](docs/deploy.md).

### Student site (`/`)

| Page | What it does |
|---|---|
| `/` | Logged out: landing page. Logged in: home with stats (exams done, accuracy, average score, streak), unfinished attempts, **quick practice** (pick a subject → questions you haven't seen, instant answers), published exams, recent results |
| `/signup`, `/login` | Email + password accounts (free; phone OTP can be added later) |
| `/exams/{id}` | Exam rules → **Start exam** (timed, negative marking) or **Practice mode** (no timer, answer shown after each pick) |
| `/attempts/{id}` | The OMR-sheet exam page while running; the result afterwards (score, negative marks, per-subject bars, every answer with the explanation) |
| `/history` | All your results |

How exams behave:
- The **server keeps the clock**. The page counts down from the server's "seconds left". Answers arriving more than 30 s after the deadline are refused, and an attempt left open past its deadline is scored automatically.
- Answers **autosave** every 3 s. Unsent changes are kept in the browser (localStorage) and resent after a reload or a lost connection. Older autosaves can't overwrite newer ones.
- Options are **shuffled per attempt** (if the exam allows it). Answers are stored by option id, so results and statistics stay correct.
- Each attempt freezes the question **version** it showed, so editing a question later never changes old results.

### Admin portal (`/admin`)

| Page | What it does |
|---|---|
| Dashboard | Totals, questions per subject (published / review / draft), % ready for students, language and difficulty split, questions added per day, thin topics, sources, recent imports |
| Questions | Live search (Bangla-aware), filters by subject, topic, status, language, difficulty, source and missing explanation; bulk publish, review or retire |
| Review | Queue of questions that need a human: rows with a `note`, a missing picture, or imported unpublished. **Save & next** steps through it |
| Add / edit | Form with a live student-view preview. Press 1–4 to mark the answer, Ctrl+Enter to save. Edits to the text, options, answer or explanation create a new **version**, so old attempts keep what the student saw |
| Import | Upload or paste CSV/JSON in the `content/QUESTION_FORMAT.md` format → **preview** (each row: new, asked again, duplicate or error) → import. Repeats of an existing question are linked as "asked again" with the new source, not copied |
| Exams | Create an exam from a **past paper** (all published questions tagged e.g. "BCS Prelim 44th") or a **random set** from a subject/topic; time limit, negative mark, pass mark, shuffle; publish/unpublish. Each exam page shows % correct per question and every attempt |
| Topics | Subjects and topics with counts; add, rename, merge, delete |
| Users | Students and staff, roles (admin, editor, reviewer), disable, **reset password** |

Import from the terminal too: `make import FILE=content/bcs_44th.csv` (or `make import-check FILE=…` to validate only).

### Old frontend demo

The static prototype (fake data from `web/prototype/assets/data.js`) is still at **`/demo/`**. Its screens show where the student app is going:

| Screen | URL |
|---|---|
| Dashboard | `/demo/index.html` |
| Mock exam (OMR answer sheet, timer, autosave, scanner submit) | `/demo/exam.html` |
| Practice mode (instant feedback) | `/demo/exam.html?mode=practice` |
| Post-exam report | `/demo/report.html` |
| Live exam lobby + leaderboard | `/demo/live.html` |
| Mistake notebook / smart revision | `/demo/notebook.html` |
| Custom test builder | `/demo/builder.html` |
| Login / onboarding | `/demo/login.html` |

## Design language: "OMR sheet"

The UI borrows from the thing every candidate already knows: the bubble answer sheet.

- **Paper** background with grain, an exercise-book double margin line, and **timing marks** on the edges of sheets
- **Dropout-red** (`--omr`) for printed structure: bubbles, rules, eyebrows
- **Pens with meaning:** graphite fill = your mark · blue ballpoint = your answer · green = correct · red pen = wrong / negative marks · yellow highlighter = marked for review
- **Stamps** (`.stamp`) for verdicts, **sticky notes** (`.note`, toasts) for nudges, **Caveat** handwriting for examiner-style annotations
- Hard ink shadows: cards feel like stacked paper and buttons press down
- Type: Bricolage Grotesque (display), Instrument Sans (UI), Hind Siliguri (Bangla), IBM Plex Mono (numbers)

Motion is CSS-only and uses only `transform`/`opacity`, so it stays smooth on cheap phones. It respects `prefers-reduced-motion`, and a **Lite mode** toggle (in the rail) turns animation off.

Design tokens live in `web/prototype/assets/app.css`. Shared helpers (`<x-rail>`, `<x-i>` icons, `toast()`, `confetti()`, `x-count`) are in `assets/shell.js`.

## Layout

```
cmd/web                  server + CLI: serve, migrate, create-admin, import
cmd/worker               background jobs (not started yet)
internal/platform        config, db (pgx pool, embedded goose migrations, WithTx), httpx middleware
internal/auth            email + password accounts (PBKDF2), Postgres sessions, roles, login/sign-up rate limits
internal/exam            exams, attempts (frozen question set, autosave, server clock, scoring), history, stats
internal/app             student site handlers
internal/catalog         subjects and topics
internal/question        questions + immutable versions, Bangla search keys, duplicate detection
internal/ingest          CSV/JSON parse → validate → preview → commit
internal/admin           admin handlers, dashboard stats, server-rendered SVG charts
internal/platform/view   template renderer, icons, shared template helpers, flash messages
db/migrations            goose SQL, embedded in the binary
web/templates/admin      admin pages (html/template)
web/templates/app        student pages
web/static               css (app.css design tokens + admin.css), js, vendored htmx + Alpine
web/prototype            static frontend demo, served at /demo/
```

**Stack note:** pages use the standard library's `html/template` and plain `pgx` queries, not templ and sqlc as PLAN.md §9 proposed. That means no code-generation step and no extra tools to install. Switching later is mechanical if it's ever worth it.

## Prototype → production notes

- Each page's Alpine component (`function exam() {...}`) maps 1:1 to an `Alpine.data()` island inside a templ page. Keep logic in components so the CSP build works (TODO §0 #12).
- Alpine gotchas found while building this: `<template x-for>` doesn't work inside `<svg>` (build the SVG as a string or render it server-side in templ). A numeric string in `x-for` is treated as a range. Boolean attribute bindings must be real booleans (`!!(...)`).
