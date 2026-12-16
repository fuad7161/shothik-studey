package i18n

import "testing"

func TestDigits(t *testing.T) {
	cases := []struct{ got, want string }{
		{Num(BN, 12345), "১২,৩৪৫"},
		{Num(EN, 12345), "12,345"},
		{Num(BN, 2.5), "২.৫"},
		{Num(BN, -7), "-৭"},
		{Tf(BN, "%d correct", 7), "৭টি সঠিক"},
		{Tf(EN, "%d correct", 7), "7 correct"},
		{Tf(BN, "Past paper · %s", "NTRCA 16th"), "বিগত প্রশ্ন · NTRCA 16th"},
		{Tf(BN, "%.1f%%", 66.67), "৬৬.৭%"},
		{Digits(BN, "10:05"), "১০:০৫"},
	}
	for i, c := range cases {
		if c.got != c.want {
			t.Errorf("case %d: got %q, want %q", i, c.got, c.want)
		}
	}
}
