# shothik. question format

Use this format every time you send questions. One question per line, CSV (UTF-8).
**No explanation column**: Claude writes every explanation.

## Header line (always the first line, copy exactly)

```
subject,topic,lang,source,year,question,a,b,c,d,answer,difficulty,note
```

**Topic names (use exactly):** [`TOPICS.md`](TOPICS.md). **Targets and writing rules:** [`QUESTION_PLAN.md`](QUESTION_PLAN.md).

## Columns

| Column | Required | Allowed values / what to write |
|---|---|---|
| subject | yes | Bangla, English, Math, GK, Science, ICT, Mental Ability, Geography, Ethics |
| topic | yes | Exact name from [`TOPICS.md`](TOPICS.md), e.g. National Symbols & Firsts, Profit & Loss, Synonym. Any other name is an error (see "Topics and subtopics" below) |
| subtopic | no | A narrower heading inside the topic, e.g. topic `Liberation War 1971`, subtopic `Sector Commanders`. Can be left out entirely |
| lang | yes | `bn` (Bangla) or `en` (English) |
| source | yes | BCS Prelim, Bank Officer (Sonali), Primary Asst. Teacher, NTRCA, Model test |
| year | past papers | Exam number or year: `44th`, `2023`. Leave blank for model tests |
| question | yes | The question text, copied exactly |
| a, b, c, d | yes | The four options, without "ক)" / "A)" in front |
| answer | yes | `A`, `B`, `C` or `D` (ক=A, খ=B, গ=C, ঘ=D) |
| difficulty | to publish | `1` easy, `2` medium, `3` hard. Blank if unsure: the question then goes to the review queue, because a question can't be published without a difficulty |
| note | no | Anything for Claude: "key may be wrong", "verify" |
| image | no | Picture for the question: a file name, e.g. `q07.png`. Can be left out entirely (see "Images" below) |

## Rules

1. If a field contains a comma `,` put the whole field in double quotes: `"Dhaka, Bangladesh"`.
2. If a field contains a double quote `"`, write it twice inside quotes: `"Meaning of ""Candid"""`.
3. Leave optional fields empty, but keep the commas: `...,A,,` means no difficulty and no note.
4. Bangla must be Unicode (Avro / Google input), not Bijoy/SutonnyMJ.
5. Math: write it plainly, e.g. `3/4`, `x^2`, `√2`.

## Example (copy-paste ready)

```
subject,topic,lang,source,year,question,a,b,c,d,answer,difficulty,note
GK,National Symbols & Firsts,bn,BCS Prelim,44th,বাংলাদেশের জাতীয় ফুল কোনটি?,শাপলা,গোলাপ,শিমুল,পদ্ম,A,1,
Math,Profit & Loss,en,Bank Officer (Sonali),2023,"A shopkeeper buys an item for ৳800 and sells it for ৳920. What is the profit percentage?",12%,15%,18%,20%,B,2,
English,Synonym,en,BCS Prelim,43rd,"Choose the word closest in meaning to ""Candid"".",Frank,Secretive,Cautious,Rude,A,,
Bangla,Rabindranath Tagore,bn,Primary Asst. Teacher,2022,‘গীতাঞ্জলি’ কাব্যগ্রন্থের রচয়িতা কে?,কাজী নজরুল ইসলাম,রবীন্দ্রনাথ ঠাকুর,জীবনানন্দ দাশ,মাইকেল মধুসূদন দত্ত,B,,
Math,Percentage,en,Model test,,"If 15% of a number is 45, what is the number?",250,300,350,675,B,1,
```

## Topics and subtopics

- `topic` must be a topic of that subject in [`TOPICS.md`](TOPICS.md) or one already in the admin catalog. Spelling and capitals are matched loosely; anything else is an error in the import preview, with a "did you mean …?" hint. To really add a new topic, tick **Create new topics** on the admin import page (`web import -create-topics` on the command line).
- `subtopic` is optional. Add it as an extra column anywhere in the header (columns are read by name), e.g. `subject,topic,subtopic,lang,source,...`. Leave it empty for questions without one.
- A new subtopic is created under its topic on first use. Its name can't be a topic name, and the same subtopic can't sit under two topics of a subject.
- Coverage counts a subtopic's questions under its topic. An export (`web export`) writes `topic` = the topic and `subtopic` = the subtopic, so it imports back unchanged.

