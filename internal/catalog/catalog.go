// Package catalog holds exam categories, subjects and topics.
package catalog

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"shothik/internal/platform/db"
)

type Subject struct {
	ID        int64
	Name      string
	NameBn    string
	SortOrder int
	Questions int // non-retired
	Published int
	Topics    []Topic
}

type Topic struct {
	ID        int64
	SubjectID int64
	Name      string
	Questions int
	Published int
}

var ErrExists = errors.New("that name already exists")

// Subjects returns all subjects with question counts.
func Subjects(ctx context.Context, q db.DBTX) ([]Subject, error) {
	rows, err := q.Query(ctx, `
		SELECT s.id, s.name, s.name_bn, s.sort_order,
		       count(qu.id) FILTER (WHERE qu.status <> 'retired'),
		       count(qu.id) FILTER (WHERE qu.status = 'published')
		FROM subjects s
		LEFT JOIN topics t ON t.subject_id = s.id
		LEFT JOIN questions qu ON qu.topic_id = t.id
		GROUP BY s.id ORDER BY s.sort_order, s.name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Subject, error) {
		var s Subject
		err := r.Scan(&s.ID, &s.Name, &s.NameBn, &s.SortOrder, &s.Questions, &s.Published)
		return s, err
	})
}

// Tree returns subjects with their topics (and counts) filled in.
func Tree(ctx context.Context, q db.DBTX) ([]Subject, error) {
	subs, err := Subjects(ctx, q)
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `
		SELECT t.id, t.subject_id, t.name,
		       count(qu.id) FILTER (WHERE qu.status <> 'retired'),
		       count(qu.id) FILTER (WHERE qu.status = 'published')
		FROM topics t LEFT JOIN questions qu ON qu.topic_id = t.id
		GROUP BY t.id ORDER BY t.sort_order, t.name`)
	if err != nil {
		return nil, err
	}
	topics, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Topic, error) {
		var t Topic
		err := r.Scan(&t.ID, &t.SubjectID, &t.Name, &t.Questions, &t.Published)
		return t, err
	})
	if err != nil {
		return nil, err
	}
	idx := map[int64]int{}
	for i, s := range subs {
		idx[s.ID] = i
	}
	for _, t := range topics {
		if i, ok := idx[t.SubjectID]; ok {
			subs[i].Topics = append(subs[i].Topics, t)
		}
	}
	return subs, nil
}

// Topics lists the topics of one subject.
func Topics(ctx context.Context, q db.DBTX, subjectID int64) ([]Topic, error) {
	rows, err := q.Query(ctx, `SELECT id, subject_id, name, 0, 0 FROM topics WHERE subject_id = $1 ORDER BY sort_order, name`, subjectID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Topic, error) {
		var t Topic
		err := r.Scan(&t.ID, &t.SubjectID, &t.Name, &t.Questions, &t.Published)
		return t, err
	})
}

// SubjectIDsByName maps lower-case subject names (English and Bangla) to ids.
func SubjectIDsByName(ctx context.Context, q db.DBTX) (map[string]int64, error) {
	subs, err := Subjects(ctx, q)
	if err != nil {
		return nil, err
	}
	m := map[string]int64{}
	for _, s := range subs {
		m[strings.ToLower(s.Name)] = s.ID
		if s.NameBn != "" {
			m[strings.ToLower(s.NameBn)] = s.ID
		}
	}
	return m, nil
}

// EnsureTopic returns the topic id, creating it if needed.
func EnsureTopic(ctx context.Context, q db.DBTX, subjectID int64, name string) (id int64, created bool, err error) {
	name = cleanName(name)
	if name == "" {
		return 0, false, errors.New("topic name is empty")
	}
	err = q.QueryRow(ctx, `SELECT id FROM topics WHERE subject_id = $1 AND lower(name) = lower($2)`, subjectID, name).Scan(&id)
	if err == nil {
		return id, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, false, err
	}
	err = q.QueryRow(ctx, `
		INSERT INTO topics (subject_id, name) VALUES ($1, $2)
		ON CONFLICT (subject_id, lower(name)) DO UPDATE SET name = topics.name
		RETURNING id`, subjectID, name).Scan(&id)
	return id, err == nil, err
}

// EnsureTopics is EnsureTopic for many topics in two queries (imports: the
// database is a long round trip away). It returns the topic id for each input
// pair, in input order; missing topics are created with the spelling of their
// first occurrence, like EnsureTopic.
func EnsureTopics(ctx context.Context, q db.DBTX, subjectIDs []int64, names []string) ([]int64, error) {
	return ensureTopics(ctx, q, subjectIDs, nil, names)
}

// EnsureSubtopics is EnsureTopics for sub-topics: each name is found or
// created under parentIDs[i]. Topic names are unique per subject, so a name
// already used outside that parent is an error.
func EnsureSubtopics(ctx context.Context, q db.DBTX, subjectIDs, parentIDs []int64, names []string) ([]int64, error) {
	if len(parentIDs) != len(names) {
		return nil, errors.New("EnsureSubtopics: parents and names differ in length")
	}
	return ensureTopics(ctx, q, subjectIDs, parentIDs, names)
}

func ensureTopics(ctx context.Context, q db.DBTX, subjectIDs, parentIDs []int64, names []string) ([]int64, error) {
	if len(subjectIDs) != len(names) {
		return nil, errors.New("EnsureTopics: subjects and names differ in length")
	}
	clean := make([]string, len(names))
	for i, n := range names {
		if clean[i] = cleanName(n); clean[i] == "" {
			return nil, fmt.Errorf("topic name is empty (item %d)", i+1)
		}
	}
	if len(clean) == 0 {
		return nil, nil
	}
	parents := parentIDs
	if parents == nil {
		parents = make([]int64, len(clean))
	}
	if _, err := q.Exec(ctx, `
		INSERT INTO topics (subject_id, parent_id, name)
		SELECT sid, nullif(pid, 0), name FROM (
			SELECT DISTINCT ON (sid, lower(name)) sid, pid, name, i
			FROM unnest($1::bigint[], $2::bigint[], $3::text[]) WITH ORDINALITY AS t(sid, pid, name, i)
			ORDER BY sid, lower(name), i) firsts
		ORDER BY i
		ON CONFLICT (subject_id, lower(name)) DO NOTHING`, subjectIDs, parents, clean); err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `
		SELECT t.i, tp.id, coalesce(tp.parent_id, 0)
		FROM unnest($1::bigint[], $2::text[]) WITH ORDINALITY AS t(sid, name, i)
		JOIN topics tp ON tp.subject_id = t.sid AND lower(tp.name) = lower(t.name)`, subjectIDs, clean)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]int64, len(clean))
	for rows.Next() {
		var i, id, parent int64
		if err := rows.Scan(&i, &id, &parent); err != nil {
			return nil, err
		}
		if parentIDs != nil && parent != parentIDs[i-1] {
			return nil, fmt.Errorf("%q already exists as a topic or under another topic: pick another sub-topic name", clean[i-1])
		}
		ids[i-1] = id
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i, id := range ids {
		if id == 0 {
			return nil, fmt.Errorf("topic %q could not be created", clean[i])
		}
	}
	return ids, nil
}

func AddSubject(ctx context.Context, q db.DBTX, name, nameBn string) error {
	name = cleanName(name)
	if name == "" {
		return errors.New("subject name is empty")
	}
	_, err := q.Exec(ctx, `INSERT INTO subjects (name, name_bn, sort_order)
		VALUES ($1, $2, (SELECT coalesce(max(sort_order), 0) + 1 FROM subjects))`, name, cleanName(nameBn))
	return dupErr(err)
}

func AddTopic(ctx context.Context, q db.DBTX, subjectID int64, name string) error {
	name = cleanName(name)
	if name == "" {
		return errors.New("topic name is empty")
	}
	_, err := q.Exec(ctx, `INSERT INTO topics (subject_id, name) VALUES ($1, $2)`, subjectID, name)
	return dupErr(err)
}

func RenameTopic(ctx context.Context, q db.DBTX, id int64, name string) error {
	name = cleanName(name)
	if name == "" {
		return errors.New("topic name is empty")
	}
	_, err := q.Exec(ctx, `UPDATE topics SET name = $2 WHERE id = $1`, id, name)
	return dupErr(err)
}

func RenameSubject(ctx context.Context, q db.DBTX, id int64, name, nameBn string) error {
	name = cleanName(name)
	if name == "" {
		return errors.New("subject name is empty")
	}
	_, err := q.Exec(ctx, `UPDATE subjects SET name = $2, name_bn = $3 WHERE id = $1`, id, name, cleanName(nameBn))
	return dupErr(err)
}

// MergeTopic moves every question of topic `from` into `into` and deletes `from`.
func MergeTopic(ctx context.Context, q db.DBTX, from, into int64) error {
	if from == into {
		return errors.New("pick a different topic to merge into")
	}
	if _, err := q.Exec(ctx, `UPDATE questions SET topic_id = $2 WHERE topic_id = $1`, from, into); err != nil {
		return err
	}
	_, err := q.Exec(ctx, `DELETE FROM topics WHERE id = $1`, from)
	return err
}

// DeleteTopic removes an empty topic.
func DeleteTopic(ctx context.Context, q db.DBTX, id int64) error {
	var n int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM questions WHERE topic_id = $1`, id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return errors.New("topic still has questions: merge it into another topic instead")
	}
	_, err := q.Exec(ctx, `DELETE FROM topics WHERE id = $1`, id)
	return err
}

func cleanName(s string) string { return strings.Join(strings.Fields(s), " ") }

func dupErr(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return ErrExists
	}
	return err
}
