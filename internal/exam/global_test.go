package exam

import (
	"testing"
	"time"
)

func TestShortName(t *testing.T) {
	for in, want := range map[string]string{
		"Rahim Uddin": "Rahim U.", "  Nusrat   Jahan  Mim ": "Nusrat M.", "Karim": "Karim", "": "Student",
		"সাদিয়া ইসলাম": "সাদিয়া ই.", // first rune, not first byte
	} {
		if got := ShortName(in); got != want {
			t.Errorf("ShortName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTopPct(t *testing.T) {
	for _, c := range []struct{ rank, total, want int }{{1, 3, 34}, {2, 4, 50}, {1, 1000, 1}, {1000, 1000, 100}, {5, 0, 0}} {
		if got := (RankRow{Rank: c.rank}).TopPct(c.total); got != c.want {
			t.Errorf("rank %d of %d: top %d%%, want %d%%", c.rank, c.total, got, c.want)
		}
	}
}

func TestWindow(t *testing.T) {
	past, future := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
	for _, c := range []struct {
		name       string
		start, end *time.Time
		want       string
		live       bool
	}{
		{"no window", nil, nil, WindowOpen, false},
		{"open with end", &past, &future, WindowOpen, true},
		{"not yet", &future, nil, WindowUpcoming, false},
		{"over", nil, &past, WindowClosed, false},
	} {
		e := &Exam{Global: true, StartsAt: c.start, EndsAt: c.end}
		if got := e.Window(); got != c.want || e.Live() != c.live {
			t.Errorf("%s: window %s live %v, want %s %v", c.name, got, e.Live(), c.want, c.live)
		}
	}
}
