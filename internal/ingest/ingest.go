package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"shothik/internal/catalog"
	"shothik/internal/platform/db"
	"shothik/internal/question"
)

// Row outcomes.
const (
	StatusNew       = "new"       // becomes a new question
	StatusLinked    = "linked"    // same question already exists: this exam+year is added to it ("asked again")
	StatusDuplicate = "duplicate" // same question and same source already exist: nothing to do
	StatusError     = "error"     // row can't be imported; fix the file
)

// Result is the outcome of one row, shown in the preview and kept in imports.report.
type Result struct {
	Line       int      `json:"line"`
	Status     string   `json:"status"`
	QuestionID int64    `json:"question_id,omitempty"` // existing (linked/duplicate) or created (after commit)
	Stem       string   `json:"stem"`
	Subject    string   `json:"subject"`
	Topic      string   `json:"topic"`
	Subtopic   string   `json:"subtopic,omitempty"`
	Lang       string   `json:"lang"`
	Options    []string `json:"options,omitempty"`
	Answer     int      `json:"answer"`
	Source     string   `json:"source"`
	NewTopic   bool     `json:"new_topic,omitempty"`
	NewSub     bool     `json:"new_subtopic,omitempty"`
	ToReview   bool     `json:"to_review,omitempty"`
	HasExpl    bool     `json:"has_expl,omitempty"`
	Errors     []string `json:"errors,omitempty"`
	Warnings   []string `json:"warnings,omitempty"`
	linkTo     int      // index of an earlier row in the same file holding the same question, or -1
}

// Import is a stored batch.
type Import struct {
	ID           int64
	Filename     string
	Format       string
	Status       string
	Publish      bool
	CreateTopics bool
	Total        int
	Inserted     int
	Linked       int
	Skipped      int
	Failed       int
	Results      []Result
	By           string
	CreatedAt    time.Time
	CommittedAt  *time.Time
}

// Counts summarises Results by outcome.
func (im *Import) Counts() map[string]int {
	c := map[string]int{}
	for _, r := range im.Results {
		c[r.Status]++
		if r.Status != StatusError && (r.NewTopic || r.NewSub) {
			c["new_topic"]++
		}
		if r.Status == StatusNew && !r.HasExpl {
			c["no_expl"]++
		}
		if r.Status == StatusNew && r.ToReview {
			c["to_review"]++
		}
	}
	return c
}

