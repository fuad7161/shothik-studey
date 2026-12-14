# Source PDFs → questions: progress log

Every past-paper PDF that has been scanned is listed here, so nothing is done twice.
**Before scanning a PDF, check this table** by file name *and* by fingerprint: the same paper is often
shared under different names (e.g. the 16th NTRCA school paper exists from LiveMCQ and from bdcircularzone).

## Folders
| Where | What | In git? |
|---|---|---|
| `content/sources/*.pdf` | PDFs not scanned yet | no (third-party files) |
| `content/sources/done/` | PDFs already scanned | no |
| `scripts/sources/<name>.py` | **The source of truth**: questions from one PDF + Claude's explanations | yes |
| `content/questions/pending/<name>.csv` | Built from the `.py`, waiting to be imported | no (rebuild any time) |
| `content/questions/imported/<name>.csv` | Already imported; kept as a record | no |
| this file | What is scanned, what is imported | yes |

## Flow (all from the terminal)
```
make questions-status          what is waiting, what is done
make questions                 build pending/*.csv for every source not imported yet
make import-questions          check all → you type "yes" → backup → import → move to imported/ → mark below
make import-questions NAME=ntrca_18th_school    just one
```
`make import-questions` checks every waiting file first and imports nothing if any has errors.
Questions with a `note` are imported into the admin review queue instead of going live.

## Scanning a new PDF (Claude)
1. Read the PDF page by page (as images: the Bangla text layer in these PDFs is broken, and many are scans).
2. Copy question and options exactly; fix only obvious typos, and say so in `note`.
3. Check every answer key. Disputed keys, time-bound facts and wording problems go in `note`.
4. Skip questions the exam board cancelled; list them in the data file's `SKIPPED`.
5. Write an original explanation for every question (never copied from the PDF).
6. Save as `scripts/sources/<name>.py`, move the PDF to `content/sources/done/`, add a row below (status `extracted`).
7. Stop for the owner's review. The owner runs `make questions` and `make import-questions`.

## Done

Status: **extracted** = scanned, waiting for review/import · **imported <date>** = in the live database (set by `make import-questions`).

| PDF (in `content/sources/done/`) | Fingerprint (sha256, first 16) | Pages | Exam | CSV | Questions | Skipped | Flagged in `note` | Status | Date |
|---|---|---|---|---|---|---|---|---|---|
| 18th-ntrca-question-solution-school-level.pdf | `9f7770f2e32db943` | 24 | 18th NTRCA, school level (15 Mar 2024) | `ntrca_18th_school.csv` | 100 | 0 | 12 | imported 2026-12-15 | 2026-12-14 |
| 16th-NTRCA-School-Question-Solution-PDF.pdf | `d236b17a749190c5` | 16 | 16th NTRCA, school level (2019) | `ntrca_16th_school.csv` | 96 | 4 (Q3, 16, 17, 58: cancelled) | 8 | imported 2026-12-15 | 2026-12-14 |

## Known duplicates among the PDFs not scanned yet
- `16th-NTRCA-School-Phase-2-Question-Solution.pdf` is a *different* sitting (phase 2), not a copy.
- The bdcircularzone files (`*-bdcz.pdf`) cover rounds 1–15 and overlap with the LiveMCQ files for rounds 10, 12, 14, 15. Check the exam round before scanning; prefer the LiveMCQ copy (it has a text layer and an answer key).
