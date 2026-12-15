# Source PDFs → questions: progress log

Every past-paper PDF that has been scanned is listed here, so nothing is done twice.
**Before scanning, run `make check-pdfs`**: it checks every PDF in `content/sources/` by fingerprint (the same
file under any name) and by exam (a different file of a paper we already have), using the tables below.

## Already have: don't download these again (updated 2026-12-16)
| Exam | Papers done |
|---|---|
| **NTRCA** | 1st–5th (written exams, no MCQ) · 6th · 7th · 8th · 9th · 10th school, school-2, college · 11th school, school-2 · 12th school, school-2, college · 13th school, school-2 · 14th school, school-2, college · 15th school, school-2, college · 16th school, school-2 · 18th school |
| **BCS prelim** | 33rd, **partial** (Q1–89 of 200): a complete 33rd paper is still useful |
| **Primary Asst. Teacher** | 2024 phase 1, phase 2, phase 3 |

**Still missing, worth finding:** NTRCA 17th (all levels), 11th/13th/16th/18th college, 18th school-2 · BCS prelims (10th–51st, only 33rd partly done) · Primary rounds other than 2024 · any bank exam (Bangladesh Bank AD/Officer, Bankers' Selection Committee) · Police SI, govt office jobs.

The PDFs themselves were deleted on 2026-12-16 to free space; their fingerprints below are enough to recognise them again.

## Folders
| Where | What | In git? |
|---|---|---|
| `content/sources/*.pdf` | PDFs not scanned yet | no (third-party files) |
| `content/sources/done/` | PDFs already scanned (may be emptied to save space: the fingerprints here are what count) | no |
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
0. `make check-pdfs`: skip anything marked ✗; for ⚠ scan only if it is a different set or more complete.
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
| 6th-NTRCA-Question-bdcz.pdf | `580be997235599e2` | 7 | 6th NTRCA (2010); one printed page missing from the PDF (Q30–41) | `ntrca_6th.csv` | 79 | 21 | 11 | imported 2026-12-15 | 2026-12-15 |
| 7th-NTRCA-Question-bdcz.pdf | `34457a899bac69ce` | 7 | 7th NTRCA (2011); PDF stops at Q79 | `ntrca_7th.csv` | 76 | 3 | 11 | imported 2026-12-15 | 2026-12-15 |
| 8th-NTRCA-Question-bdcz.pdf | `48008e7234c7ced7` | 8 | 8th NTRCA (2012) | `ntrca_8th.csv` | 94 | 6 | 8 | imported 2026-12-15 | 2026-12-15 |
| 9th-NTRCA-Question-bdcz.pdf | `619e55daf0ae9caf` | 9 | 9th NTRCA (2013) | `ntrca_9th.csv` | 94 | 6 | 8 | imported 2026-12-15 | 2026-12-15 |
| 10th_ntrca_school_question_solution_pdf.pdf<br>10th-NTRCA-Question-School-bdcz.pdf | `66d0e97498c66528` `c4c8556950466b5f` | 16 + 8 | 10th NTRCA, school (2014) | `ntrca_10th_school.csv` | 98 | 2 | 7 | imported 2026-12-15 | 2026-12-15 |
| 10th-NTRCA-Question-School-2-bdcz.pdf | `c40844cf10877b15` | 9 | 10th NTRCA, school-2 (2014) | `ntrca_10th_school2.csv` | 96 | 4 | 13 | imported 2026-12-15 | 2026-12-15 |
| 10th_ntrca_college_question_solution_pdf.pdf | `c12469a8f8a8a2db` | 17 | 10th NTRCA, college (2014) | `ntrca_10th_college.csv` | 99 | 1 | 11 | imported 2026-12-15 | 2026-12-15 |
| 11th-NTRCA-Question-School-bdcz.pdf | `5419e27b0e61735d` | 9 | 11th NTRCA, school (2014) | `ntrca_11th_school.csv` | 97 | 3 | 11 | imported 2026-12-15 | 2026-12-15 |
| 11th-NTRCA-Question-School-2-bdcz.pdf | `fe2a13c0704dcb02` | 9 | 11th NTRCA, school-2 (2014) | `ntrca_11th_school2.csv` | 97 | 3 | 13 | imported 2026-12-15 | 2026-12-15 |
| 12th_ntrca_job_solution_school.pdf<br>12th-NTRCA-Question-School-bdcz.pdf | `6f8add68aef4b0c8` `69d98cc7d72fc00d` | 27 + 9 | 12th NTRCA, school (2015) | `ntrca_12th_school.csv` | 98 | 2 | 7 | imported 2026-12-15 | 2026-12-15 |
| 12th_ntrca_job_solution_school_2.pdf<br>12th-NTRCA-Question-School-2-bdcz.pdf | `03d350dea83069fb` `005295870acde6f7` | 24 + 7 | 12th NTRCA, school-2 (2015) | `ntrca_12th_school2.csv` | 99 | 1 | 13 | imported 2026-12-15 | 2026-12-15 |
| 12th_ntrca_job_solution_college.pdf | `5248b0b6f27d3057` | 23 | 12th NTRCA, college (2015) | `ntrca_12th_college.csv` | 94 | 6 | 11 | imported 2026-12-15 | 2026-12-15 |
| 13th-NTRCA-Question-school-_2-bdcz.pdf | `f11ea646a7f9637a` | 8 | 13th NTRCA, school (2016); file name says _2 but it is phase 1 | `ntrca_13th_school.csv` | 97 | 3 | 11 | imported 2026-12-15 | 2026-12-15 |
| 13th-NTRCA-Question-school-2-bdcz.pdf | `e098d86535a05ada` | 8 | 13th NTRCA, school-2 (2016) | `ntrca_13th_school2.csv` | 98 | 2 | 12 | imported 2026-12-15 | 2026-12-15 |
| 14th_ntrca_school_question_solution_pdf.pdf<br>14th-NTRCA-Question-school-bdcz.pdf | `22ac6027eab5e8bd` `ae65cab41bbec9ec` | 15 + 7 | 14th NTRCA, school (2017) | `ntrca_14th_school.csv` | 99 | 1 | 13 | imported 2026-12-15 | 2026-12-15 |
| 14th_ntrca_school_2_question_solution_pdf.pdf<br>14th-NTRCA-Question-school-2-bdcz.pdf | `a8e7fbb2aa8b05b9` `4bfe24371a50e670` | 15 + 7 | 14th NTRCA, school-2 (2017) | `ntrca_14th_school2.csv` | 97 | 3 | 10 | imported 2026-12-15 | 2026-12-15 |
| 14th-NTRCA-College-Question-Solution-PDF.pdf | `b4a4fd7c2c47bd42` | 16 | 14th NTRCA, college (2017) | `ntrca_14th_college.csv` | 98 | 2 | 7 | imported 2026-12-15 | 2026-12-15 |
| 15th-NTRCA-Question-School-Level-bdcz.pdf | `060f6c40825b4fd8` | 6 | 15th NTRCA, school, set 3 (19 Apr 2019) | `ntrca_15th_school.csv` | 97 | 3 | 11 | imported 2026-12-15 | 2026-12-15 |
| 15th-NTRCA-Question-Solution-School-Level-2-PDF.pdf | `fe49c57372fb73fd` | 16 | 15th NTRCA, school-2 (2019); a different paper from the bdcz school scan | `ntrca_15th_school2.csv` | 98 | 2 | 12 | imported 2026-12-15 | 2026-12-15 |
| 15th-NTRCA-College-Question-Solution-PDF.pdf<br>15th-NTRCA-Question-College-Level-bdcz.pdf | `a366ceeca3bf21cd` `203c12f484f4a795` | 17 + 6 | 15th NTRCA, college (19 Apr 2019) | `ntrca_15th_college.csv` | 100 | 0 | 8 | imported 2026-12-15 | 2026-12-15 |
| 16th-NTRCA-School-Phase-2-Question-Solution.pdf | `0a3e3c3a97c976f4` | 16 | 16th NTRCA, school phase 2 (2019) | `ntrca_16th_school2.csv` | 100 | 0 | 10 | imported 2026-12-15 | 2026-12-15 |
| primary_exam_question_solution_2024_pdf_download_1st_phase.pdf | `1209cf4270077929` | 11 | Primary Asst. Teacher 2024, phase 1 (8 Dec 2023, 75 Q) | `primary_2024_phase1.csv` | 74 | 1 | 11 | imported 2026-12-15 | 2026-12-15 |
| primary_exam_question_solution_2024_pdf_download_2nd_phase.pdf | `602580e9cb3a66b0` | 11 | Primary Asst. Teacher 2024, phase 2 (2 Feb 2024, 75 Q) | `primary_2024_phase2.csv` | 74 | 1 | 9 | imported 2026-12-15 | 2026-12-15 |
| primary_exam_question_solution_2024_pdf_download_3rd_phase.pdf | `995b7dc93b54916b` | 11 | Primary Asst. Teacher 2024, phase 3 (30 Mar 2024, 75 Q) | `primary_2024_phase3.csv` | 75 | 0 | 9 | imported 2026-12-15 | 2026-12-15 |
| 33th-BCS-Q.Bank-Admissionwar.pdf | `24a69b13c6b11140` | 12 | 33rd BCS prelim (2012); partial: Q1–89 of 200 from a question bank | `bcs_33rd.csv` | 89 | 0 | 15 | imported 2026-12-15 | 2026-12-15 |

## PDFs with no MCQs (moved to `done/`, nothing to extract)
| PDF | Fingerprint (sha256, first 16) | Why |
|---|---|---|
| 1st-ntrca-question-bdcz.pdf | `3aef85381ab42622` | 1st NTRCA (2005) was a written exam |
| 2nd-ntrca-question-bdcz.pdf | `1f9e6e7f682171a1` | 2nd NTRCA (2006) was a written exam |
| 3rd-ntrca-question-bdcz.pdf | `1c110e9df25c69ef` | 3rd NTRCA (2007) was a written exam |
| 4th-ntrca-question-bdcz.pdf | `88d301590a1edeb5` | 4th NTRCA (2008) was a written exam |
| 5th-ntrca-question-bdcz.pdf | `9dbce34f8f339342` | 5th NTRCA (2009) was a written exam |

## Duplicates and repeats (checked 2026-12-15)
- Where two PDFs are the same paper (rounds 10, 12, 14 school; 15 college), one file was made from the
  LiveMCQ copy and the bdcircularzone scan was used to cross-check wording and keys. Both PDFs are listed
  on that row.
- The 15th school bdcz scan (set 3) and the LiveMCQ "school level 2" PDF are two different papers.
- A question asked in more than one paper is written with identical text and options in every file, so
  the importer stores it once and adds each exam as "asked again". Exception: 'পেয়ারা' কোন ভাষা থেকে
  আগত শব্দ? was already imported twice (16th and 18th, different options); retire one in /admin.
- Incomplete PDFs: 6th (page with Q30–41 missing), 7th (stops at Q79), 33rd BCS (Q1–89 only). A complete
  copy of these papers could fill the gaps later.