// NewTopics lists the "Subject → Topic" (and "Subject → Topic → Subtopic")
// names that the import will create.
func (im *Import) NewTopics() []string {
	var out []string
	add := func(k string) {
		if !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	for _, r := range im.Results {
		if r.Status == StatusError {
			continue
		}
		if r.NewTopic {
			add(r.Subject + " → " + r.Topic)
		}
		if r.NewSub {
			add(r.Subject + " → " + r.Topic + " → " + r.Subtopic)
		}
	}
	return out
}

// Options are the choices made when an import is started. They are stored
// with it, so Commit applies the same rules as the preview.
type Options struct {
	Publish      bool // publish clean rows; otherwise everything goes to review
	CreateTopics bool // allow topics that are neither in the catalog nor in topics.csv
}

type Service struct{ DB *pgxpool.Pool }

// MaxBytes is the largest file accepted (about 20k questions).
const MaxBytes = 8 << 20

// Preview parses and validates a file without creating questions, stores it as
// an import in "preview" state and returns its id.
func (s *Service) Preview(ctx context.Context, filename, format string, raw []byte, opt Options, userID int64) (int64, error) {
	if len(raw) > MaxBytes {
		return 0, fmt.Errorf("file is larger than %d MB: split it into smaller files", MaxBytes>>20)
	}
	rows, format, err := Parse(format, raw)
	if err != nil {
		return 0, err
	}
	results, err := s.check(ctx, s.DB, rows, opt)
	if err != nil {
		return 0, err
	}
	rep, _ := json.Marshal(results)
	var id int64
	failed := 0
	for _, r := range results {
		if r.Status == StatusError {
			failed++
		}
	}
	err = s.DB.QueryRow(ctx, `
		INSERT INTO imports (filename, format, raw, publish, create_topics, total_rows, failed, report, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, nullif($9, 0)) RETURNING id`,
		filename, format, string(raw), opt.Publish, opt.CreateTopics, len(rows), failed, rep, userID).Scan(&id)
	return id, err
}

// Commit imports every valid row of a previewed batch in one transaction.
func (s *Service) Commit(ctx context.Context, importID, userID int64) (*Import, error) {
	err := db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		var raw, format, status string
		var opt Options
		if err := tx.QueryRow(ctx, `SELECT raw, format, status, publish, create_topics FROM imports WHERE id = $1 FOR UPDATE`, importID).
			Scan(&raw, &format, &status, &opt.Publish, &opt.CreateTopics); err != nil {
			return err
		}
		if status != "preview" {
			return fmt.Errorf("this import is already %s", status)
		}
		rows, _, err := Parse(format, []byte(raw))
		if err != nil {
			return err
		}
		// Re-check against the database as it is now: questions may have been
		// added since the preview.
		results, err := s.check(ctx, tx, rows, opt)
		if err != nil {
			return err
		}
		subjects, err := catalog.SubjectIDsByName(ctx, tx)
		if err != nil {
			return err
		}
		// Writes are queued and sent in two round trips: new questions first
		// (their ids are needed by rows that repeat them), then the extra
		// sources of repeated questions. Topics are looked up once each.
		var inserted, linked, skipped, failed int
		// every topic the new rows need, found or created in one go, then
		// their sub-topics under them
		var topicSubjects []int64
		var topicNames []string
		topicAt := make([]int, len(results)) // row → index into the topic lists
		for i, res := range results {
			if res.Status == StatusNew {
				topicAt[i] = len(topicNames)
				topicSubjects = append(topicSubjects, subjects[strings.ToLower(res.Subject)])
				topicNames = append(topicNames, res.Topic)
			}
		}
		topicIDs, err := catalog.EnsureTopics(ctx, tx, topicSubjects, topicNames)
		if err != nil {
			return fmt.Errorf("topics: %w", err)
		}
		var subSubjects, subParents []int64
		var subNames []string
		subAt := map[int]int{} // row → index into the sub-topic lists
		for i, res := range results {
			if res.Status == StatusNew && res.Subtopic != "" {
				subAt[i] = len(subNames)
				subSubjects = append(subSubjects, topicSubjects[topicAt[i]])
				subParents = append(subParents, topicIDs[topicAt[i]])
				subNames = append(subNames, res.Subtopic)
			}
		}
		subIDs, err := catalog.EnsureSubtopics(ctx, tx, subSubjects, subParents, subNames)
		if err != nil {
			return fmt.Errorf("sub-topics: %w", err)
		}
		create := question.NewCreator(tx)
		type pendingLink struct {
			res *Result
			src question.Source
		}
		var links []pendingLink
		for i := range results {
			res := &results[i]
			row := rows[i]
			switch res.Status {
			case StatusError:
				failed++
				continue
			case StatusDuplicate:
				skipped++
				continue
			}
			src := question.Source{Exam: question.Clean(row.Source), Year: question.Clean(row.Year)}
			if res.Status == StatusLinked {
				links = append(links, pendingLink{res, src})
				continue
			}
			topicID := topicIDs[topicAt[i]]
			if k, ok := subAt[i]; ok {
				topicID = subIDs[k]
			}
			st := "review"
			if opt.Publish && !res.ToReview {
				st = "published"
			}
			in := buildInput(row, res)
			in.TopicID, in.Status, in.UserID, in.ImportID = topicID, st, userID, &importID
			in.Sources = []question.Source{src}
			if errs := in.Validate(); len(errs) > 0 {
				return fmt.Errorf("line %d: %s", row.Line, strings.Join(errs, "; "))
			}
			create.Create(in, &res.QuestionID)
			inserted++
		}
		if err := create.Flush(ctx); err != nil {
			return fmt.Errorf("saving new questions: %w", err)
		}
		for _, l := range links {
			res := l.res
			if res.linkTo >= 0 {
				res.QuestionID = results[res.linkTo].QuestionID // created or found earlier in this commit
			}
			if res.QuestionID == 0 {
				failed++
				res.Status = StatusError
				res.Errors = append(res.Errors, "the row it repeats was not imported")
				continue
			}
			create.AddSource(res.QuestionID, l.src)
			linked++
		}
		if err := create.Flush(ctx); err != nil {
			return fmt.Errorf("saving sources: %w", err)
		}
		rep, _ := json.Marshal(results)
		_, err = tx.Exec(ctx, `
			UPDATE imports SET status = 'committed', committed_at = now(), total_rows = $2,
			       inserted = $3, linked = $4, skipped = $5, failed = $6, report = $7
			WHERE id = $1`, importID, len(rows), inserted, linked, skipped, failed, rep)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, importID)
}

