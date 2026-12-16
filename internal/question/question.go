package question

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"shothik/internal/platform/db"
)

const NumOptions = 4

var Statuses = []string{"draft", "review", "published", "retired"}

var ErrNotFound = errors.New("question not found")

// ErrNoDifficulty: a question can't be published until its difficulty is set.
var ErrNoDifficulty = errors.New("set a difficulty (easy, medium or hard) before publishing")

// NoDifficultyNote is the review note imports add to rows that would have
// been published but have no difficulty. It is dropped once one is set.
const NoDifficultyNote = "[set a difficulty before publishing]"

// CheckPublish is the publishing rule: published questions need a difficulty.
// Drafts and review items may leave it blank.
func CheckPublish(status string, difficulty int) error {
	if status == "published" && difficulty == 0 {
		return ErrNoDifficulty
	}
	return nil
}

type Source struct {
	Kind string // previous_year | model | practice
	Exam string
	Year string
}

func (s Source) Label() string {
	if s.Year != "" {
		return s.Exam + " · " + s.Year
	}
	return s.Exam
}

// KindFor guesses the source kind from the exam name and year.
func KindFor(exam, year string) string {
	e := strings.ToLower(exam)
	switch {
	case strings.Contains(e, "model"):
		return "model"
	case strings.Contains(e, "practice"):
		return "practice"
	case year != "":
		return "previous_year"
	}
	return "practice"
}

// Input is everything needed to create or edit a question.
type Input struct {
	TopicID     int64
	Lang        string
	Stem        string
	Options     []string // exactly NumOptions
	Correct     int      // 0-based index into Options
	Explanation string
	Difficulty  int // 0 = not set
	Status      string
	ReviewNote  string
	Sources     []Source
	ImportID    *int64
	UserID      int64
}

// Validate cleans the input and returns every problem found.
func (in *Input) Validate() []string {
	var errs []string
	in.Stem = Clean(in.Stem)
	in.Explanation = Clean(in.Explanation)
	in.ReviewNote = Clean(in.ReviewNote)
	if in.TopicID <= 0 {
		errs = append(errs, "pick a topic")
	}
	if in.Lang != "bn" && in.Lang != "en" {
		errs = append(errs, "language must be bn or en")
	}
	if in.Stem == "" {
		errs = append(errs, "question text is empty")
	}
	if len(in.Options) != NumOptions {
		errs = append(errs, fmt.Sprintf("need exactly %d options", NumOptions))
	} else {
		seen := map[string]bool{}
		for i := range in.Options {
			in.Options[i] = Clean(in.Options[i])
			if in.Options[i] == "" {
				errs = append(errs, fmt.Sprintf("option %s is empty", Letter("en", i)))
				continue
			}
			k := OptionKey(in.Options[i])
			if k == "" {
				k = in.Options[i]
			}
			if seen[k] {
				errs = append(errs, fmt.Sprintf("option %s repeats another option", Letter("en", i)))
			}
			seen[k] = true
		}
	}
	if in.Correct < 0 || in.Correct >= NumOptions {
		errs = append(errs, "mark the correct answer")
	}
	if in.Difficulty < 0 || in.Difficulty > 3 {
		errs = append(errs, "difficulty must be 1, 2 or 3")
	}
	if !slices.Contains(Statuses, in.Status) {
		errs = append(errs, "unknown status")
	} else if err := CheckPublish(in.Status, in.Difficulty); err != nil {
		errs = append(errs, err.Error())
	}
	if in.Difficulty > 0 {
		in.ReviewNote = Clean(strings.ReplaceAll(in.ReviewNote, NoDifficultyNote, ""))
	}
	var srcs []Source
	for _, s := range in.Sources {
		s.Exam, s.Year = Clean(s.Exam), Clean(s.Year)
		if s.Exam == "" {
			continue
		}
		if s.Kind == "" {
			s.Kind = KindFor(s.Exam, s.Year)
		}
		srcs = append(srcs, s)
	}
	in.Sources = srcs
	return errs
}

type Option struct {
	ID       int64
	Position int
	Body     string
	Correct  bool
}

type Question struct {
	ID          int64
	Status      string
	Difficulty  int
	ReviewNote  string
	TopicID     int64
	Topic       string
	SubjectID   int64
	Subject     string
	VersionID   int64
	Version     int
	Lang        string
	Stem        string
	Explanation string
	ImageKey    string
	Options     []Option
	Sources     []Source
	ImportID    *int64
	CreatedBy   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (q *Question) CorrectIndex() int {
	for i, o := range q.Options {
		if o.Correct {
			return i
		}
	}
	return -1
}

// Create inserts a new question (version 1) and returns its id.
func Create(ctx context.Context, tx db.DBTX, in Input) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `
		INSERT INTO questions (topic_id, status, difficulty_manual, review_note, import_id, created_by)
		VALUES ($1, $2, nullif($3, 0), $4, $5, nullif($6, 0)) RETURNING id`,
		in.TopicID, in.Status, in.Difficulty, in.ReviewNote, in.ImportID, in.UserID).Scan(&id)
	if err != nil {
		return 0, err
	}
	if err := insertVersion(ctx, tx, id, 1, in); err != nil {
		return 0, err
	}
	for _, s := range in.Sources {
		if _, err := AddSource(ctx, tx, id, s); err != nil {
			return 0, err
		}
	}
	return id, nil
}

