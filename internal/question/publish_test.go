package question

import (
	"slices"
	"testing"
)

func TestPublishNeedsDifficulty(t *testing.T) {
	valid := func(status string, diff int) Input {
		return Input{TopicID: 1, Lang: "en", Stem: "Q?", Options: []string{"a", "b", "c", "d"}, Correct: 0,
			Status: status, Difficulty: diff, ReviewNote: "check " + NoDifficultyNote}
	}
	for _, c := range []struct {
		status string
		diff   int
		ok     bool
	}{
		{"published", 0, false}, {"published", 2, true},
		{"draft", 0, true}, {"review", 0, true}, {"retired", 0, true},
	} {
		in := valid(c.status, c.diff)
		errs := in.Validate()
		if ok := !slices.Contains(errs, ErrNoDifficulty.Error()); ok != c.ok || (c.ok && len(errs) > 0) {
			t.Errorf("%s/%d: errors %v", c.status, c.diff, errs)
		}
		if (CheckPublish(c.status, c.diff) == nil) != c.ok {
			t.Errorf("CheckPublish(%s, %d) disagrees", c.status, c.diff)
		}
		// the import's reminder goes once a difficulty is set
		if want := c.diff == 0; (in.ReviewNote != "check") != want {
			t.Errorf("%s/%d: note %q", c.status, c.diff, in.ReviewNote)
		}
	}
}
