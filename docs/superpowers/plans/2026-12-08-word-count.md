# Rendered-HTML Word Count Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Count the words a translator wrote, from MediaWiki's rendered HTML, in every language.

**Architecture:** A pure function `wikitext.CountRenderedWords(html string) int` walks the parsed HTML, skips generated parts, splits text into words and keeps only translated words. `mwclient.FetchLatestPageMetrics` fetches `action=parse&oldid=<revid>` and uses it; every caller (submission, live counts, discussions) goes through that function.

**Tech Stack:** Go 1.27, `golang.org/x/net/html` (new, pure Go), MediaWiki Action API.

**Spec:** `docs/superpowers/specs/2026-12-08-word-count-design.md`

## Global Constraints

- No CGO. Only new module: `golang.org/x/net`.
- Never silently fall back to another counting algorithm: a failed parse request is an error.
- Backend change is live only after both Linux binaries are rebuilt and committed (AGENTS.md §4).
- Every user-facing doc says "Feather", never "Feather 2.0".

## Review Focus

- Page with no content (empty parse text): count 0, no panic. Test in Task 1.
- Nested generated parts (a navbox inside a table, a reference inside an infobox value): skipped once, their siblings kept. Test in Task 1.
- Bengali with ZWJ (`র‍্যাব`) and a hyphenated name (`লুনা-মেরি`): one word each. Test in Task 1.
- English wiki page: Latin words count, digits do not. Test in Task 1.
- Fake wiki in handler tests answers `action=parse`, so submissions still pass. Task 2.

---

### Task 1: `CountRenderedWords`

**Files:**
- Create: `backend/internal/wikitext/htmlcount.go`, `backend/internal/wikitext/htmlcount_test.go`
- Modify: `backend/internal/wikitext/wikitext.go` (delete `CleanWikitext`, `CountWords`, the ztools regexes; keep `CountRefs`, `HasWordToken`, `CountPlaintextWords`, `IsScriptioContinua`), `backend/internal/wikitext/wikitext_test.go` (drop the ztools test), `backend/go.mod`, `backend/go.sum`

**Interfaces:**
- Produces: `func CountRenderedWords(html string) int`

- [ ] **Step 1: Write the failing tests** in `htmlcount_test.go`, table-driven, `TestCountRenderedWords`:
  - `<p>ঢাকা বাংলাদেশের রাজধানী।</p>` → 3
  - `<p>ঢাকা<sup class="reference">[১]</sup> শহর</p><div class="reflist"><ol class="references"><li>সূত্র বই</li></ol></div>` → 2
  - `<table class="infobox"><tr><th class="infobox-label">পরিচালক</th><td class="infobox-data">জেরেমি পোদেসওয়া</td></tr></table>` → 2
  - `<table><tr><td>প্রথম</td><td>দ্বিতীয়</td></tr></table>` → 2 (cells not glued)
  - `<ul><li>কারসিন রোজ - অ্যাম্বার ব্রাউন</li><li>লুনা-মেরি কাটিচ</li></ul>` → 6
  - `<p>র‍্যাব ও পুলিশ</p>` → 3
  - `<p>২০২২ সালে Amber Brown মুক্তি পায় ১৫ জুলাই</p>` → 4 (digits and Latin skipped on a Bengali page)
  - `<p>Dhaka is the capital, founded in 1608.</p>` → 6
  - generated parts each with Bengali text inside, all → 0: `table.ambox`, `.mbox-small`, `.navbox`, `.vertical-navbox`, `.hatnote`, `#toc`, `.toc`, `.mw-editsection`, `.catlinks`, `style`, `script`
  - `<figure><img><figcaption>নদীর দৃশ্য</figcaption></figure>` → 2
  - `<p>東京は日本の首都</p>` → 8 (each Han/Kana letter is a word)
  - `""` → 0
  - and `TestCountRenderedWordsFixtures`: the three bnwiki pages saved from `action=parse&oldid=<revid>` into `testdata/*.html`, expected 943, 479, 328 (the prototype numbers in the spec; if Go differs, find which rule disagrees before changing the expectation).

- [ ] **Step 2:** `go test -count=1 ./internal/wikitext -run TestCountRenderedWords` → FAIL (undefined).