// Discard marks a preview as abandoned.
func (s *Service) Discard(ctx context.Context, importID int64) error {
	_, err := s.DB.Exec(ctx, `UPDATE imports SET status = 'discarded', raw = '' WHERE id = $1 AND status = 'preview'`, importID)
	return err
}

func (s *Service) Get(ctx context.Context, id int64) (*Import, error) {
	var im Import
	var rep []byte
	err := s.DB.QueryRow(ctx, `
		SELECT i.id, i.filename, i.format, i.status, i.publish, i.create_topics, i.total_rows, i.inserted, i.linked, i.skipped, i.failed,
		       i.report, coalesce(u.name, u.email, ''), i.created_at, i.committed_at
		FROM imports i LEFT JOIN users u ON u.id = i.created_by WHERE i.id = $1`, id).Scan(
		&im.ID, &im.Filename, &im.Format, &im.Status, &im.Publish, &im.CreateTopics, &im.Total, &im.Inserted, &im.Linked,
		&im.Skipped, &im.Failed, &rep, &im.By, &im.CreatedAt, &im.CommittedAt)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(rep, &im.Results)
	return &im, nil
}

// Recent lists the latest imports (without per-row results).
func (s *Service) Recent(ctx context.Context, limit int) ([]Import, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT i.id, i.filename, i.format, i.status, i.publish, i.total_rows, i.inserted, i.linked, i.skipped, i.failed,
		       coalesce(u.name, u.email, ''), i.created_at, i.committed_at
		FROM imports i LEFT JOIN users u ON u.id = i.created_by
		ORDER BY i.id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Import, error) {
		var im Import
		err := r.Scan(&im.ID, &im.Filename, &im.Format, &im.Status, &im.Publish, &im.Total, &im.Inserted,
			&im.Linked, &im.Skipped, &im.Failed, &im.By, &im.CreatedAt, &im.CommittedAt)
		return im, err
	})
}