func insertVersion(ctx context.Context, tx db.DBTX, qid int64, version int, in Input) error {
	var vid int64
	err := tx.QueryRow(ctx, `
		INSERT INTO question_versions (question_id, version, lang, stem, stem_search, explanation, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, nullif($7, 0)) RETURNING id`,
		qid, version, in.Lang, in.Stem, SearchKey(in.Stem), in.Explanation, in.UserID).Scan(&vid)
	if err != nil {
		return err
	}
	for i, body := range in.Options {
		if _, err := tx.Exec(ctx, `INSERT INTO question_options (version_id, position, body, is_correct) VALUES ($1, $2, $3, $4)`,
			vid, i, body, i == in.Correct); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `UPDATE questions SET current_version_id = $2 WHERE id = $1`, qid, vid)
	return err
}

// AddSource records where a question appeared. It reports false if that
// exam+year was already recorded.
func AddSource(ctx context.Context, tx db.DBTX, qid int64, s Source) (bool, error) {
	if s.Kind == "" {
		s.Kind = KindFor(s.Exam, s.Year)
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO question_sources (question_id, kind, exam_name, exam_year) VALUES ($1, $2, $3, $4)
		ON CONFLICT (question_id, lower(exam_name), exam_year) DO NOTHING`, qid, s.Kind, s.Exam, s.Year)
	return tag.RowsAffected() > 0, err
}

// HasSource reports whether the question already lists this exam+year.
func HasSource(ctx context.Context, q db.DBTX, qid int64, s Source) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM question_sources
		WHERE question_id = $1 AND lower(exam_name) = lower($2) AND exam_year = $3)`, qid, s.Exam, s.Year).Scan(&ok)
	return ok, err
}

// Update saves an edit. Content changes create a new version; metadata changes don't.
// It returns the version number now current.
func Update(ctx context.Context, pool *pgxpool.Pool, id int64, in Input) (int, error) {
	var version int
	err := db.WithTx(ctx, pool, func(tx pgx.Tx) error {
		cur, err := Get(ctx, tx, id)
		if err != nil {
			return err
		}
		version = cur.Version
		if contentChanged(cur, in) {
			version++
			if err := insertVersion(ctx, tx, id, version, in); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE questions SET topic_id = $2, status = $3, difficulty_manual = nullif($4, 0),
			       review_note = $5, updated_at = now()
			WHERE id = $1`, id, in.TopicID, in.Status, in.Difficulty, in.ReviewNote); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM question_sources WHERE question_id = $1`, id); err != nil {
			return err
		}
		for _, s := range in.Sources {
			if _, err := AddSource(ctx, tx, id, s); err != nil {
				return err
			}
		}
		return nil
	})
	return version, err
}

func contentChanged(cur *Question, in Input) bool {
	if cur.Lang != in.Lang || cur.Stem != in.Stem || cur.Explanation != in.Explanation || cur.CorrectIndex() != in.Correct {
		return true
	}
	if len(cur.Options) != len(in.Options) {
		return true
	}
	for i, o := range cur.Options {
		if o.Body != in.Options[i] {
			return true
		}
	}
	return false
}

