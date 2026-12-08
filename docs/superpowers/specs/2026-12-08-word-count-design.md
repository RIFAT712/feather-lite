# Word count: count what a translator wrote (design)

Approved by the maintainer on 8 Dec 2026.

## Why

Contest scores and minimum-word rules depend on the word count. Feather,
ztools and ytools gave three different numbers for the same article
(যুবসমাজ ও প্রতিবন্ধিতা: 377 / 955 / 1008), and none of them counts the
same thing as the others. Wikitext regexes cannot see what templates
render (an `{{Episode list}}` table looks like an infobox in wikitext), and
ytools counts the table of contents, glues table cells together and loses
English words.

## Rule (the maintainer's)

Count every word a translator had to write in the wiki's language, wherever
it appears: paragraphs, lists, headings, infobox values, tables, image
captions.

Proposed by Claude and approved:

- Skip text that templates generate: reference markers and lists,
  maintenance banners (`ambox`, `mbox-small`), navigation boxes, hatnotes,
  table of contents, edit-section links, categories, infobox labels and
  headers.
- Skip untranslated text: words made only of digits (years, dates,
  numbers), and Latin-only words on a wiki whose main script is not Latin
  (English left in an English spelling on bnwiki).
- Split correctly: block elements (cells, list items, paragraphs, line
  breaks) separate words; ZWJ/ZWNJ and hyphens stay inside a word.

## Approaches considered

1. **Rendered HTML (`action=parse`)**, chosen: MediaWiki has already
   expanded templates, refs and banners, and the HTML classes say what each
   part is. Costs one more API request per count; the latest revision is
   served from the parser cache.
2. Wikitext regexes (ztools, the old Feather counter): cannot tell what a
   template renders; already disagreed with itself three times.
3. Parsoid HTML (REST `page/html`): richer markup, but a second HTML
   dialect to support and not served the same way on every wiki. Not needed.

## Decisions left to the builder (Claude's calls)

- HTML parsing with `golang.org/x/net/html` (Go team, pure Go, no CGO).
- Main script of a page: the script with the most letters in the counted
  text. Han, Hiragana and Katakana count as one script.
- Languages without spaces (Han, Kana, Thai, Lao, Khmer, Myanmar, Tibetan):
  each letter of those scripts counts as one word. Right for Chinese and
  Japanese by convention; Thai etc. need a dictionary for true words
  (marked `ponytail:` in code, upgrade path: an ICU-style segmenter).
- `action=parse&oldid=<revid>` so words, bytes and refs describe one
  revision. If the parse request fails, the fetch fails (no silent fallback
  to another algorithm).
- Reference counting stays on the wikitext (`wikitext.CountRefs`).
- The ztools port and the wikitext word counter are deleted.
- Running contests are recounted by the existing startup refresh; ended
  contests keep their frozen counts.

## Expected numbers (prototype, 8 Dec 2026 revisions)

| Article | ytools | New |
|---|---|---|
| যুবসমাজ ও প্রতিবন্ধিতা | 1008 | 943 |
| পলাতক খণ্ডাংশ | 518 | 479 |
| অ্যাম্বার ব্রাউন (টিভি সিরিজ) | 372 | 328 |
