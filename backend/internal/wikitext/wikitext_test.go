package wikitext

import (
	"strings"
	"testing"
)

func TestWikitextCleaningAndCounting(t *testing.T) {
	article := `<!-- a comment with [[File:x.jpg]] and <ref>fake</ref> -->
'''Dhaka''' is the [[capital|capital city]] of [[Bangladesh]].<ref name=a>Book, 2020</ref>
[[File:Dhaka.jpg|thumb|A view of the city]]
[[চিত্র:Local.jpg|thumb|স্থানীয় দৃশ্য]]
{{Infobox place|name=Dhaka|country=Bangladesh|1=ignored}}
== History ==
* It grew quickly.<ref>Another source</ref>
<math>x = y + 1</math>
It has many people.<ref name=a />
`

	cleaned := CleanWikitext(article)

	// Content survives
	if !strings.Contains(cleaned, "Dhaka") || !strings.Contains(cleaned, "capital city") {
		t.Fatalf("Prose words missing from cleaned text: %s", cleaned)
	}
	if !strings.Contains(cleaned, "It grew quickly") || !strings.Contains(cleaned, "many people") {
		t.Fatalf("Prose sentences missing from cleaned text: %s", cleaned)
	}

	// Templates and parameters are stripped
	if strings.Contains(cleaned, "Infobox") || strings.Contains(cleaned, "country") {
		t.Fatalf("Template metadata leaked into prose: %s", cleaned)
	}

	// Markup stripped
	if strings.Contains(cleaned, "fake") || strings.Contains(cleaned, "x = y + 1") {
		t.Fatalf("Comment or math leaked: %s", cleaned)
	}

	// Reference counting
	// The <ref> inside the comment is not rendered and does not count.
	if refs := CountRefs(article); refs != 3 {
		t.Fatalf("Expected 3 refs, got %d", refs)
	}
	if refs := CountRefs(cleaned); refs != 0 {
		t.Fatalf("Cleaned wikitext should have 0 refs, got %d", refs)
	}

	// Multi-script counting
	if w := CountWords("hello world"); w != 2 {
		t.Fatalf("Expected 2 words for 'hello world', got %d", w)
	}
	if w := CountWords("ঢাকা বাংলাদেশের রাজধানী"); w != 3 {
		t.Fatalf("Expected 3 words for Bengali sentence, got %d", w)
	}
	if w := CountWords("مرحبا بالعالم"); w != 2 {
		t.Fatalf("Expected 2 words for Arabic sentence, got %d", w)
	}
	if w := CountWords("ঢাকা is Bangladesh"); w != 3 {
		t.Fatalf("Expected 3 words for mixed script, got %d", w)
	}
	// Bengali danda punctuation
	if w := CountWords("ঢাকা।বাংলাদেশ"); w != 2 {
		t.Fatalf("Expected 2 words separated by danda, got %d", w)
	}

	// Balanced scanner handles nesting
	if w := CountWords("{{Infobox|name=Dhaka|country=Bangladesh}}"); w != 0 {
		t.Fatalf("Expected 0 words for Infobox, got %d", w)
	}
	if w := CountWords("{{a|{{b|deep value}}|x=y}}"); w != 0 {
		t.Fatalf("Expected 0 words for nested template, got %d", w)
	}

	// Wikitable scaffolding stripping
	table := `{| class="wikitable" style="text-align:center"
|+ Districts of the city
|-
! scope="col" | Name !! scope="col" | People
|-
| rowspan="2" | Old town || 40000
|-
| style="background:#EAECF0" | New town || 51000
|}`
	cleanedTable := CleanWikitext(table)
	for _, leaked := range []string{"wikitable", "class", "style", "scope", "rowspan", "text-align", "EAECF0"} {
		if strings.Contains(cleanedTable, leaked) {
			t.Fatalf("Table attribute leaked into prose: %s in %s", leaked, cleanedTable)
		}
	}
	for _, kept := range []string{"Districts of the city", "Old town", "New town", "People"} {
		if !strings.Contains(cleanedTable, kept) {
			t.Fatalf("Table prose missing: %s in %s", kept, cleanedTable)
		}
	}

	// Scriptio continua
	if !IsScriptioContinua("東京は日本の首都です。東京は日本の首都です。", 0.2) {
		t.Fatalf("Expected Japanese text to be scriptio continua")
	}
	if IsScriptioContinua("Dhaka is the capital of Bangladesh.", 0.2) {
		t.Fatalf("Expected English text not to be scriptio continua")
	}
}

// A self-closing ref used to start a "paired" ref match that ran to the next
// </ref>, deleting the prose in between (bnwiki "যুবসমাজ ও প্রতিবন্ধিতা":
// 377 words counted instead of 955).
func TestSelfClosingRefDoesNotSwallowProse(t *testing.T) {
	article := "প্রথম বাক্য।<ref name=\"Princeton\"/> দ্বিতীয় বাক্য এখানে আছে।<ref name=\"Princeton\" /> " +
		"তৃতীয় বাক্য।<ref>{{Cite journal\n|title=Long title\n|journal=Some Journal\n|volume=5\n}}</ref> চতুর্থ বাক্য।\n" +
		"== তথ্যসূত্র ==\n<references>\n<ref name=\"Princeton\">Princeton source text</ref>\n</references>\n<references/>\n"
	cleaned := CleanWikitext(article)
	for _, want := range []string{"প্রথম", "দ্বিতীয়", "তৃতীয়", "চতুর্থ"} {
		if !strings.Contains(cleaned, want) {
			t.Fatalf("prose %q was deleted: %q", want, cleaned)
		}
	}
	for _, leak := range []string{"Princeton", "Journal", "title", "volume", "source", "ref"} {
		if strings.Contains(cleaned, leak) {
			t.Fatalf("ref/citation text %q leaked into prose: %q", leak, cleaned)
		}
	}
	if got := CountWords(article); got != 10 {
		t.Errorf("CountWords = %d, want 10 (প্রথম বাক্য, দ্বিতীয় বাক্য এখানে আছে, তৃতীয় বাক্য, চতুর্থ বাক্য)", got)
	}
}

func TestPipedLinkCountsOnlyLabel(t *testing.T) {
	for in, want := range map[string]int{
		"[[Dhaka University|DU]] is old.": 3,
		"[[বাংলাদেশ|বাংলাদেশের]] রাজধানী": 2,
		"[[Dhaka]] city":         2,
		"[[w:Dhaka|Dhaka]] city": 2,
	} {
		if got := CountWords(in); got != want {
			t.Errorf("CountWords(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestAudit2WordCounterDetails(t *testing.T) {
	cases := map[string]int{
		"Dhaka is old. [[Category:Cities]] [[en:Dhaka]]":               3,
		"Dhaka is old.\n[[File:X.jpg|thumb|A [[Dhaka]] street]]\nYes.": 4,
		"__NOTOC__ Dhaka is old.":                                      3,
		"== History == \nDhaka is old.":                                3,
		"Dhaka &ndash; old.":                                           2,
		"Dhaka is old. <!-- hidden forever":                            3,
		"<gallery >\nX.jpg|caption words\n</gallery >\nDhaka is old.":  3,
		"See [[:Category:Cities|city list]] here.":                     4,
	}
	for in, want := range cases {
		if got := CountWords(in); got != want {
			t.Errorf("CountWords(%q) = %d, want %d (cleaned %q)", in, got, want, CleanWikitext(in))
		}
	}
	if got := CountRefs("a<ref>x</ref> <!-- <ref>y</ref> --> <nowiki><ref></nowiki>"); got != 1 {
		t.Errorf("CountRefs = %d, want 1", got)
	}
}