// check validates rows and predicts what committing them would do. It never writes.
func (s *Service) check(ctx context.Context, q db.DBTX, rows []Row, opt Options) ([]Result, error) {
	subjects, err := catalog.SubjectIDsByName(ctx, q)
	if err != nil {
		return nil, err
	}
	subjectNames, err := catalog.Subjects(ctx, q)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, s := range subjectNames {
		names = append(names, s.Name)
	}
	topics, err := loadTopics(ctx, q)
	if err != nil {
		return nil, err
	}

	// Look up every possible duplicate in the bank at once (two queries for the
	// whole file, not two per row: the database is a long round trip away).
	valid := make([]Result, len(rows))
	var stems []string
	for i, row := range rows {
		valid[i] = validateRow(row, subjects, names)
		if valid[i].Status != StatusError {
			stems = append(stems, valid[i].Stem)
		}
	}
	dups, err := question.FindDuplicates(ctx, q, stems)
	if err != nil {
		return nil, err
	}
	var dupIDs []int64
	for _, r := range valid {
		if r.Status != StatusError {
			if id := dups.Find(r.Stem, r.Options); id > 0 {
				dupIDs = append(dupIDs, id)
			}
		}
	}
	sources, err := question.SourcesOf(ctx, q, dupIDs)
	if err != nil {
		return nil, err
	}

	seenQ := map[string]int{}   // question key → index of its first row in this file
	seenSrc := map[string]int{} // question key + source → line, to spot exact repeats in the file
	results := make([]Result, len(rows))
	for i, row := range rows {
		res := valid[i]
		res.linkTo = -1
		if res.Status != StatusError {
			qkey := question.DuplicateKey(res.Stem, res.Options)
			skey := qkey + "\x02" + strings.ToLower(res.Source)
			if line, ok := seenSrc[skey]; ok {
				res.Status = StatusDuplicate
				res.Warnings = append(res.Warnings, fmt.Sprintf("same question and source as line %d in this file", line))
			} else if first, ok := seenQ[qkey]; ok {
				seenSrc[skey] = row.Line
				res.Status = StatusLinked
				res.linkTo = first
				res.QuestionID = results[first].QuestionID
				res.Warnings = append(res.Warnings, fmt.Sprintf("same question as line %d: this source will be added to it (asked again)", results[first].Line))
			} else {
				seenSrc[skey] = row.Line
				seenQ[qkey] = i
				if id := dups.Find(res.Stem, res.Options); id > 0 {
					res.QuestionID = id
					if sources.Has(id, question.Source{Exam: question.Clean(row.Source), Year: question.Clean(row.Year)}) {
						res.Status = StatusDuplicate
						res.Warnings = append(res.Warnings, fmt.Sprintf("already in the bank as #%d with the same source", id))
					} else {
						res.Status = StatusLinked
						res.Warnings = append(res.Warnings, fmt.Sprintf("already in the bank as #%d: this source will be added to it (asked again)", id))
					}
				}
			}
		}
		if res.Status == StatusNew { // linked/duplicate rows don't use the topic
			topics.resolve(&res, subjects[strings.ToLower(res.Subject)], opt.CreateTopics)
			if len(res.Errors) > 0 {
				res.Status = StatusError
			} else if strings.TrimSpace(row.Difficulty) == "" {
				res.ToReview = true
				if opt.Publish {
					res.Warnings = append(res.Warnings, "no difficulty → goes to the review queue (set one before publishing)")
				}
			}
		}
		results[i] = res
	}
	return results, nil
}

