package question

import "testing"

func TestSearchKey(t *testing.T) {
	cases := map[string]string{
		"বাংলাদেশের জাতীয় ফুল কোনটি?": "বাংলাদেশের জাতীয় ফুল কোনটি",
		"  What is   the CAPITAL?  ": "what is the capital",
		"৳৮০০ থেকে ৯২০":              "৳800 থেকে 920",
		"3/4":                        "3/4",
		"12%":                        "12%",
		"0.5":                        "0.5",
		"Dhaka.":                     "dhaka",
		"‘গীতাঞ্জলি’":                "গীতাঞ্জলি",
		"র‍য":                        "রয",
	}
	for in, want := range cases {
		if got := SearchKey(in); got != want {
			t.Errorf("SearchKey(%q) = %q, want %q", in, got, want)
		}
	}
	if SearchKey("3/4") == SearchKey("34") {
		t.Error("3/4 and 34 must differ")
	}
	for _, pair := range [][2]string{{"−81", "81"}, {"±81", "81"}, {"±81", "−81"}, {"x ≤ 2", "x 2"}} {
		if SearchKey(pair[0]) == SearchKey(pair[1]) {
			t.Errorf("%q and %q must differ", pair[0], pair[1])
		}
	}
	if SearchKey("−81") != SearchKey("-81") {
		t.Error("the minus sign and the hyphen-minus must match")
	}
}

func TestOptionKey(t *testing.T) {
	for _, pair := range [][2]string{{"Dhaka", "dhaka."}, {"১২টি", "12টি"}, {"কথ্য ভাষা", "কথ্যভাষা"}} {
		if OptionKey(pair[0]) != OptionKey(pair[1]) {
			t.Errorf("%q and %q should count as the same option", pair[0], pair[1])
		}
	}
	for _, pair := range [][2]string{{"{2}", "[2]"}, {"(2)", "{2}"}, {"∛2", "2"}, {"3/4", "34"}, {"−3", "3"}, {"১.৫", "১৫"}, {"1.5", "15"}, {"1:2", "12"}, {"০.৫", "৫"}} {
		if OptionKey(pair[0]) == OptionKey(pair[1]) {
			t.Errorf("%q and %q must count as different options", pair[0], pair[1])
		}
	}
}

func TestDuplicateKeyIgnoresOptionOrder(t *testing.T) {
	a := DuplicateKey("Q?", []string{"a", "b", "c", "d"})
	b := DuplicateKey("q", []string{"d", "c", "b", "a"})
	if a != b {
		t.Error("option order should not matter")
	}
	if a == DuplicateKey("Q?", []string{"a", "b", "c", "e"}) {
		t.Error("different options must not match")
	}
}