## Images

Use images for geometry figures, mental-ability patterns, maps, tables, and so on.

**1. Put the batch in its own folder**, with the images next to the CSV:

```
content/bcs_44th/
├── questions.csv
└── images/
    ├── q07.png        ← picture for the question
    ├── q12_a.png      ← picture for option A of another question
    ├── q12_b.png
    ├── q12_c.png
    └── q12_d.png
```

**2. Question image:** add an `image` column at the end of the header and write the file name.
**3. Option image:** in that option's cell (a, b, c or d) write `img:` + the file name instead of text.

```
subject,topic,lang,source,year,question,a,b,c,d,answer,difficulty,note,image
Math,Triangles,bn,BCS Prelim,44th,চিত্রে ABC ত্রিভুজের ∠C এর মান কত?,30°,45°,60°,90°,C,2,,q07.png
Mental Ability,Figure Series & Patterns,en,BCS Prelim,44th,Which figure comes next in the series?,img:q12_a.png,img:q12_b.png,img:q12_c.png,img:q12_d.png,B,3,,q12.png
GK,National Symbols & Firsts,bn,BCS Prelim,44th,বাংলাদেশের জাতীয় ফুল কোনটি?,শাপলা,গোলাপ,শিমুল,পদ্ম,A,1,,
```

Image rules:
- Formats: PNG, JPG or WebP. They're converted to WebP on upload, so file size doesn't matter much, but crop tightly.
- File names: lowercase English letters, digits, `_` and `-` only. No spaces, no Bangla.
- Questions without a picture leave `image` empty, but keep the comma.
- Files without images can still use the 13-column header. The `image` column is optional, because columns are read by name, not position (the same goes for `subtopic` and `explanation`).
- Prefer real text over images whenever possible: text is searchable, loads faster and works with screen readers. Use an image only when the question really needs a figure.
- Math that is only a formula (fractions, powers, roots) is not an image. Write it as text: `3/4`, `x^2`, `√2`.
- AI-generated questions: leave out the image column (AI tools can't produce reliable figures).

## Prompt for any AI model (copy everything inside the box, fill the [brackets])

```
Generate [NUMBER] multiple-choice questions for Bangladesh government job exam preparation.

Subject: [SUBJECT, e.g. GK]
Topic: [TOPIC, exact name from TOPICS.md, e.g. Liberation War 1971]
Language: [bn or en]
Difficulty: [1 = easy, 2 = medium, 3 = hard, or "mixed"]
Exam style: [e.g. BCS Prelim]

OUTPUT FORMAT, follow exactly:
- Output ONLY raw CSV text inside one code block. No introduction, no numbering, no explanation, no text after the block.
- Encoding: UTF-8. Bangla must be Unicode, not Bijoy.
- The first line must be exactly this header:
subject,topic,lang,source,year,question,a,b,c,d,answer,difficulty,note
- Then one question per line, 13 fields per line, separated by commas.
- subject, topic, lang: use the values given above on every line.
- source: write exactly "Model test". year: leave empty. Never claim a question is from a real past paper.
- question: the question text only, with no number in front.
- a, b, c, d: exactly four options, with no "A)", "ক)" or similar prefix.
- answer: a single capital letter, A, B, C or D, for the correct option.
- difficulty: 1, 2 or 3.
- note: leave empty, unless you are not fully sure about the answer; then write "verify".
- Do NOT include any explanation.
- If a field contains a comma, wrap the whole field in double quotes. If it contains a double quote, write it as two double quotes ("").
- Exactly one option must be correct. Do not use "All of the above" or "None of the above".
- Every fact and answer must be accurate. Do not repeat questions.

Example of correct output:
subject,topic,lang,source,year,question,a,b,c,d,answer,difficulty,note
GK,National Symbols & Firsts,bn,Model test,,বাংলাদেশের জাতীয় ফুল কোনটি?,শাপলা,গোলাপ,শিমুল,পদ্ম,A,1,
Math,Percentage,en,Model test,,"If 15% of a number is 45, what is the number?",250,300,350,675,B,1,
```

Save the AI's output as a `.csv` file. For real past-paper questions, don't use AI generation. Copy them from the paper and set `source` and `year` to the real exam.

## Where to put files

Save each batch in `content/` as `<source>_<year>.csv`, e.g. `content/bcs_44th.csv`, then tell Claude to process it.