// SetStatus changes only the status. Publishing a question without a
// difficulty returns ErrNoDifficulty.
func SetStatus(ctx context.Context, q db.DBTX, id int64, status string) error {
	if !slices.Contains(Statuses, status) {
		return errors.New("unknown status")
	}
	tag, err := q.Exec(ctx, `UPDATE questions SET status = $2, updated_at = now()
		WHERE id = $1 AND ($2 <> 'published' OR difficulty_manual IS NOT NULL)`, id, status)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM questions WHERE id = $1)`, id).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		return ErrNoDifficulty
	}
	return nil
}

// BulkStatus changes the status of many questions at once. When publishing,
// questions without a difficulty are left as they are: skipped counts them.
func BulkStatus(ctx context.Context, q db.DBTX, ids []int64, status string) (changed, skipped int64, err error) {
	if !slices.Contains(Statuses, status) {
		return 0, 0, errors.New("unknown status")
	}
	tag, err := q.Exec(ctx, `UPDATE questions SET status = $2, updated_at = now()
		WHERE id = ANY($1) AND ($2 <> 'published' OR difficulty_manual IS NOT NULL)`, ids, status)
	if err != nil {
		return 0, 0, err
	}
	if status == "published" {
		err = q.QueryRow(ctx, `SELECT count(*) FROM questions WHERE id = ANY($1) AND difficulty_manual IS NULL`, ids).Scan(&skipped)
	}
	return tag.RowsAffected(), skipped, err
}

// Get loads the current version of a question with options and sources.
func Get(ctx context.Context, q db.DBTX, id int64) (*Question, error) {
	var x Question
	err := q.QueryRow(ctx, `
		SELECT qu.id, qu.status, coalesce(qu.difficulty_manual, 0), qu.review_note,
		       t.id, t.name, s.id, s.name, v.id, v.version, v.lang, v.stem, v.explanation, coalesce(v.image_key, ''),
		       qu.import_id, coalesce(u.name, u.email, ''), qu.created_at, qu.updated_at
		FROM questions qu
		JOIN question_versions v ON v.id = qu.current_version_id
		JOIN topics t ON t.id = qu.topic_id
		JOIN subjects s ON s.id = t.subject_id
		LEFT JOIN users u ON u.id = qu.created_by
		WHERE qu.id = $1`, id).Scan(
		&x.ID, &x.Status, &x.Difficulty, &x.ReviewNote, &x.TopicID, &x.Topic, &x.SubjectID, &x.Subject,
		&x.VersionID, &x.Version, &x.Lang, &x.Stem, &x.Explanation, &x.ImageKey,
		&x.ImportID, &x.CreatedBy, &x.CreatedAt, &x.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `SELECT id, position, body, is_correct FROM question_options WHERE version_id = $1 ORDER BY position`, x.VersionID)
	if err != nil {
		return nil, err
	}
	x.Options, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Option, error) {
		var o Option
		err := r.Scan(&o.ID, &o.Position, &o.Body, &o.Correct)
		return o, err
	})
	if err != nil {
		return nil, err
	}
	rows, err = q.Query(ctx, `SELECT kind, exam_name, exam_year FROM question_sources WHERE question_id = $1 ORDER BY exam_year DESC, id`, id)
	if err != nil {
		return nil, err
	}
	x.Sources, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Source, error) {
		var s Source
		err := r.Scan(&s.Kind, &s.Exam, &s.Year)
		return s, err
	})
	return &x, err
}

// VersionInfo is one row of a question's edit history.
type VersionInfo struct {
	Version   int
	Stem      string
	By        string
	CreatedAt time.Time
}

func Versions(ctx context.Context, q db.DBTX, id int64) ([]VersionInfo, error) {
	rows, err := q.Query(ctx, `
		SELECT v.version, v.stem, coalesce(u.name, u.email, ''), v.created_at
		FROM question_versions v LEFT JOIN users u ON u.id = v.created_by
		WHERE v.question_id = $1 ORDER BY v.version DESC`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (VersionInfo, error) {
		var v VersionInfo
		err := r.Scan(&v.Version, &v.Stem, &v.By, &v.CreatedAt)
		return v, err
	})
}

// FindDuplicate looks for a non-retired question with the same text and the
// same set of options (order ignored). Stems like "Which is correct?" repeat
// with different options, so the stem alone is not enough.
func FindDuplicate(ctx context.Context, q db.DBTX, stem string, options []string) (int64, error) {
	rows, err := q.Query(ctx, `
		SELECT qu.id, array_agg(o.body ORDER BY o.position)
		FROM questions qu
		JOIN question_versions v ON v.id = qu.current_version_id
		JOIN question_options o ON o.version_id = v.id
		WHERE v.stem_search = $1 AND qu.status <> 'retired'
		GROUP BY qu.id ORDER BY qu.id`, SearchKey(stem))
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	want := optionKey(options)
	for rows.Next() {
		var id int64
		var opts []string
		if err := rows.Scan(&id, &opts); err != nil {
			return 0, err
		}
		if optionKey(opts) == want {
			return id, nil
		}
	}
	return 0, rows.Err()
}

func optionKey(opts []string) string {
	k := make([]string, len(opts))
	for i, o := range opts {
		k[i] = SearchKey(o)
	}
	slices.Sort(k)
	return strings.Join(k, "\x00")
}

// DuplicateKey is the in-memory version of FindDuplicate's match rule.
func DuplicateKey(stem string, options []string) string {
	return SearchKey(stem) + "\x01" + optionKey(options)
}

// Similar returns up to 5 other questions whose text is close (trigram similarity).
type SimilarRow struct {
	ID         int64
	Stem       string
	Status     string
	Similarity float64
}

func Similar(ctx context.Context, q db.DBTX, id int64, stem string) ([]SimilarRow, error) {
	rows, err := q.Query(ctx, `
		SELECT qu.id, v.stem, qu.status, similarity(v.stem_search, $2)::float8 AS sim
		FROM questions qu JOIN question_versions v ON v.id = qu.current_version_id
		WHERE qu.id <> $1 AND v.stem_search % $2
		ORDER BY sim DESC LIMIT 5`, id, SearchKey(stem))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (SimilarRow, error) {
		var s SimilarRow
		err := r.Scan(&s.ID, &s.Stem, &s.Status, &s.Similarity)
		return s, err
	})
}

// ── listing ────────────────────────────────────────────────────────────

type Filter struct {
	Search        string
	SubjectID     int64
	TopicID       int64
	Status        string
	Lang          string
	Difficulty    int // -1 = not set, 0 = any
	Source        string
	NoExplanation bool
	ImportID      int64
	Page          int
	PerPage       int
}

type ListRow struct {
	ID             int64
	Status         string
	Difficulty     int
	Subject        string
	Topic          string
	Lang           string
	Stem           string
	Correct        string
	HasExplanation bool
	Sources        string
	ReviewNote     string
	Version        int
	UpdatedAt      time.Time
}

// List returns one page of questions and the total match count.
func List(ctx context.Context, q db.DBTX, f Filter) ([]ListRow, int, error) {
	var where []string
	var args []any
	arg := func(v any) string { args = append(args, v); return "$" + strconv.Itoa(len(args)) }

	if s := strings.TrimSpace(f.Search); s != "" {
		if n, err := strconv.ParseInt(strings.TrimPrefix(s, "#"), 10, 64); err == nil {
			where = append(where, "qu.id = "+arg(n))
		} else if k := SearchKey(s); k != "" {
			where = append(where, "v.stem_search LIKE '%' || "+arg(k)+" || '%'")
		}
	}
	if f.SubjectID > 0 {
		where = append(where, "t.subject_id = "+arg(f.SubjectID))
	}
	if f.TopicID > 0 {
		where = append(where, "qu.topic_id = "+arg(f.TopicID))
	}
	switch f.Status {
	case "":
		where = append(where, "qu.status <> 'retired'")
	case "all":
	default:
		where = append(where, "qu.status = "+arg(f.Status))
	}
	if f.Lang != "" {
		where = append(where, "v.lang = "+arg(f.Lang))
	}
	switch {
	case f.Difficulty == -1:
		where = append(where, "qu.difficulty_manual IS NULL")
	case f.Difficulty > 0:
		where = append(where, "qu.difficulty_manual = "+arg(f.Difficulty))
	}
	if f.Source != "" {
		where = append(where, "EXISTS (SELECT 1 FROM question_sources qs WHERE qs.question_id = qu.id AND (qs.exam_name || ' ' || qs.exam_year) ILIKE '%' || "+arg(f.Source)+" || '%')")
	}
	if f.NoExplanation {
		where = append(where, "v.explanation = ''")
	}
	if f.ImportID > 0 {
		where = append(where, "qu.import_id = "+arg(f.ImportID))
	}
	w := ""
	if len(where) > 0 {
		w = "WHERE " + strings.Join(where, " AND ")
	}
	from := `FROM questions qu
		JOIN question_versions v ON v.id = qu.current_version_id
		JOIN topics t ON t.id = qu.topic_id
		JOIN subjects s ON s.id = t.subject_id ` + w

	var total int
	if err := q.QueryRow(ctx, "SELECT count(*) "+from, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if f.PerPage <= 0 {
		f.PerPage = 50
	}
	if f.Page < 1 {
		f.Page = 1
	}
	rows, err := q.Query(ctx, `
		SELECT qu.id, qu.status, coalesce(qu.difficulty_manual, 0), s.name, t.name, v.lang, v.stem,
		       coalesce((SELECT position FROM question_options o WHERE o.version_id = v.id AND o.is_correct LIMIT 1), -1),
		       v.explanation <> '',
		       coalesce((SELECT string_agg(trim(qs.exam_name || ' ' || qs.exam_year), ', ') FROM question_sources qs WHERE qs.question_id = qu.id), ''),
		       qu.review_note, v.version, qu.updated_at
		`+from+` ORDER BY qu.id DESC LIMIT `+arg(f.PerPage)+` OFFSET `+arg((f.Page-1)*f.PerPage), args...)
	if err != nil {
		return nil, 0, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ListRow, error) {
		var x ListRow
		var pos int
		err := r.Scan(&x.ID, &x.Status, &x.Difficulty, &x.Subject, &x.Topic, &x.Lang, &x.Stem, &pos,
			&x.HasExplanation, &x.Sources, &x.ReviewNote, &x.Version, &x.UpdatedAt)
		x.Correct = Letter(x.Lang, pos)
		return x, err
	})
	return list, total, err
}
