# Feather

Feather runs article-writing contests on Wikimedia wikis: participants submit
the articles they wrote, juries review them, and the leaderboard ranks
participants by accepted articles or words. It works on Bengali Wikipedia and
any other Wikimedia wiki, including multi-community campaigns where each
language edition runs its own contest.

- **Live:** https://feather.toolforge.org (Wikimedia Toolforge, tool `feather`)
- **Source:** https://github.com/RIFAT712/feather-lite
- **Licence:** GPL-3.0-or-later

## What it does

- **Submission checks.** When an article is submitted, Feather asks the wiki
  whether it exists, whether it is a redirect or a disambiguation page, who
  created it and when, and how many words, bytes and references it has. Each
  rule (creator, creation window, minimum words/bytes/references, duplicates,
  per-user limit) is checked on its own, and the reason for every rejection
  is shown.
- **Jury review.** A review console with the article preview, wikitext,
  keyboard shortcuts, bulk actions and undo. Articles are spread across juries
  by a scarcity-first balancer, and by default nobody reviews their own
  article.
- **Live word counts.** Feather follows Wikimedia's recent-changes stream and
  recounts an article shortly after every edit while its contest runs.
  Counts freeze when the contest ends.
- **Talk-page templates.** Optional contest templates are added to each
  article's talk page from the editor's own account, at most one edit every
  3 seconds.
- **Statistics.** Daily submissions and judgments, participant standings,
  jury performance.
- **Translations.** All interface text comes from `frontend/src/i18n/*.json`
  and is translated on translatewiki.net.

## How words are counted

Feather counts **the words a writer had to write in the wiki's language**,
wherever they appear on the page. The code is
`backend/internal/wikitext/htmlcount.go`.

### 1. Read the page as readers see it

Feather asks the wiki for the rendered HTML of the revision it counts:

```
https://bn.wikipedia.org/w/api.php?action=parse&oldid=<revision>&prop=text
    &disableeditsection=1&disabletoc=1&disablelimitreport=1&format=json&formatversion=2
```

Raw wikitext is not counted, because what a template shows cannot be known
from its wikitext: `{{Episode list|...}}` renders a table, `{{তথ্যছক ...}}`
an infobox, `{{Unreferenced}}` a banner.

### 2. Keep what the writer wrote, drop what templates generate

| Counted | Not counted |
|---|---|
| Paragraphs | References (`[১]`) and the reference list |
| Headings | Maintenance banners (`ambox`, `mbox-small`) |
| Lists (cast lists, filmographies) | Navigation boxes (`navbox`, `vertical-navbox`) |
| Tables, including tables made by templates | Hatnotes ("আরও দেখুন") |
| Infobox values | Infobox labels and headers ("পরিচালক") |
| Image captions | Table of contents, edit links, categories, styles, scripts |

### 3. Split into words

- Spaces, line breaks and punctuation (`। , ; : ! ? ( ) " “ ” – —` …) end a
  word. So does every block element: text in two table cells or two list items
  is never glued together.
- Hyphens, dots, apostrophes and the joiners ZWJ/ZWNJ stay inside a word:
  `লুনা-মেরি`, `এ.সি.পি.এস.`, `doesn’t` and `র‍্যাব` are one word each.

### 4. Keep only translated words

- A word made only of digits is not counted (`২০২২`, `1608`, `১৫`).
- The page's **main script** is the script with the most letters (vowel signs
  included). On a page whose main script is not Latin, a word written only in
  Latin letters was left untranslated and is not counted (`Amber Brown` on
  bnwiki). On a Latin-script wiki, Latin words count.
- Languages written without spaces between words (Chinese, Japanese, Thai,
  Lao, Khmer, Burmese, Tibetan) count **one word per letter**, the usual
  convention for Chinese and Japanese. For Thai and the others this is a
  character count, not a true word count; that would need a dictionary-based
  word splitter.

### Example

This rendered HTML (a shortened TV-series article) counts **14** words. It is
a test case: `TestCountRenderedWordsReadmeExample`.

```html
<p><b>অ্যাম্বার ব্রাউন</b> একটি টিভি সিরিজ।<sup class="reference">[১]</sup></p>
<table class="infobox">
  <tr><th class="infobox-label">পরিচালক</th><td>বনি হান্ট</td></tr>
</table>
<ul><li>কারসিন রোজ - অ্যাম্বার ব্রাউন</li></ul>
<p>২০২২ সালে Amber Brown মুক্তি পায়।</p>
```

