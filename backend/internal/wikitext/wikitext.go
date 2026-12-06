package wikitext

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	// An unclosed <!-- hides the rest of the page, as MediaWiki renders it.
	reComments = regexp.MustCompile(`(?s)<!--.*?(?:-->|$)`)
	reNowiki   = regexp.MustCompile(`(?is)<nowiki\s*>.*?</nowiki\s*>`)
	reMath     = regexp.MustCompile(`(?is)<math\b[^>]*>.*?</math\s*>`)
	// Refs: self-closing ones (<ref name="x" />) must go first and a paired
	// ref may only open at a tag that is not self-closing. The old pattern
	// <ref.*?>.*?</ref> started at <ref name="x"/> and deleted all prose up
	// to the next </ref> (377 instead of 955 words on bnwiki
	// "যুবসমাজ ও প্রতিবন্ধিতা"). \b keeps <references> out of these.
	reRefSelf            = regexp.MustCompile(`(?i)<ref\b[^>]*/\s*>`)
	reRefPaired          = regexp.MustCompile(`(?is)<ref\b[^>]*>.*?</ref\s*>`)
	reRefStray           = regexp.MustCompile(`(?i)</?ref\b[^>]*>`)
	reReferences         = regexp.MustCompile(`(?is)<references\b[^>]*/\s*>|<references\b[^>]*>.*?</references\s*>`)
	reNamespacedLinkLine = regexp.MustCompile(`(?m)^[ \t]*\[\[[^\[\]|\n:][^\[\]|\n]*:[^\[\]\n]*\]\][ \t]*$`)
	// Category links (anywhere, with or without a sort key) and pipeless
	// interlanguage links ([[en:Dhaka]]) render nothing in the text. A leading
	// colon ([[:Category:X|label]]) makes a visible link and is left alone,
	// and so is a labelled interwiki link ([[w:Dhaka|Dhaka]]).
	reCategoryLink    = regexp.MustCompile(`(?i)\[\[\s*(?:category|বিষয়শ্রেণী|বিষয়শ্রেণি|श्रेणी|تصنيف|رده|kategorie|catégorie|categoría|categoria)\s*:[^\[\]\n]*\]\]`)
	reInterlanguage   = regexp.MustCompile(`\[\[\s*(?:[a-z]{2,3}(?:-[a-z]+)*|simple)\s*:[^\[\]|\n]*\]\]`)
	reMediaTarget     = regexp.MustCompile(`(?i)^[^\[\]|\n]*:[^\[\]|\n]*\.(?:jpe?g|png|gif|svg|webp|tiff?|bmp|xcf|ogg|oga|ogv|mp3|mp4|wav|flac|webm|pdf|djvu)\s*$`)
	reMagicWord       = regexp.MustCompile(`__[\p{L}\p{N}]+__`)
	reEntity          = regexp.MustCompile(`&(?:[a-zA-Z][a-zA-Z0-9]*|#[0-9]+|#[xX][0-9a-fA-F]+);`)
	reOpaqueBlocks    = regexp.MustCompile(`(?is)<(gallery|timeline|syntaxhighlight|source|score|graph|mapframe|maplink|imagemap)\b[^>]*>.*?</(gallery|timeline|syntaxhighlight|source|score|graph|mapframe|maplink|imagemap)\s*>`)
	reTableOpen       = regexp.MustCompile(`(?m)^\s*\{\|.*$`)
	reTableRow        = regexp.MustCompile(`(?m)^\s*\|-.*$`)
	reTableClose      = regexp.MustCompile(`(?m)^\s*\|\}.*$`)
	reCellAttrs       = regexp.MustCompile(`(?m)^([!|]{1,2})[^|\n]*?=[^|\n]*?\|([^|\n]|$)`)
	reInlineCellAttrs = regexp.MustCompile(`(?:\|\||!!)[^|\n]*?=[^|\n]*?\|([^|\n]|$)`)
	reURL             = regexp.MustCompile(`(?i)(?:https?:)?//\S+|\bwww\.[^\s|\]]+`)
	// Only a tag-like "<": "x < y and z > w" keeps its words.
	reHTMLTag     = regexp.MustCompile(`</?[a-zA-Z!][^>]*>`)
	reHeading     = regexp.MustCompile(`(?m)^==+.*==+[ \t]*$`)
	reListMarker  = regexp.MustCompile(`(?m)^[;:*#]+`)
	rePunctuation = regexp.MustCompile(`[।॥\.,\?\!\(\)\[\]\{\}:;=\-_\|"«»“”‘’…、。！？，]`)
	reRefTag      = regexp.MustCompile(`(?i)<ref[\s/>]`)
	// [[Target|Label]] shows only Label; the punctuation pass would count both.
	rePipedLink = regexp.MustCompile(`\[\[[^\[\]|\n]*\|([^\[\]\n]*)\]\]`)
)

