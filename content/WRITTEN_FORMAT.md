# shothik. written-exam question format

Written questions live in the **Written** section (`/written`). Students answer, typed or on paper, then
open the **model answer**, tick the **key points** they covered, and mark themselves. Nothing is graded
automatically: written answers can't be scored by a computer, and paid AI grading is not in the budget.

**You send the questions only** (a photo, a PDF, or the CSV below without `answer` and `points`).
**Claude writes every model answer and key-point list**, in the question's language, like the MCQ explanations.

## Two ways in

1. **With a past paper** (preferred): Claude adds a `WRITTEN` list to `scripts/sources/<name>.py`
   (next to or instead of the MCQ `ROWS`). Then, as usual:
   `make questions` → `content/questions/pending/<name>_written.csv` → `make import-questions`.
2. **A single CSV**: `make import-written FILE=path/to/written.csv` (add `-dry-run` through
   `go run ./cmd/web import-written -dry-run …` to only check it).

Either way it is all or nothing: one row with a problem and nothing is saved. Rows with a `note` go to
**Admin › Written** in review instead of going live.

## CSV header (first line, exactly)

```
subject,topic,lang,source,year,kind,marks,word_limit,question,answer,points,note
```

| Column | Required | What to write |
|---|---|---|
| subject | yes | Bangla, English, Math, GK, Science, ICT, CSE, Mental Ability, Geography, Ethics |
| topic | yes | Exact topic name from `TOPICS.md` / `topics.csv` (a new name creates a new topic) |
| lang | yes | `bn` or `en` |
| source | past papers | e.g. `Bank Assistant Programmer`, `Bank Officer (IT)`, `Assistant Programmer`, `BCS Written`. Empty = practice question |
| year | past papers | e.g. `2024`, `46th` |
| kind | yes | `focus` (focus writing), `essay`, `broad` (broad question), `short` (short question), `translation`, `letter` (letter, application, report), `math` (math problem), `code` (programming / CSE problem), `other` |
| marks | yes | Marks of the question, e.g. `10`, `2.5` |
| word_limit | no | e.g. `250` for "write in about 250 words" |
| question | yes | The question, exactly as printed (line breaks allowed inside quotes) |
| answer | yes | The model answer (written by Claude) |
| points | yes | The key points an examiner looks for, separated by `|` (written by Claude) |
| note | no | Anything to check before it goes live (sends the row to review) |

## Example

```
subject,topic,lang,source,year,kind,marks,word_limit,question,answer,points,note
CSE,Data Structures,en,Bank Assistant Programmer,2024,code,10,,"Write a function to reverse a singly linked list. What is its time complexity?","Walk the list once, turning each next pointer back... (full answer)","Three pointers: prev, current, next | Loop until current is NULL and return prev as the new head | O(n) time, O(1) extra space",
English,Focus Writing,en,,,focus,20,200,"Write a focus on: The role of ICT in Bangladesh's banking sector.","(model answer)","Clear opening that states the topic | Mobile financial services (bKash, Nagad) | Online and agent banking | Risks: cyber security | A conclusion",
```