| Text | Words | Why |
|---|---|---|
| `অ্যাম্বার ব্রাউন একটি টিভি সিরিজ` | 5 | paragraph |
| `[১]` | 0 | reference |
| `পরিচালক` | 0 | infobox label |
| `বনি হান্ট` | 2 | infobox value |
| `কারসিন রোজ - অ্যাম্বার ব্রাউন` | 4 | list; a lone `-` is not a word |
| `২০২২` | 0 | digits only |
| `সালে মুক্তি পায়` | 3 | paragraph |
| `Amber Brown` | 0 | untranslated Latin on a Bengali page |
| **Total** | **14** | |

### Compared with other tools

Counts on 8 December 2026. Feather's are the test fixtures in
`backend/internal/wikitext/testdata`.

| Article | ztools | ytools | Feather |
|---|---|---|---|
| যুবসমাজ ও প্রতিবন্ধিতা | 377 | 1008 | 942 |
| পলাতক খণ্ডাংশ | 468 | 518 | 479 |
| অ্যাম্বার ব্রাউন (টিভি সিরিজ) | 316 | 372 | 328 |

- **ztools** counts the wikitext with regular expressions. Its reference
  pattern runs from a short `<ref name="x"/>` to the next `</ref>` and drops
  the text in between, and it counts the field names and values of infoboxes
  and other templates.
- **ytools** counts the rendered page, but it keeps the table of contents
  (headings twice, plus section numbers), glues table cells and list items
  together, counts Bengali digits as words, ignores English words on
  Bengali wikis, and on other wikis splits only on spaces.

References are counted separately, on the wikitext (`wikitext.CountRefs`).
Byte size is the page length MediaWiki reports.

## Architecture

```
backend/                Go API (chi router), port 8080 by default
  cmd/server            entry point; all routes are registered in main.go
  internal/handlers     HTTP endpoints (handlers.go holds most of them)
  internal/mwclient     MediaWiki Action API and OAuth 2.0 client
  internal/wikitext     word counter (htmlcount.go) and reference counter
  internal/livecount    recent-changes watcher that keeps word counts current
  internal/worker       talk-page queue, 1 edit per 3 seconds
  internal/balancer     scarcity-first jury assignment
  internal/database     SQLite (local) and MariaDB (Toolforge) schemas
frontend/               Next.js 16 + React 19 + Tailwind CSS v4
  src/app               pages (server components fetch data, *Client.tsx are interactive)
  src/i18n              en.json, bn.json, qqq.json and other languages
  src/lib/api.ts        browser API client; server-api.ts for server rendering
```

The frontend proxies `/api/*` and `/auth/*` to `localhost:8081`
(`frontend/next.config.ts`). In production `start-toolforge.sh` runs the
compiled backend on 8081 and Next.js on 8000 in one container.

## Running locally

Requirements: Go (see `backend/go.mod`), Node.js and pnpm.

```powershell
# Backend on 8081, so the Next.js proxy finds it. SQLite file feather.db by default.
cd backend
$env:PORT="8081"; go run ./cmd/server

# Frontend on http://localhost:3000
cd frontend
pnpm install
pnpm dev
```

Without Wikimedia OAuth credentials, sign in locally with
`http://localhost:3000/auth/dev-login?username=YourName&role=owner` (roles:
`owner`, `admin`, `participant`). Dev login works only on localhost; see
`AGENTS.md` §5.F.

Main settings (environment variables or `backend/.env`): `PORT`,
`DATABASE_URL`, `DB_TYPE` (`mysql` for MariaDB), `WIKIMEDIA_CLIENT_ID`,
`WIKIMEDIA_CLIENT_SECRET`, `OAUTH_CALLBACK_URL`, `OWNER_USERNAME`,
`SESSION_SECRET`, `FRONTEND_URL`.

## Tests

```powershell
cd backend
go vet ./...
go test -count=1 ./...

cd frontend
node node_modules/typescript/bin/tsc --noEmit --incremental false -p tsconfig.json
```

## Deployment

Feather is deployed on Toolforge from the `main` branch. Toolforge runs the
committed Linux binaries `backend/feather-server-amd64` and
`backend/feather-server-linux`, so rebuild and commit both after every backend
change. The build, backup and restart steps, the database rules and the
architecture invariants are in [AGENTS.md](AGENTS.md).

## Licence

Feather is free software under the GNU General Public License v3.0 or later
([LICENSE](LICENSE)).
