package question

import "testing"

// DuplicateIndex and SourceSet must match the rules of FindDuplicate and HasSource.
func TestBulkLookups(t *testing.T) {
	x := &DuplicateIndex{byStem: map[string][]dupCandidate{}}
	add := func(id int64, stem string, opts ...string) {
		k := SearchKey(stem)
		x.byStem[k] = append(x.byStem[k], dupCandidate{id: id, options: optionKey(opts)})
	}
	add(3, "কোন বানানটি শুদ্ধ?", "ক", "খ", "গ", "ঘ")
	add(7, "কোন বানানটি শুদ্ধ?", "অ", "আ", "ই", "ঈ")
	add(9, "কোন বানানটি শুদ্ধ?", "ক", "খ", "গ", "ঘ") // a later copy: the lowest id wins
	if got := x.Find("কোন  বানানটি শুদ্ধ?", []string{"ঘ", "গ", "খ", "ক"}); got != 3 {
		t.Errorf("same stem, options in another order: got %d, want 3", got)
	}
	if got := x.Find("কোন বানানটি শুদ্ধ?", []string{"অ", "আ", "ই", "উ"}); got != 0 {
		t.Errorf("same stem, different options must not match: got %d", got)
	}
	if got := x.Find("unknown", []string{"a"}); got != 0 {
		t.Errorf("unknown stem: got %d", got)
	}
	s := SourceSet{sourceKey(3, "NTRCA", "16th"): true}
	if !s.Has(3, Source{Exam: "ntrca", Year: "16th"}) || s.Has(3, Source{Exam: "NTRCA", Year: "18th"}) || s.Has(4, Source{Exam: "NTRCA", Year: "16th"}) {
		t.Error("SourceSet: exam is case-insensitive, year and question must match")
	}
}