// StripTemplates removes every {{...}} call, contents and all, nesting included,
// using a balanced scanner to avoid regex backtracking or swallowing broken markup.
func StripTemplates(text string) string {
	if text == "" {
		return ""
	}

	type span struct {
		start int
		end   int
	}

	var spans []span
	depth := 0
	start := 0
	i := 0
	length := len(text)

	for i < length-1 {
		pair := text[i : i+2]
		if pair == "{{" {
			if depth == 0 {
				start = i
			}
			depth++
			i += 2
			continue
		}
		if pair == "}}" && depth > 0 {
			depth--
			i += 2
			if depth == 0 {
				spans = append(spans, span{start: start, end: i})
			}
			continue
		}
		i++
	}

	if len(spans) == 0 {
		return text
	}

	var sb strings.Builder
	cursor := 0
	for _, s := range spans {
		sb.WriteString(text[cursor:s.start])
		sb.WriteString(" ") // Space prevents adjacent words from merging
		cursor = s.end
	}
	sb.WriteString(text[cursor:])
	return sb.String()
}

// stripMediaLinks removes [[File:x.jpg|thumb|caption]] links whole. The
// caption may itself hold links ([[File:x.jpg|thumb|A [[Dhaka]] street]]),
// so the closing ]] is found by counting nesting, not by a regex.
func stripMediaLinks(text string) string {
	var sb strings.Builder
	cursor := 0
	for i := 0; i+1 < len(text); {
		if text[i:i+2] != "[[" {
			i++
			continue
		}
		j := linkEnd(text, i)
		if j < 0 {
			break // unclosed: leave the rest as it is
		}
		target := text[i+2 : j-2]
		if k := strings.IndexByte(target, '|'); k >= 0 {
			target = target[:k]
		}
		if reMediaTarget.MatchString(target) {
			sb.WriteString(text[cursor:i])
			sb.WriteString(" ")
			cursor = j
			i = j
		} else {
			i += 2
		}
	}
	return sb.String() + text[cursor:]
}

// linkEnd returns the index just past the ]] that closes the [[ at i, or -1.
func linkEnd(text string, i int) int {
	depth := 0
	for j := i; j+1 < len(text); {
		switch text[j : j+2] {
		case "[[":
			depth++
			j += 2
		case "]]":
			depth--
			j += 2
			if depth == 0 {
				return j
			}
		default:
			j++
		}
	}
	return -1
}

// CleanWikitext cleans raw wikitext into plain prose suitable for accurate word counting.
func CleanWikitext(raw string) string {
	if raw == "" {
		return ""
	}

	text := reComments.ReplaceAllString(raw, "")
	text = reMath.ReplaceAllString(text, " ")
	text = reReferences.ReplaceAllString(text, " ")
	text = reRefSelf.ReplaceAllString(text, " ")
	text = reRefPaired.ReplaceAllString(text, " ")
	text = reRefStray.ReplaceAllString(text, " ")
	text = reOpaqueBlocks.ReplaceAllString(text, " ")
	text = reNamespacedLinkLine.ReplaceAllString(text, "")
	text = reCategoryLink.ReplaceAllString(text, " ")
	text = reInterlanguage.ReplaceAllString(text, " ")
	text = stripMediaLinks(text)
	text = StripTemplates(text)
	text = rePipedLink.ReplaceAllString(text, "$1")

	// Tables after templates
	text = reTableOpen.ReplaceAllString(text, " ")
	text = reTableRow.ReplaceAllString(text, " ")
	text = reTableClose.ReplaceAllString(text, " ")
	text = reCellAttrs.ReplaceAllString(text, " $2")
	text = reInlineCellAttrs.ReplaceAllString(text, " $1")
	text = reURL.ReplaceAllString(text, " ")
	text = reHTMLTag.ReplaceAllString(text, " ")
	text = reMagicWord.ReplaceAllString(text, " ") // __NOTOC__
	text = reEntity.ReplaceAllString(text, " ")    // &ndash; &nbsp; &#160;

	text = strings.ReplaceAll(text, "'''", "")
	text = strings.ReplaceAll(text, "''", "")

	text = reHeading.ReplaceAllString(text, "")
	text = reListMarker.ReplaceAllString(text, "")

	// Brackets and any remaining pipes become spaces.
	text = rePunctuation.ReplaceAllString(text, " ")

	return text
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

// CountWords cleans raw wikitext and counts valid prose words (whitespace-delimited).
func CountWords(raw string) int {
	cleaned := CleanWikitext(raw)
	tokens := strings.Fields(cleaned)
	words := 0
	for _, t := range tokens {
		if HasWordToken(t) {
			words++
		}
	}
	return words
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