func validateRow(row Row, subjects map[string]int64, subjectNames []string) Result {
	res := Result{Line: row.Line, Status: StatusNew}
	fail := func(f string, a ...any) { res.Errors = append(res.Errors, fmt.Sprintf(f, a...)) }
	warn := func(f string, a ...any) { res.Warnings = append(res.Warnings, fmt.Sprintf(f, a...)) }

	res.Subject = question.Clean(row.Subject)
	res.Topic = strings.Join(strings.Fields(row.Topic), " ")
	res.Subtopic = strings.Join(strings.Fields(row.Subtopic), " ")
	res.Stem = question.Clean(row.Question)
	res.Source = question.Clean(row.Source)
	if y := question.Clean(row.Year); y != "" {
		res.Source += " · " + y
	}
	res.HasExpl = question.Clean(row.Explanation) != ""

	if res.Subject == "" {
		fail("subject is empty")
	} else if _, ok := subjects[strings.ToLower(res.Subject)]; !ok {
		fail("unknown subject %q (use one of: %s, or add it under Catalog)", res.Subject, strings.Join(subjectNames, ", "))
	} else {
		for _, n := range subjectNames { // use the catalog's spelling
			if strings.EqualFold(n, res.Subject) {
				res.Subject = n
			}
		}
	}
	if res.Topic == "" {
		fail("topic is empty")
	}
	if question.Clean(row.Source) == "" {
		fail("source is empty (e.g. BCS Prelim, Model test)")
	}
	if res.Stem == "" {
		fail("question is empty")
	}

	switch l := strings.ToLower(question.Clean(row.Lang)); l {
	case "bn", "bangla", "bengali", "বাংলা":
		res.Lang = "bn"
	case "en", "english", "ইংরেজি":
		res.Lang = "en"
	case "":
		res.Lang = "en"
		if question.HasBangla(res.Stem) {
			res.Lang = "bn"
		}
		warn("lang is empty: guessed %s from the text", res.Lang)
	default:
		fail("lang must be bn or en, not %q", row.Lang)
	}

	res.Options = []string{question.Clean(row.A), question.Clean(row.B), question.Clean(row.C), question.Clean(row.D)}
	for i, o := range res.Options {
		if strings.HasPrefix(strings.ToLower(o), "img:") {
			fail("option %s is a picture: option images aren't supported yet", question.Letter("en", i))
		}
	}

	res.Answer = parseAnswer(row.Answer, res.Options)
	if res.Answer < 0 {
		fail("answer must be A, B, C or D (or ক, খ, গ, ঘ), not %q", row.Answer)
	} else if a := strings.TrimSpace(row.Answer); len([]rune(a)) > 1 && !isNumber(a) {
		warn("answer given as option text: matched option %s", question.Letter("en", res.Answer))
	}

	if _, ok := parseDifficulty(row.Difficulty); !ok {
		fail("difficulty must be 1, 2, 3 or empty, not %q", row.Difficulty)
	}

	if question.Clean(row.Note) != "" {
		res.ToReview = true
		warn("note: %s → goes to the review queue", question.Clean(row.Note))
	}
	if question.Clean(row.Image) != "" {
		res.ToReview = true
		warn("image %q: pictures aren't supported yet, so it's imported without it and sent to review", question.Clean(row.Image))
	}

	if len(res.Errors) == 0 {
		in := buildInput(row, &res)
		in.TopicID, in.Status = 1, "draft" // placeholders; only the content rules matter here
		res.Errors = append(res.Errors, in.Validate()...)
	}
	if len(res.Errors) > 0 {
		res.Status = StatusError
	}
	return res
}

func buildInput(row Row, res *Result) question.Input {
	d, _ := parseDifficulty(row.Difficulty)
	note := question.Clean(row.Note)
	if img := question.Clean(row.Image); img != "" {
		note = strings.TrimSpace(note + " [missing image: " + img + "]")
	}
	if d == 0 && !strings.Contains(note, question.NoDifficultyNote) {
		note = strings.TrimSpace(note + " " + question.NoDifficultyNote)
	}
	return question.Input{
		Lang:        res.Lang,
		Stem:        res.Stem,
		Options:     slices.Clone(res.Options),
		Correct:     res.Answer,
		Explanation: question.Clean(row.Explanation),
		Difficulty:  d,
		ReviewNote:  note,
	}
}

func parseAnswer(a string, options []string) int {
	a = strings.TrimSpace(question.Clean(a))
	a = strings.TrimSuffix(strings.TrimPrefix(a, "("), ")")
	switch strings.ToUpper(a) {
	case "A", "ক", "1":
		return 0
	case "B", "খ", "2":
		return 1
	case "C", "গ", "3":
		return 2
	case "D", "ঘ", "4":
		return 3
	}
	if a != "" {
		k := question.SearchKey(a)
		for i, o := range options {
			if question.SearchKey(o) == k {
				return i
			}
		}
	}
	return -1
}

func parseDifficulty(s string) (int, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "":
		return 0, true
	case "1", "easy", "সহজ":
		return 1, true
	case "2", "medium", "মাঝারি":
		return 2, true
	case "3", "hard", "কঠিন":
		return 3, true
	}
	return 0, false
}

func isNumber(s string) bool { _, err := strconv.Atoi(s); return err == nil }
