package wikitext

import (
	"regexp"
	"strings"
	"unicode"
)

// Word counting is a line-for-line port of ztools' count_bn_words
// (github.com/RIFAT712/ztools-2.0, core/processor.py), so Feather and ztools
// give the same number for the same revision. Do not change a step here
// without changing ztools too. Python's \d and \s match Unicode (Bengali
// digits, no-break spaces); Go's are ASCII, hence pyDigit and pyWS.
const (
	pyDigit = `\p{Nd}`
	pyWS    = `[\s\v\x{1c}-\x{1f}\x{85}\p{Z}]`
)

var (
	reComments    = regexp.MustCompile(`(?s)<!--.*?-->`)
	reNowiki      = regexp.MustCompile(`(?is)<nowiki\s*>.*?</nowiki\s*>`)
	reMath        = regexp.MustCompile(`(?is)<math>.*?</math>`)
	reRefPaired   = regexp.MustCompile(`(?is)<ref.*?>.*?</ref>`)
	reRefOpen     = regexp.MustCompile(`(?i)<ref.*?>`)
	reMediaLink   = regexp.MustCompile(`(?is)\[\[(File|Image|Category|চিত্র|ছবি|বিষ\x{09AF}\x{09BC}শ্রেণী):.*?\]\]`)
	reTplOpen     = regexp.MustCompile(`\{\{[^|}]+\|`)
	reTplParam    = regexp.MustCompile(`\|` + pyWS + `*` + pyDigit + `+` + pyWS + `*=`)
	reTplParamBOL = regexp.MustCompile(`(?m)^` + pyWS + `*` + pyDigit + `+` + pyWS + `*=`)
	reHTMLTag     = regexp.MustCompile(`<[^>]+>`)
	reHeading     = regexp.MustCompile(`(?m)^==+.*==+$`)
	reListMarker  = regexp.MustCompile(`(?m)^[;:*#]+`)
	rePunctuation = regexp.MustCompile(`[।\.,\?\!\(\)\[\]\{\}:;=\-_\|]`)
	reBengali     = regexp.MustCompile(`[\x{0980}-\x{09FF}]`)
	reLatin       = regexp.MustCompile(`[a-zA-Z]`)
	reRefTag      = regexp.MustCompile(`(?i)<ref[\s/>]`)
)

// CleanWikitext applies ztools' cleaning steps 1-9, in ztools' order.
func CleanWikitext(raw string) string {
	c := reComments.ReplaceAllString(raw, "") // 1. comments
	c = reMath.ReplaceAllString(c, " ")       // 2. math
	c = reRefPaired.ReplaceAllString(c, " ")  // 3. refs
	c = reRefOpen.ReplaceAllString(c, " ")
	c = reMediaLink.ReplaceAllString(c, "") // 4. files, images, categories
	c = reTplOpen.ReplaceAllString(c, " ")  // 5. template names; parameter values are counted
	c = strings.ReplaceAll(c, "}}", " ")
	c = strings.ReplaceAll(c, "{{", " ")
	c = reTplParam.ReplaceAllString(c, " ") // 6. numbered parameters (1=)
	c = reTplParamBOL.ReplaceAllString(c, " ")
	c = reHTMLTag.ReplaceAllString(c, " ") // 7. HTML tags
	c = strings.ReplaceAll(c, "'''", "")   // 8. formatting
	c = strings.ReplaceAll(c, "''", "")
	c = reHeading.ReplaceAllString(c, "")
	c = reListMarker.ReplaceAllString(c, "")
	return rePunctuation.ReplaceAllString(c, " ") // 9. punctuation
}

// CountWords counts words as ztools does: on Bengali text a token counts
// when it holds a Bengali character and no Latin letter.
func CountWords(raw string) int {
	// ponytail: ztools only knows Bengali, and its rule would count 0 words
	// on other wikis, so text that is not mostly Bengali counts any token
	// with a letter or digit.
	cleaned := CleanWikitext(raw)
	bengali := isMostlyBengali(cleaned)
	words := 0
	for _, t := range strings.Fields(cleaned) {
		if bengali {
			if reBengali.MatchString(t) && !reLatin.MatchString(t) {
				words++
			}
		} else if HasWordToken(t) {
			words++
		}
	}
	return words
}

// isMostlyBengali reports whether Bengali-block characters outnumber other letters.
func isMostlyBengali(text string) bool {
	bn, other := 0, 0
	for _, r := range text {
		if r >= 0x0980 && r <= 0x09FF {
			bn++
		} else if unicode.IsLetter(r) {
			other++
		}
	}
	return bn > other
}

// HasWordToken checks whether a token contains at least one letter or digit
func HasWordToken(token string) bool {
	for _, r := range token {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

// CountPlaintextWords counts words in text that MediaWiki has already rendered (action=parse / extracts).
func CountPlaintextWords(text string) int {
	if text == "" {
		return 0
	}
	tokens := strings.Fields(text)
	words := 0
	for _, t := range tokens {
		if HasWordToken(t) {
			words++
		}
	}
	return words
}

// CountRefs counts the number of references (<ref> tags) in raw wikitext.
func CountRefs(raw string) int {
	if raw == "" {
		return 0
	}
	// A ref inside a comment or <nowiki> is not rendered.
	raw = reNowiki.ReplaceAllString(reComments.ReplaceAllString(raw, ""), "")
	matches := reRefTag.FindAllStringIndex(raw, -1)
	return len(matches)
}

// IsScriptioContinua returns true if text is primarily composed of scripts without spaces (CJK, Thai, Lao, Khmer).
func IsScriptioContinua(text string, threshold float64) bool {
	if text == "" {
		return false
	}
	if threshold <= 0 {
		threshold = 0.2
	}

	sample := text
	if len(sample) > 4000 {
		sample = sample[:4000]
	}

	letters := 0
	continua := 0

	for _, r := range sample {
		if unicode.IsLetter(r) {
			letters++
			// CJK + Kana
			if (r >= 0x3040 && r <= 0x30FF) || (r >= 0x3400 && r <= 0x4DBF) || (r >= 0x4E00 && r <= 0x9FFF) || (r >= 0xF900 && r <= 0xFAFF) ||
				// Thai
				(r >= 0x0E00 && r <= 0x0E7F) ||
				// Lao
				(r >= 0x0E80 && r <= 0x0EFF) ||
				// Khmer
				(r >= 0x1780 && r <= 0x17FF) {
				continua++
			}
		}
	}

	if letters == 0 {
		return false
	}

	return float64(continua)/float64(letters) >= threshold
}
