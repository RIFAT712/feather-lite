<div align="center">

# Feather

**Article-writing contests for Wikimedia wikis: submit, judge, rank.**

[![Live on Toolforge](https://img.shields.io/badge/live-feather.toolforge.org-36c?logo=wikimedia-commons&logoColor=white)](https://feather.toolforge.org)
[![License: GPL v3+](https://img.shields.io/badge/license-GPL--3.0--or--later-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)](backend/go.mod)
[![Next.js](https://img.shields.io/badge/Next.js-16-000?logo=next.js)](frontend/package.json)
[![Translated on translatewiki.net](https://img.shields.io/badge/i18n-translatewiki.net-0063bf)](https://translatewiki.net)

[Live site](https://feather.toolforge.org) · [How words are counted](#how-words-are-counted) · [Run it locally](#running-locally) · [Maintainer guide](AGENTS.md)

</div>

---

Feather is the contest platform used on Bengali Wikipedia and other Wikimedia
wikis. Participants submit the articles they wrote, juries review them, and
the leaderboard ranks participants by accepted articles or by words. A
multi-community campaign lets each language edition run its own contest under
one umbrella.

It is built as a successor to Wikimedia Fountain and is designed for contests
with tens of thousands of entries: keyset pagination everywhere, virtualised
tables, and a review console that keeps up with a jury working from the
keyboard.

## Contents

- [Features](#features)
- [How words are counted](#how-words-are-counted)
- [Architecture](#architecture)
- [Running locally](#running-locally)
- [Configuration](#configuration)
- [Tests](#tests)
- [Deployment](#deployment)
- [Contributing and translations](#contributing-and-translations)
- [Licence](#licence)

## Features

**For participants**

- **Checked submissions.** Feather asks the wiki whether each article exists,
  is a redirect or a disambiguation page, who created it and when, and how many
  words, bytes and references it has. Every rule (creator, creation window,
  minimum words/bytes/references, duplicates, per-user limit) is checked on its
  own, and the reason for each rejection is shown.
- **Live word counts.** Feather follows Wikimedia's recent-changes stream and
  recounts an article about 20 seconds after each edit while the contest runs.
  Moved pages are followed; counts freeze when the contest ends.

**For juries**

- **Review console.** Article preview, raw wikitext, diffs, keyboard shortcuts
  (`A` accept, `R` reject, `S` skip, `U` undo, …), bulk actions and an undo
  toast, on desktop and mobile.
- **Fair assignment.** A scarcity-first balancer spreads articles across
  juries, and nobody reviews their own article unless the contest allows it.

**For organizers**

- **Talk-page templates.** Contest templates are added to each article's talk
  page from the editor's own account, at most one edit every 3 seconds, with a
  queue monitor to retry or backfill.
- **Statistics.** Daily submissions and judgments, cumulative growth,
  participant standings and jury performance.
- **Campaigns.** One umbrella campaign with a contest per community, each with
  its own rules, juries and leaderboard.

**For everyone**

- **Wikimedia sign-in** with OAuth 2.0; global and local admin rights are
  recognised automatically.
- **Every language.** All interface text lives in `frontend/src/i18n/*.json`
  and is translated by volunteers on translatewiki.net.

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

```mermaid
flowchart LR
    U[Browser] --> N[Next.js 16<br/>server + client components]
    N -- "/api, /auth" --> G[Go API<br/>chi router]
    G --> DB[(MariaDB on ToolsDB<br/>SQLite locally)]
    G -- "Action API, OAuth 2.0" --> W[Wikimedia wikis]
    S[EventStreams<br/>recent changes] --> L[livecount] --> DB
    Q[talk-page worker<br/>1 edit / 3 s] --> W
```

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
# Backend on 8081, so the Next.js proxy finds it. Uses the SQLite file feather.db by default.
cd backend
$env:PORT="8081"; go run ./cmd/server

# Frontend on http://localhost:3000
cd frontend
pnpm install
pnpm dev
```

Without Wikimedia OAuth credentials, sign in locally with
`http://localhost:3000/auth/dev-login?username=YourName&role=owner` (roles:
`owner`, `admin`, `participant`). Dev login is only enabled on localhost; see
[AGENTS.md §5.F](AGENTS.md).

## Configuration

Set these as environment variables or in `backend/.env`.

| Variable | Purpose |
|---|---|
| `PORT` | API port (default `8080`; use `8081` behind the Next.js dev server) |
| `DATABASE_URL` | SQLite file path (local default `feather.db`) |
| `DB_TYPE` | `mysql` to use MariaDB instead of SQLite |
| `WIKIMEDIA_CLIENT_ID`, `WIKIMEDIA_CLIENT_SECRET` | OAuth 2.0 consumer on Meta-Wiki |
| `OAUTH_CALLBACK_URL` | OAuth redirect URL |
| `OWNER_USERNAME` | Wikimedia username of the platform owner |
| `SESSION_SECRET` | Key that signs session tokens |
| `FRONTEND_URL` | Public URL of the frontend |

## Tests

```powershell
cd backend
go vet ./...
go test -count=1 ./...

cd frontend
node node_modules/typescript/bin/tsc --noEmit --incremental false -p tsconfig.json
```

The word counter is tested against real bnwiki pages in
`backend/internal/wikitext/testdata`.

## Deployment

Feather runs on [Wikimedia Toolforge](https://toolforge.org) (tool `feather`)
and is deployed from the `main` branch. Toolforge runs the committed Linux
binaries `backend/feather-server-amd64` and `backend/feather-server-linux`, so
rebuild and commit both after every backend change. The build, backup and
restart steps, the database rules and the architecture invariants are in
[AGENTS.md](AGENTS.md).

## Contributing and translations

- Bug reports and pull requests are welcome on
  [GitHub](https://github.com/RIFAT712/feather-lite/issues).
- Read [AGENTS.md](AGENTS.md) before changing code: it lists the rules the
  codebase depends on (database portability, rate limits, roles, i18n).
- Interface text is never hard-coded. Add new messages to `en.json`, `bn.json`
  and `qqq.json` together; other languages are translated on
  [translatewiki.net](https://translatewiki.net).

## Licence

Feather is free software under the GNU General Public License v3.0 or later
([LICENSE](LICENSE)).
