# How questions get into shothik.: CSV/JSON vs image upload

**Decision (2026-12-08):** questions are added by **uploading CSV or JSON files**.
Image/scan → question extraction is **not** part of the product for now.
Figures for specific questions (geometry and similar) are a separate topic, handled later.

Format reference: [`content/QUESTION_FORMAT.md`](../content/QUESTION_FORMAT.md)

---

## The analogy: copying a recipe book

You want 500 recipes from a cookbook in your own kitchen notebook.

- **CSV/JSON = writing it out yourself.**
  It's free, and you control every word. But someone has to sit and type 500 recipes,
  and that person is you (or an AI chat, one batch at a time).

- **Image upload = using a photocopier plus an assistant who reads it out.**
  You put the book on the machine, and the assistant reads each page and fills in your notebook.
  You only check their work. It's fast, but you pay for every page,
  and the assistant sometimes misreads a word.

So the case for images was never "images are better data". It's about **who does the typing**.

## Comparison

| | CSV / JSON | Image upload |
|---|---|---|
| Who types | You or an AI chat | The machine (vision AI) |
| Cost per question | ~Free | You pay per page |
| Your time | High for past papers | Low (only review) |
| Accuracy | As good as your typing | Needs checking, especially Bangla |
| Server complexity | Low: parse, validate, save | High: storage, job queue, AI calls, review screen |
| Best for | AI-made model tests, already-typed sources | Printed-only past papers, guide books |

Image upload helps with only one kind of source: **questions that exist only on paper**
(old BCS papers, printed books). For questions that are already digital text,
or that an AI chat generates, images add cost and nothing else.

## Why CSV/JSON first is the right call

1. **Cheaper:** the server makes no AI calls.
2. **Simpler to build:** parse, validate, preview, save. No job queue, no object storage for scans.
3. **Already usable:** the format and a ready-made AI prompt exist in `content/QUESTION_FORMAT.md`.
4. **Printed papers still work:** photos can be turned into CSV outside the product
   (for example, by pasting them into a Claude session) and then uploaded as CSV.
   The server never pays for extraction.
5. **The image path can come later** if typing becomes the bottleneck, without changing the import format.

## How the CSV/JSON import will work

```
1. Upload     Admin uploads a .csv or .json file
2. Validate   Every row is checked:
                - all required fields present
                - exactly 4 options (a, b, c, d)
                - answer is A, B, C or D
                - lang is bn or en, difficulty is 1–3 or empty
                - Bangla text normalized (Unicode NFC)
                - duplicate check against existing questions
3. Preview    "48 OK, 2 errors (row 13: answer is 'E')". Fix the file and re-upload, or skip the bad rows
4. Explain    Claude writes an original explanation for every question
                (never copied from guide books)
5. Save       Questions go into Postgres as drafts. Admin publishes them
6. Live       Exam pages read questions from the database instead of data.js
```

## Question figures (separate topic, later)

Some questions need a picture (a geometry diagram, a pattern series, a map).
That is **not** image upload for extraction. It's a small image attached to one question.
The schema already supports it (`image_key` on questions and options),
and the format reserves an optional `image` column. To be designed when needed.

## Status

- [x] CSV format + AI prompt: `content/QUESTION_FORMAT.md`
- [ ] JSON format (same fields)
- [ ] Import command + upload page with validation and preview
- [ ] Exam pages read from Postgres instead of `web/prototype/assets/data.js`