- [ ] **Step 3: Implement** with `html.Parse` on the fragment. Skip an element and its subtree when its tag is `style`/`script` or its class list contains any of: `reference`, `references`, `reflist`, `mw-references-wrap`, `ambox`, `mbox-small`, `navbox`, `vertical-navbox`, `hatnote`, `toc`, `mw-editsection`, `catlinks`, `infobox-label`, `infobox-header`, or its id is `toc`; also skip `th` inside a `table.infobox`. Write a space before and after every block element (`p div li dd dt td th tr table h1-h6 br figcaption caption ul ol dl blockquote`). Tokens: split on Unicode space and punctuation except `-`, ZWJ U+200D, ZWNJ U+200C. Per token, the script of its letters (`unicode.In` over Bengali, Devanagari, Arabic, Cyrillic, Latin, Han+Hiragana+Katakana, Thai, …; otherwise "other"). Main script = the script with most letters across all tokens. A token counts when it has a letter, and is not Latin-only while the main script is not Latin. Letters of Han, Hiragana, Katakana, Thai, Lao, Khmer, Myanmar, Tibetan count one word each (`// ponytail:` comment: Thai/Lao/Khmer/Myanmar need a dictionary segmenter for true words). Add `golang.org/x/net` with `go get golang.org/x/net/html`.

- [ ] **Step 4:** `go test -count=1 ./internal/wikitext` → PASS.

- [ ] **Step 5: Commit** `feat(wordcount): count translated words from rendered HTML`.

### Task 2: Use it in `mwclient`

**Files:**
- Modify: `backend/internal/mwclient/mwclient.go` (`fetchPageRevision`, `FetchLatestPageMetrics`), `backend/internal/handlers/submit_talk_test.go` (fake wiki), new test in `backend/internal/mwclient/wordcount_test.go`

**Interfaces:**
- Consumes: `wikitext.CountRenderedWords(html string) int`
- Produces: `PageInfo.WordCount` from rendered HTML in `FetchLatestPageMetrics`; `fetchRenderedWordCount(wikiURL string, revID int64) (int, error)`.

- [ ] **Step 1: Failing test** `TestFetchLatestPageMetricsCountsRenderedHTML`: an `httptest` wiki answering `action=query` with one revision (`revid` 42, wikitext `{{x}}`) and `action=parse` (asserting `oldid=42`) with `{"parse":{"text":"<p>এক দুই তিন</p>"}}`; expect `WordCount == 3`. Second case: parse answers HTTP 500 → `FetchLatestPageMetrics` returns an error.
- [ ] **Step 2:** `go test -count=1 ./internal/mwclient -run TestFetchLatestPageMetrics` → FAIL.
- [ ] **Step 3: Implement.** Add `ids` to `rvprop` and `RevID int64 \`json:"revid"\`` to the revision struct. `fetchPageRevision` no longer counts words; `FetchLatestPageMetrics` calls `fetchRenderedWordCount` (`action=parse&oldid=&prop=text&disableeditsection=1&disabletoc=1&disablelimitreport=1&formatversion=2`, same User-Agent/client and error handling as `fetchPageRevision`) and sets `WordCount`. Update the submit-test fake wiki to answer `action=parse` with `<p>one two three four five</p>`.
- [ ] **Step 4:** `go vet ./... && go test -count=1 ./...` → all PASS.
- [ ] **Step 5: Commit** `feat(wordcount): fetch rendered HTML for word counts`.

### Task 3: Docs, binaries, push

**Files:**
- Modify: `README.md` (rewrite), `AGENTS.md` §5.C word-count bullet and §Q, `backend/feather-server-amd64`, `backend/feather-server-linux`

- [ ] **Step 1: README rewrite:** what Feather is, features, a "How words are counted" section (rule, what is skipped and why, script handling, worked example: the পলাতক খণ্ডাংশ breakdown table and a small HTML → count example), architecture, local run (backend `PORT=8081`, frontend 3000, dev-login), tests, deployment pointer to AGENTS.md, license. Only facts checked against the code.
- [ ] **Step 2: AGENTS.md:** replace the ztools bullet with the new rule and file names.
- [ ] **Step 3:** rebuild both Linux binaries (AGENTS.md §4), `go test -count=1 ./...` → PASS.
- [ ] **Step 4: Commit and push `main`**, confirm `l10n` sync.
