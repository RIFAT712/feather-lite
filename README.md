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

References are counted separately, on the wikitext (`wikitext.CountRefs`).
Byte size is the page length MediaWiki reports.

## Architecture

Feather is two processes in one container: a **Next.js** frontend that renders
pages, and a **Go** API that owns all data, talks to Wikimedia and runs the
background jobs. The frontend never touches the database or the wikis
directly.

```mermaid
flowchart LR
    user([Browser])

    subgraph tf["Toolforge webservice container"]
        direction TB
        next["Next.js 16 · :8000<br/>server components + client islands"]
        api["Go API · :8081<br/>chi router · JWT sessions"]
        subgraph bg["Background services (same Go process)"]
            direction TB
            live["livecount<br/>keeps word counts current"]
            queue["talk-page worker<br/>1 edit / 3 s"]
        end
        next -- "/api, /auth (proxy)<br/>SSR fetches" --> api
        api --- bg
    end

    db[("MariaDB · ToolsDB<br/>SQLite in local dev")]
    meta["Meta-Wiki<br/>OAuth 2.0"]
    wikis["Wikimedia wikis<br/>Action API"]
    stream["EventStreams<br/>recentchange"]

    user --> next
    api --> db
    bg --> db
    api -- sign-in --> meta
    api -- "page info, parse,<br/>user rights" --> wikis
    queue -- "talk-page edits<br/>as the user" --> wikis
    stream -- SSE --> live
    live -- "re-parse edited<br/>article" --> wikis
```

### Request path

- **Pages** are Next.js server components. They fetch from the Go API over
  `INTERNAL_API_URL` with `no-store`, render HTML, and hand the data to a
  `*Client.tsx` component as initial state, so pages arrive filled in.
- **Interactions** (submitting, reviewing, settings) go from the browser to
  `/api/*`. Next.js proxies them to the Go API, and React Query keeps the
  screen in sync.
- **Sessions** are an HTTP-only `feather_token` cookie holding a signed JWT.
  `auth.Middleware` reads it on every request; per-contest rights (organizer,
  jury) are checked in the handler against the database.

### What happens when an article is submitted

```mermaid
sequenceDiagram
    autonumber
    participant B as Browser
    participant A as Go API
    participant W as Wiki (Action API)
    participant D as Database
    participant Q as Talk-page worker

    B->>A: POST /api/contests/{code}/submit
    A->>W: page info, first and latest revision
    A->>W: action=parse of the latest revision
    A->>A: run each contest rule on its own<br/>(creator, dates, words, bytes, refs, duplicates, limit)
    A->>D: store accepted articles, assign juries
    A->>D: queue talk-page job
    A-->>B: accepted titles + reason for each rejection
    Q->>W: prepend contest template to Talk: page (≤ 1 edit / 3 s)
```

### Components

| Package | Responsibility |
|---|---|
| `cmd/server` | Wiring: config, database, router, middleware, background services, graceful shutdown |
| `internal/handlers` | HTTP endpoints: contests, submissions, review, juries, stats, chat, admin |
| `internal/auth` | JWT session middleware and claims |
| `internal/mwclient` | MediaWiki Action API and OAuth 2.0 client: page metadata, rendered HTML, rights, edits |
| `internal/wikitext` | Word counter on rendered HTML and reference counter on wikitext |
| `internal/livecount` | Follows EventStreams, recounts tracked articles after edits, follows page moves |
| `internal/worker` | Persistent talk-page queue: rate limit, token refresh, retries, auth holds |
| `internal/balancer` | Scarcity-first assignment of articles to juries |
| `internal/database` | Connection, SQLite and MariaDB schemas, additive migrations |
| `internal/datagen` | Data-generation counter that invalidates cached aggregates |
| `internal/moderator` | Chat moderation: word list, optional external moderation API |
| `cmd/migrate-mysql` | One-off copy of a SQLite database into MariaDB, verified row by row |

### Design decisions

- **One API owns the data.** The frontend has no database access and no
  Wikimedia credentials; every rule and permission is enforced in Go.
- **Built for 50,000+ entries per contest.** Lists use keyset pagination on
  composite indexes, never `OFFSET`; large tables are virtualised in the
  browser.
- **Aggregates are cached, writes invalidate them.** Stats, standings and jury
  stats are computed once per data generation; any write under `/api`, and
  every live recount, bumps the generation.
- **Wikimedia-friendly by construction.** All talk-page edits go through one
  queue at most one edit every 3 seconds, made from the account of the user
  who caused them. Counts read the wiki's own rendered page.
- **Portable SQL, no CGO.** The same queries run on SQLite (pure Go,
  `modernc.org/sqlite`) and MariaDB, so local development needs no database
  server and the binary cross-compiles from any OS.
- **Single static binary in production.** Toolforge runs the committed Linux
  build; `start-toolforge.sh` starts it beside `next start`.

### Repository layout

```
backend/
  cmd/server/          API entry point and route table
  cmd/migrate-mysql/   SQLite → MariaDB migration
  internal/            packages listed above
  feather-server-*     Linux binaries run by Toolforge
frontend/
  src/app/             routes (page.tsx server components, *Client.tsx interactive)
  src/components/      UI primitives and feature components
  src/i18n/            en.json, bn.json, qqq.json and translatewiki languages
  src/lib/             api.ts (browser), server-api.ts (SSR)
scripts/backup/        hourly MariaDB backup job
start-toolforge.sh     container entry point
```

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
