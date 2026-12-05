# shothik. (সঠিক): MCQ govt job prep for Bangladesh

**shothik.study** · *সঠিক* means "correct", as in সঠিক উত্তর (the correct answer). It names principle #1 in PLAN.md: every answer key must be correct.

Go + HTMX + Alpine modular monolith. See **`PLAN.md`** (product and architecture) and **`TODO.md`** (build list, including a critical review of the plan).

## Run the frontend demo

```bash
make demo            # → http://localhost:8080  (Go binary serves web/prototype, embedded)
# or, without Go:
cd web/prototype && python3 -m http.server 8080
```

The demo is **frontend only**. Data comes from `web/prototype/assets/data.js`, and attempts are saved in `localStorage`.

| Screen | URL |
|---|---|
| Dashboard | `/index.html` |
| Mock exam (OMR answer sheet, timer, autosave, scanner submit) | `/exam.html` |
| Practice mode (instant feedback) | `/exam.html?mode=practice` |
| Post-exam report | `/report.html` |
| Live exam lobby + leaderboard | `/live.html` |
| Mistake notebook / smart revision | `/notebook.html` |
| Custom test builder | `/builder.html` |
| Admin: AI extraction review | `/admin-review.html` |
| Login / onboarding | `/login.html` |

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
cmd/web, cmd/worker      binaries (web serves the prototype for now)
internal/<module>        auth, catalog, question, ingest, exam, live, analytics, revision, billing, admin, platform
db/migrations            goose SQL (00001_init.sql is a reviewed DRAFT)
web/prototype            static frontend demo (becomes templ components)
web/static               production assets (vendored Alpine)
```

## Prototype → production notes

- Each page's Alpine component (`function exam() {...}`) maps 1:1 to an `Alpine.data()` island inside a templ page. Keep logic in components so the CSP build works (TODO §0 #12).
- Alpine gotchas found while building this: `<template x-for>` doesn't work inside `<svg>` (build the SVG as a string or render it server-side in templ). A numeric string in `x-for` is treated as a range. Boolean attribute bindings must be real booleans (`!!(...)`).
