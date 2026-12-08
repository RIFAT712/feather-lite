package wikitext

import (
	"os"
	"testing"
)

func TestCountRenderedWords(t *testing.T) {
	cases := []struct {
		name string
		html string
		want int
	}{
		{"bengali sentence", `<p>ঢাকা বাংলাদেশের রাজধানী।</p>`, 3},
		{"references skipped", `<p>ঢাকা<sup class="reference">[১]</sup> শহর</p><div class="reflist"><ol class="references"><li>সূত্র বই</li></ol></div>`, 2},
		{"infobox label skipped, value counted", `<table class="infobox"><tbody><tr><th class="infobox-label">পরিচালক</th><td class="infobox-data">জেরেমি পোদেসওয়া</td></tr></tbody></table>`, 2},
		{"table cells not glued", `<table><tbody><tr><td>প্রথম</td><td>দ্বিতীয়</td></tr></tbody></table>`, 2},
		{"list items, hyphenated name is one word", `<ul><li>কারসিন রোজ - অ্যাম্বার ব্রাউন</li><li>লুনা-মেরি কাটিচ</li></ul>`, 6},
		{"ZWJ keeps a word together", "<p>র‍্যাব ও পুলিশ</p>", 3},
		{"digits and Latin skipped on a Bengali page", `<p>২০২২ সালে Amber Brown মুক্তি পায় ১৫ জুলাই</p>`, 4},
		{"English page", `<p>Dhaka is the capital, founded in 1608.</p>`, 6},
		{"figure caption counted", `<figure><img src="x.jpg"><figcaption>নদীর দৃশ্য</figcaption></figure>`, 2},
		{"Japanese counts letters", `<p>東京は日本の首都</p>`, 8},
		{"Thai tone mark is not a word", "<p>ก่อน</p>", 3},
		{"empty", ``, 0},
		{"abbreviation is one word", `<p>এ.সি.পি.এস. সংস্থা</p>`, 2},
		{"English contraction is one word", `<p>It doesn’t rain, it isn't cold.</p>`, 6},
		{"reference inside infobox value", `<table class="infobox"><tbody><tr><th class="infobox-label">দেশ</th><td>বাংলাদেশ<sup class="reference">[২]</sup></td></tr></tbody></table>`, 1},
	}
	for _, c := range cases {
		if got := CountRenderedWords(c.html); got != c.want {
			t.Errorf("%s: CountRenderedWords = %d, want %d", c.name, got, c.want)
		}
	}
}

// Text that templates generate is never counted.
func TestCountRenderedWordsSkipsGeneratedParts(t *testing.T) {
	for _, html := range []string{
		`<table class="box-Unreferenced plainlinks metadata ambox ambox-content"><tbody><tr><td>এই নিবন্ধটিতে কোনো উৎস নেই</td></tr></tbody></table>`,
		`<div class="mbox-small">ছোট বার্তা</div>`,
		`<div class="navbox"><table><tbody><tr><td>সম্পর্কিত নিবন্ধ <span class="hatnote">আরও</span></td></tr></tbody></table></div>`,
		`<table class="vertical-navbox"><tbody><tr><td>ধারাবাহিক নিবন্ধ</td></tr></tbody></table>`,
		`<div class="hatnote">আরও দেখুন</div>`,
		`<div id="toc"><ul><li>১ ইতিহাস</li></ul></div>`,
		`<div class="toc">সূচিপত্র</div>`,
		`<span class="mw-editsection">সম্পাদনা</span>`,
		`<div class="catlinks">বিষয়শ্রেণী শহর</div>`,
		`<style>.বাংলা{}</style><script>var ক = "লেখা";</script>`,
		`<div class="mw-references-wrap"><ol><li>সূত্র</li></ol></div>`,
		`<table class="infobox"><tbody><tr><th class="infobox-header">শিরোনাম</th></tr><tr><th>লেবেল</th></tr></tbody></table>`,
	} {
		if got := CountRenderedWords(html); got != 0 {
			t.Errorf("CountRenderedWords(%q) = %d, want 0", html, got)
		}
	}
	// A generated part nested in counted text leaves its siblings counted.
	if got := CountRenderedWords(`<table><tbody><tr><td>প্রথম <div class="navbox">বাদ</div> শেষ</td></tr></tbody></table>`); got != 2 {
		t.Errorf("nested navbox: got %d, want 2", got)
	}
}

// The worked example in README.md, "How words are counted".
func TestCountRenderedWordsReadmeExample(t *testing.T) {
	const page = `<p><b>অ্যাম্বার ব্রাউন</b> একটি টিভি সিরিজ।<sup class="reference">[১]</sup></p>
<table class="infobox">
  <tr><th class="infobox-label">পরিচালক</th><td>বনি হান্ট</td></tr>
</table>
<ul><li>কারসিন রোজ - অ্যাম্বার ব্রাউন</li></ul>
<p>২০২২ সালে Amber Brown মুক্তি পায়।</p>`
	if got := CountRenderedWords(page); got != 14 {
		t.Errorf("README example: CountRenderedWords = %d, want 14", got)
	}
}

// Real bnwiki pages (testdata, action=parse of a fixed revision). The
// expected numbers come from the approved prototype run on the same HTML,
// except where the prototype split a word wrongly (noted per file).
func TestCountRenderedWordsFixtures(t *testing.T) {
	for file, want := range map[string]int{
		"jubosomaj.html": 942, // যুবসমাজ ও প্রতিবন্ধিতা, oldid 9297593; prototype 943 split "আন্দোলন’-এর" at the quote
		"palatok.html":   479, // পলাতক খণ্ডাংশ, oldid 9314351
		"amber.html":     328, // অ্যাম্বার ব্রাউন (টিভি সিরিজ), oldid 9314336
	} {
		b, err := os.ReadFile("testdata/" + file)
		if err != nil {
			t.Fatal(err)
		}
		if got := CountRenderedWords(string(b)); got != want {
			t.Errorf("%s: CountRenderedWords = %d, want %d", file, got, want)
		}
	}
}
