package wikitext

import "testing"

// Expected counts were produced by ztools' own count_bn_words
// (github.com/RIFAT712/ztools-2.0, core/processor.py) on the same input.
// CountWords must match it exactly; see the comment in wikitext.go.
func TestCountWordsMatchesZtools(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"ঢাকা বাংলাদেশের রাজধানী।", 3},
		// Template parameter values are counted, only the template name goes.
		{"{{তথ্যছক শহর|নাম = ঢাকা|দেশ = বাংলাদেশ}} ঢাকা একটি শহর।", 7},
		// Numbered parameters with Bengali digits (Python's \d is Unicode).
		{"{{উদ্ধৃতি|১= প্রথম মান|২=দ্বিতীয়}} শেষ", 4},
		// A piped link counts target and label.
		{"[[বাংলাদেশ|বাংলাদেশের]] রাজধানী", 3},
		// On Bengali text, tokens with Latin letters do not count.
		{"ঢাকা বাংলাদেশের রাজধানী is Bangladesh ঢাকাCity", 3},
		// ztools' <ref.*?>.*?</ref> runs from a self-closing ref to the next
		// </ref>, so "দ্বিতীয় বাক্য" is not counted. Kept for parity.
		{"প্রথম বাক্য।<ref name=\"a\"/> দ্বিতীয় বাক্য।<ref>সূত্র</ref> তৃতীয়।", 3},
		{"[[চিত্র:X.jpg|থাম্ব|ছবির ক্যাপশন]] লেখা [[বিষয়শ্রেণী:শহর]]", 1},
		{"<!-- লুকানো -->'''ঢাকা''' <math>x</math> শহর\n== ইতিহাস ==\n* পুরনো শহর", 4},
		{"ঢাকা।বাংলাদেশ", 2},
	}
	for _, c := range cases {
		if got := CountWords(c.in); got != c.want {
			t.Errorf("CountWords(%q) = %d, want %d (cleaned %q)", c.in, got, c.want, CleanWikitext(c.in))
		}
	}
}

// ztools counts only Bengali; other wikis count any token with a letter or digit.
func TestCountWordsNonBengali(t *testing.T) {
	for in, want := range map[string]int{
		"hello world":                   2,
		"مرحبا بالعالم":                 2,
		"Dhaka is the capital of ঢাকা.": 6,
	} {
		if got := CountWords(in); got != want {
			t.Errorf("CountWords(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestCountRefs(t *testing.T) {
	if got := CountRefs("a<ref>x</ref> <ref name=b/> <!-- <ref>y</ref> --> <nowiki><ref></nowiki>"); got != 2 {
		t.Errorf("CountRefs = %d, want 2", got)
	}
}

func TestIsScriptioContinua(t *testing.T) {
	if !IsScriptioContinua("東京は日本の首都です。東京は日本の首都です。", 0.2) {
		t.Fatalf("Expected Japanese text to be scriptio continua")
	}
	if IsScriptioContinua("Dhaka is the capital of Bangladesh.", 0.2) {
		t.Fatalf("Expected English text not to be scriptio continua")
	}
}
