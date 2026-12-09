// Package wikitext counts words and references. Words come from MediaWiki's
// rendered HTML (htmlcount.go); references are counted on the wikitext.
package wikitext

import "regexp"

var (
	reComments = regexp.MustCompile(`(?s)<!--.*?-->`)
	reNowiki   = regexp.MustCompile(`(?is)<nowiki\s*>.*?</nowiki\s*>`)
	reRefTag   = regexp.MustCompile(`(?i)<ref[\s/>]`)
)

// CountRefs counts the number of references (<ref> tags) in raw wikitext.
func CountRefs(raw string) int {
	if raw == "" {
		return 0
	}
	// A ref inside a comment or <nowiki> is not rendered.
	raw = reNowiki.ReplaceAllString(reComments.ReplaceAllString(raw, ""), "")
	return len(reRefTag.FindAllStringIndex(raw, -1))
}
