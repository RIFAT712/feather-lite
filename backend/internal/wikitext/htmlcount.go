package wikitext

import (
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// CountRenderedWords counts the words a translator wrote in a page, from
// MediaWiki's rendered HTML (action=parse). Paragraphs, lists, headings,
// tables, infobox values and captions count. Text that templates generate
// (references, banners, navigation boxes, hatnotes, the table of contents,
// infobox labels) does not, and neither do untranslated words: numbers, and
// Latin-only words on a wiki whose main script is not Latin. See README.md,
// "How words are counted".
func CountRenderedWords(page string) int {
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return 0
	}
	var sb strings.Builder
	collectText(doc, false, &sb)

	tokens := strings.FieldsFunc(sb.String(), isSeparator)
	letters := map[*unicode.RangeTable]int{}
	for _, t := range tokens {
		for _, r := range t {
			if s := scriptOf(r); s != nil {
				letters[s]++
			}
		}
	}
	// Fixed order, so a tie always picks the same script.
	main, best := unicode.Common, letters[unicode.Common]
	for _, s := range scripts {
		if letters[s] > best {
			main, best = s, letters[s]
		}
	}

	words := 0
	for _, t := range tokens {
		words += tokenWords(t, main)
	}
	return words
}

// skipClasses mark text that templates generate rather than the writer.
var skipClasses = map[string]bool{
	"reference": true, "references": true, "reflist": true, "mw-references-wrap": true,
	"ambox": true, "mbox-small": true, "navbox": true, "vertical-navbox": true,
	"hatnote": true, "toc": true, "mw-editsection": true, "catlinks": true,
	"infobox-label": true, "infobox-header": true,
}

// blockTags end a word: text in two cells, list items or paragraphs is never glued.
var blockTags = map[atom.Atom]bool{
	atom.P: true, atom.Div: true, atom.Li: true, atom.Dd: true, atom.Dt: true,
	atom.Td: true, atom.Th: true, atom.Tr: true, atom.Table: true, atom.Br: true,
	atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true,
	atom.Figcaption: true, atom.Caption: true, atom.Ul: true, atom.Ol: true, atom.Dl: true,
	atom.Blockquote: true,
}

func collectText(n *html.Node, inInfobox bool, sb *strings.Builder) {
	if n.Type == html.TextNode {
		sb.WriteString(n.Data)
		return
	}
	if n.Type == html.ElementNode {
		if n.DataAtom == atom.Style || n.DataAtom == atom.Script || isGenerated(n) {
			return
		}
		if inInfobox && n.DataAtom == atom.Th {
			return // infobox labels come from the template
		}
		if n.DataAtom == atom.Table && hasClass(n, "infobox") {
			inInfobox = true
		}
	}
	block := n.Type == html.ElementNode && blockTags[n.DataAtom]
	if block {
		sb.WriteByte(' ')
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		collectText(c, inInfobox, sb)
	}
	if block {
		sb.WriteByte(' ')
	}
}

func isGenerated(n *html.Node) bool {
	for _, a := range n.Attr {
		switch a.Key {
		case "id":
			if a.Val == "toc" {
				return true
			}
		case "class":
			for _, c := range strings.Fields(a.Val) {
				if skipClasses[c] {
					return true
				}
			}
		}
	}
	return false
}

func hasClass(n *html.Node, class string) bool {
	for _, a := range n.Attr {
		if a.Key == "class" {
			for _, c := range strings.Fields(a.Val) {
				if c == class {
					return true
				}
			}
		}
	}
	return false
}

// isSeparator splits words on spaces and punctuation, but keeps hyphens
// (লুনা-মেরি), ZWJ/ZWNJ (র‍্যাব), dots (এ.সি.পি.এস.) and apostrophes
// (doesn’t) inside a word.
func isSeparator(r rune) bool {
	switch r {
	case '-', '.', '\'', '’', '‌', '‍':
		return false
	}
	return unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r)
}

var scripts = []*unicode.RangeTable{
	unicode.Latin, unicode.Bengali, unicode.Devanagari, unicode.Arabic, unicode.Cyrillic,
	unicode.Greek, unicode.Hebrew, unicode.Gurmukhi, unicode.Gujarati, unicode.Oriya,
	unicode.Tamil, unicode.Telugu, unicode.Kannada, unicode.Malayalam, unicode.Sinhala,
	unicode.Armenian, unicode.Georgian, unicode.Ethiopic, unicode.Hangul,
	unicode.Han, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar, unicode.Tibetan,
}

// scriptOf returns the script of a letter or of a vowel sign (Bengali,
// Devanagari and Thai write vowels as combining marks), or nil for anything
// else. Hiragana and Katakana are grouped with Han, so a Japanese page has
// one main script.
func scriptOf(r rune) *unicode.RangeTable {
	mark := unicode.IsMark(r)
	if !unicode.IsLetter(r) && !mark {
		return nil
	}
	if unicode.In(r, unicode.Hiragana, unicode.Katakana) {
		return unicode.Han
	}
	for _, s := range scripts {
		if unicode.Is(s, r) {
			return s
		}
	}
	if mark {
		return nil // a combining mark shared by many scripts (accents)
	}
	return unicode.Common // a letter of another script
}

// noSpaceScripts write words without spaces between them.
// ponytail: each letter counts as one word. Right for Chinese and Japanese
// by convention; Thai, Lao, Khmer and Myanmar need a dictionary segmenter
// (ICU-style) for true word counts.
var noSpaceScripts = map[*unicode.RangeTable]bool{
	unicode.Han: true, unicode.Thai: true, unicode.Lao: true,
	unicode.Khmer: true, unicode.Myanmar: true, unicode.Tibetan: true,
}

// tokenWords is how many words a token adds: 0 when it holds no letter
// (numbers, dates) or is Latin-only on a non-Latin page.
func tokenWords(token string, main *unicode.RangeTable) int {
	spaced, latinOnly := 0, true
	noSpace := 0
	for _, r := range token {
		s := scriptOf(r)
		if s == nil {
			continue
		}
		if s != unicode.Latin {
			latinOnly = false
		}
		if noSpaceScripts[s] {
			if unicode.IsLetter(r) { // a Thai tone mark is not a word
				noSpace++
			}
		} else {
			spaced = 1
		}
	}
	if spaced == 0 && noSpace == 0 {
		return 0
	}
	if latinOnly && main != unicode.Latin {
		return 0
	}
	return spaced + noSpace
}
