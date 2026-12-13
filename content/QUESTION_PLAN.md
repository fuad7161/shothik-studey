# shothik. question bank plan

**Goal: 50,000 questions** for the general part of every govt job exam (BCS, bank, Primary, NTRCA, other 9th–20th grade posts).
Full coverage of every topic is **64,960** (see [`TOPICS.md`](TOPICS.md)). Format for sending questions: [`QUESTION_FORMAT.md`](QUESTION_FORMAT.md).

The `subject` and `topic` columns in every CSV **must use the names in `TOPICS.md` exactly**.
The importer creates a new topic for any name it doesn't know, so `Profit and Loss` and `Profit & Loss`
would become two topics and split a student's analytics.

## Summary

| # | Section | Subjects (CSV `subject`) | High | Full coverage | BCS Prelim marks* |
|---|---|---|---|---|---|
| 1 | Bangla | Bangla | 6,850 | 10,510 | 30 |
| 2 | English | English | 8,150 | 11,030 | 30 |
| 3 | General Knowledge | GK (Bangladesh, International, Economy & Banking) | 11,000 | 16,150 | 25 + 25 |
| 4 | Math & Reasoning | Math + Mental Ability | 7,250 | 11,760 | 20 + 15 |
| 5 | Science & Others | Science + ICT + Geography + Ethics | 11,000 | 15,510 | 15 + 15 + 10 + 15 |
| | **Total** | | **44,250** | **64,960** | 200 |

\* 50th BCS circular (Nov 2025). The patterns of all 12 exams (BPSC, banks, teaching, police & uniformed, ministries & state bodies) are in [`exams.json`](exams.json), and each topic's importance per exam is in `topics.csv`. Students see both on the Syllabus page (`/syllabus`).

Priority levels (High / Medium / Low) are defined in `TOPICS.md`. Students' topic selection shows High and Medium
topics first, and Low topics only under "All topics".

### Milestones (fill evenly, never one topic at a time)
| Stage | Total | Rule |
|---|---|---|
| Launch | 5,000 | ≥ 25 in every High topic |
| Stage 2 | 20,000 | ≥ 40% of every High topic, ≥ 25 in every Medium topic |
| Stage 3 | 50,000 | All High topics at target, Medium topics ≥ 60% |
| Stage 4 | 64,960 | Every topic at target (includes Low) |

Add all real past-paper questions first (BCS, Bank, Primary, NTRCA). They are the most valuable and count toward the topic targets.

---

## Topic list

The full list of **301 topics** (with priority, question count, which exams ask it and what it covers)
is in [`TOPICS.md`](TOPICS.md), built from [`topics.csv`](topics.csv). Topic names there are the exact
names to use in the CSV `topic` column. Edit `topics.csv`, then run `python3 scripts/topics_md.py`.

---

## Question structure for evaluating students

Student analytics (topic accuracy, weak topics, readiness, predicted score) are only as good as the tags on each question.
Every question must follow these rules.

### Required tags
| Field | Rule | Used for |
|---|---|---|
| `subject` + `topic` | Exactly one topic, from `TOPICS.md`, the **most specific** one that fits | Topic accuracy, weak topics, practice tests |
| `difficulty` | **Always fill it in** (1 easy, 2 medium, 3 hard), even though the CSV allows blank. The system replaces it with measured difficulty once ≥ 30 first attempts exist | Fair scoring, test balancing, readiness |
| `source` + `year` | Real exam + year for past papers. `Model test` for everything else | "Asked in 44th BCS" badge, past-paper replay, topic `exam_weight` |
| `lang` | The language the question is written in | Filtering |

### Mix inside each topic
- **Difficulty:** about **30% easy, 50% medium, 20% hard**. A topic with only easy questions makes every student look strong.
- **Question kind:** mix recall ("Who wrote…"), understanding ("Which is true about…") and application (calculations, sentence correction). Don't fill a topic with one kind.
- **Past papers:** tag every real past question so the bank can show how often a topic is asked.

### Writing rules (so a wrong answer means a gap in knowledge, not a badly written question)
1. **One fact or skill per question.** If a question tests two topics, it can't tell which one the student is weak in.
2. **The stem must stand on its own.** It must be answerable without seeing the options. No "Which of the following is true?" with nothing else.
3. **Exactly one correct option.** No "All of the above" or "None of the above". No "both A and B".
4. **Plausible wrong options** that are similar in length and style to the correct one. Weak distractors make questions too easy and the measurements meaningless.
5. **Avoid negative stems** ("which is NOT…"). If one is needed, write NOT in capitals.
6. **No time-bound facts without a date** ("current Finance Minister" → "Finance Minister in 2025"). Current affairs questions get reviewed and retired after about 2 years.
7. **Every question gets an original explanation** (Claude writes them, never copied from guide books).
8. **Don't translate the same question into both languages** and count it twice. Translation is a separate version, not a new question.

### Why the per-topic numbers are this size
- A student needs about **20–30 answered questions in a topic** before their accuracy there is reliable.
- With ≥ 100 questions per High/Medium topic, a student can take 4+ topic tests without seeing repeats, and spaced repetition still has fresh questions to use. Low topics (80–150) are small because they are rarely asked.
- Larger topics (Liberation War 1971, Bangladesh Current Affairs, Synonym) appear more often in real papers and have more facts to cover.

## Progress tracker
Update after each import batch (or replace with the admin page, see TODO 1.10).

| Section | Target | Done |
|---|---|---|
| Bangla | 10,510 | 0 |
| English | 11,030 | 0 |
| GK | 16,150 | 0 |
| Math & Reasoning | 11,760 | 0 |
| Science & Others | 15,510 | 0 |
| **Total** | **64,960** | **0** |
