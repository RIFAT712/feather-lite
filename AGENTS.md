# AGENTS.md — Feather

Welcome to **Feather** (`feather-lite`). This document outlines the system architecture, design invariants, operational workflows, and engineering guardrails for AI coding agents and human developers working in this repository.

---

## 1. Project Overview & Mission

**Feather** is an enterprise-grade, high-throughput Wiki Article Contest Management and Judging Platform built from scratch for **Wikimedia** projects (Bengali Wikipedia, English Wikipedia, Wiktionary, Commons, Wikisource, and sister wikis). It is engineered as a modern, high-performance, and user-friendly successor to Wikimedia Fountain.

### Primary Scale & Performance Target
* **50,000+ entries** per contest.
* **Sub-millisecond query response times** using composite indexes and cursor-based keyset pagination.
* **60 FPS zero-lag UI** using viewport virtualization (`@tanstack/react-virtual`).
* **Strict Wikimedia compliance**: 1 edit per 3 seconds rate-limiting, OAuth 2.0 token security, and accurate Bengali/multi-script Unicode word counting.
* **Unified Branding**: Always brand as **Feather** (never "Feather 2.0").

---

## 2. Repository Structure

```
├── backend/                       # Go REST API service
│   ├── cmd/
│   │   ├── server/main.go         # Entry point, Chi router, CORS, graceful shutdown
│   │   └── benchmark/main.go      # 50,000+ article benchmark & performance suite
│   ├── internal/
│   │   ├── auth/                  # JWT auth middleware, claims, global steward/admin detection
│   │   ├── balancer/              # Scarcity-first jury assignment algorithm
│   │   ├── config/                # Environment configuration loader (.env)
│   │   ├── database/              # Pure-Go SQLite WAL & MariaDB engine (schema.sql)
│   │   ├── handlers/              # Chi HTTP endpoints (auth, contests, articles, review, admin)
│   │   ├── models/                # Domain models, DTOs, and KeysetPaginationResult
│   │   ├── mwclient/              # Real MediaWiki Action API & OAuth 2.0 client
│   │   ├── livecount/             # EventStreams watcher: keeps word/byte counts current
│   │   ├── wikitext/              # Word counter (rendered HTML) and reference counter
│   │   └── worker/                # Throttled talk-page queue worker (1 edit / 3s)
│   ├── go.mod                     # Go module definitions
│   └── go.sum
│
├── frontend/                      # Next.js 16 + React 19 + Tailwind CSS v4 application
│   ├── src/
│   │   ├── app/                   # App Router pages and API routes
│   │   │   ├── layout.tsx         # Root layout with Navbar, Footer, and Query Provider
│   │   │   ├── page.tsx           # Active contests portal
│   │   │   ├── admin/             # Platform admin management portal
│   │   │   ├── license/           # Open source GPL-3.0 & CC BY-SA 4.0 license page
│   │   │   ├── users/             # User profiles & global activity
│   │   │   ├── contests/[code]/   # Contest dashboard & tabs (Articles, Leaderboard, Rules)
│   │   │   │   ├── jury/          # Jury stats hub & queue redistribution
│   │   │   │   ├── review/        # Split-pane review queue, keyboard shortcuts, diffs
│   │   │   │   ├── submit/        # Multi-check article submission modal
│   │   │   │   └── users/[user]/  # Contest-specific user contribution view
│   │   │   └── contests/new/      # Contest creation wizard
│   │   ├── components/
│   │   │   ├── contests/          # WikiSelector, TimezoneSelector
│   │   │   ├── icons/             # CodexIcons (Wikimedia design system icons)
│   │   │   ├── layout/            # Navbar, Footer, LanguageSwitcher
│   │   │   ├── users/             # UserBadge (role badges: Owner, Admin, Jury, Participant)
│   │   │   └── ui/                # Base-UI / shadcn primitives (Button, Card, Dialog, Table, etc.)
│   │   ├── i18n/                  # Translatewiki-compliant i18n (bn.json, en.json, qqq.json, etc.)
│   │   └── lib/                   # API client (api.ts), time helpers, wikis database
│   ├── package.json               # Dependencies and scripts
│   └── tsconfig.json
│
├── LICENSE                        # GNU General Public License v3.0 (GPL-3.0-or-later)
├── AGENTS.md                      # This guide for AI agents & developers
└── README.md                      # Public project documentation
```

---

## 3. Tech Stack & Dependencies

| Layer | Technology | Details / Rationale |
|---|---|---|
| **Backend Language** | Go 1.27 (see `go.mod`) | Compiled, low memory, high concurrency |
| **HTTP Router** | `go-chi/chi/v5` | Lightweight, idiomatic standard `net/http` compatibility |
| **Database Engine** | `modernc.org/sqlite` | **Zero CGO** SQLite with WAL mode for local dev; MariaDB driver for Toolforge |
| **Auth** | Wikimedia OAuth 2.0 + `golang-jwt/jwt/v5` | Secure HTTP-only `feather_token` cookie, Steward/Admin detection |
| **Frontend Framework** | Next.js 16.4+ (App Router) + React 19 | Server & Client components, modern web architecture |
| **Styling** | Tailwind CSS v4 + Base-UI / `shadcn` | Clean, modern, accessible interface |
| **State & Data Fetching** | `@tanstack/react-query` | Dynamic caching, invalidation, background revalidation |
| **Virtualization** | `@tanstack/react-virtual` | 60 FPS rendering for 50,000+ article tables |
| **Internationalization** | Custom Context + Translatewiki format | Synchronous `bn.json`, `en.json`, and `qqq.json` |

---

## 4. Development & Deployment Workflow

### Backend Commands (`backend/`)
```powershell
# Run the Go backend server (port 8080)
cd "backend"
go run ./cmd/server

# Run unit tests (balancer, wikitext, worker, etc.)
go test ./...

# Build Windows local binary
go build -o feather-server.exe ./cmd/server

# IMPORTANT: Compile Linux amd64 binaries for Toolforge deployment
# Whenever any backend Go code, models, or routes change, recompile both:
$env:CGO_ENABLED="0"; $env:GOOS="linux"; $env:GOARCH="amd64"
go build -ldflags="-s -w" -o feather-server-amd64 ./cmd/server
cp feather-server-amd64 feather-server-linux
```

### Frontend Commands (`frontend/`)
```powershell
# Install dependencies (use pnpm)
cd "frontend"
pnpm install

# Start development server (port 3000)
pnpm dev

# Typecheck source code
pnpm exec tsc --noEmit --incremental false

# Build production bundle
pnpm build
```

### Wikimedia Toolforge Deployment
Feather is deployed to Wikimedia Cloud Services (Toolforge) under tool `feather` (`become feather`; `feather-lite.toolforge.org` redirects to it).
* **Live Toolforge URL**: `https://feather.toolforge.org`
* **Source Repository**: `https://github.com/RIFAT712/feather-lite.git` (`main` branch)
* **Production database**: since 1 Dec 2026 **MariaDB on ToolsDB**, database `s57924__feather_lite`, selected by the envvars `DB_TYPE=mysql` and `MYSQL_DATABASE=s57924__feather_lite`. The DSN is built from `TOOL_TOOLSDB_USER`/`TOOL_TOOLSDB_PASSWORD` (`config.mysqlDSN`). The previous SQLite file `/data/project/feather/feather.db` (last written 1 Dec 11:46 UTC) and `backup/pre-mariadb-20261201-1159/` are kept as the rollback: `toolforge webservice stop`, `toolforge envvars delete DB_TYPE`, `toolforge webservice buildservice start --mount=all` (writes made after the cutover exist only in MariaDB). Local development still defaults to SQLite.
* **Schema changes** must be additive, and must be made in **both** `schema.sql` (SQLite, plus a guarded `ALTER TABLE` in `database.Connect`) and `schema_mysql.sql` (MariaDB). In MariaDB mode a failing schema statement stops startup.
* **Backups** (`scripts/backup/`, see its README): the scheduled Toolforge job `feather-db-backup` (image `mariadb`, minute 17 of every hour, emails maintainers on failure) dumps the MariaDB database:
  * to `~/backup/mariadb/` on Toolforge (plain gzip, mode 0700; 48 h of hourly dumps, then daily for 30 days);
  * to the Google Drive folder "Database backup" (2026 WikiConnect shared drive), **AES-256 encrypted** because the dump holds users' OAuth tokens. The Drive copy goes into 24 hourly + 31 daily slot files that are overwritten, because Contributors cannot delete files on a shared drive.
  * Secrets are in `~/.secrets/` (0700; files 0400): `backup.key` and `drive_token.json` (OAuth, scope `drive.file`). Never commit, print or widen their permissions.
  * A restore from Drive was verified on 1 Dec 2026: byte-identical to the Toolforge dump, with matching row counts and checksums.
* **Data migration tool**: `cmd/migrate-mysql` copies a SQLite snapshot into MariaDB and verifies it by row counts and per-row checksums. Run it only on a copy of the database files taken while the webservice is stopped.
* **Toolforge envvars** (`toolforge envvars list`): `DATABASE_URL`, `OAUTH_CALLBACK_URL`, `OWNER_USERNAME`, `SESSION_SECRET`, `WIKIMEDIA_CLIENT_ID`, `WIKIMEDIA_CLIENT_SECRET`, plus ToolsDB/replica credentials.
* **Toolforge Build & Deploy** (run as `tools.feather` after `become feather`):
  ```bash
  # 1. Build from GitHub main (the site keeps running meanwhile)
  toolforge build start https://github.com/RIFAT712/feather-lite.git
  toolforge build logs

  # 2. Stop, back up the MariaDB database, start. Use stop + start, never `restart`:
  #    the deployment is RollingUpdate, so `restart` runs the old and new pod side by side.
  #    The bastion has no mariadb-dump: run the backup script as a one-off job in the
  #    mariadb image, and start again only if it succeeded.
  toolforge webservice stop && until [ -z "$(kubectl get pods --no-headers 2>/dev/null | grep -v backup)" ]; do sleep 2; done
  toolforge jobs run feather-predeploy-backup --image mariadb --mount all --wait \
    --command "$HOME/backup-tool/feather_backup.sh" && ls -la ~/backup/mariadb | tail -2 \
    && toolforge webservice buildservice start --mount=all

  # 2. Verify startup and diagnose requests
  toolforge webservice logs | grep -E "DB\]|LiveCount|TalkQueueWorker|listening|panic"
  toolforge webservice logs | grep -a "/submit" | tail -20      # status code per submit request
  toolforge webservice logs | grep -a "\[Submit\]" | tail -20    # why titles were rejected
  ```
* Remember: Toolforge runs the committed `backend/feather-server-amd64` binary. A backend change is not live until both Linux binaries are rebuilt, committed, pushed and the build/restart above is done.

---

## 5. Architectural Guardrails & Invariants

All agents modifying code in this repository must uphold the following rules:

### A. Zero CGO Requirement
* The Go backend **MUST NOT** require CGO. Always use `modernc.org/sqlite` for local SQLite development.
* Do not introduce packages that depend on gcc/CGO compilers (e.g., `mattn/go-sqlite3` is prohibited).

### B. Keyset Cursor Pagination (O(1) at 50,000+ Rows)
* **NEVER use SQL `OFFSET` pagination** for articles, reviews, or log queries.
* Always use cursor-based keyset pagination:
  ```sql
  SELECT ... FROM articles
  WHERE contest_id = ? AND id < ?
  ORDER BY id DESC LIMIT ?;
  ```
* Leverage the composite indexes defined in `schema.sql`:
  * `idx_articles_contest_keyset ON articles(contest_id, id DESC)`
  * `idx_articles_contest_status ON articles(contest_id, status, id DESC)`
  * `idx_articles_jury_queue ON articles(contest_id, assigned_to_id, status, id DESC)`

### C. Wikimedia API & Rate-Limiting Guardrails
* **Talk Page Edit Throttle:** Wikimedia policy strictly requires bot edits to be throttled. All talk-page notification jobs MUST pass through `worker.TalkQueueWorker` (1 edit per 3 seconds max). The worker wakes immediately on `Notify()`, and the 3-second gap is enforced at the edit itself (`waitForRateLimit` / `markEditAttempted`). See section M for the queue's other invariants.
* **Edit Summary Standard:**
  * Clean single-link attribution: `[[:m:Feather|Feather]]` in English; the link target stays `m:Feather`, but the display text after the pipe is localized per wiki language (e.g. `[[:m:Feather|ফেদার]]` in Bengali). See `GetTalkEditSummary`.
  * Localized by target wiki language (e.g., Bengali for `bnwiki`, English default for others).
  * Do not duplicate the tool name in edit summaries.
* **Real MediaWiki API Integration:**
  * Use real MediaWiki Action API endpoints (`action=query&prop=info|revisions`, `action=parse`, `action=compare`).
  * Never introduce fake mocked responses into production paths.
* **Word counting** (since 8 Dec 2026; rules in README "How words are counted", design in `docs/superpowers/specs/2026-12-08-word-count-design.md`): `wikitext.CountRenderedWords` counts the words a writer wrote in the wiki's language, from the rendered HTML of the counted revision (`mwclient.FetchLatestPageMetrics` → `action=parse&oldid=`). Never count words on raw wikitext again: templates (`{{Episode list}}`, infoboxes, banners) can only be classified after rendering.
  * Counted: paragraphs, headings, lists, tables, infobox values, captions. Not counted: references, banners, navboxes, hatnotes, TOC, infobox labels/headers, digit-only words, Latin-only words on a non-Latin page. Han/Kana/Thai/Lao/Khmer/Myanmar/Tibetan count one word per letter.
  * A failed `action=parse` is an error, never a fallback count. References are still counted on the wikitext (`wikitext.CountRefs`).
  * `backend/internal/wikitext/testdata` holds three real bnwiki pages with their expected counts; a rule change that moves them needs a reason in the commit.

### D. Jury Load Balancing & Review Workflow
* **Feather Review Console (`/contests/[code]/review`):**
  * Started as a port of Feather v1 (`ReviewQueue.vue`); since 20 Dec 2026 it follows the site design instead (the 1:1-port rule is retired). Every `--rq-*` variable in `ReviewQueue.css` is a site token: no hex values, no per-theme blocks, no `rq-theme-*` class, so light/dark and the colour themes apply as on every other page. It uses the site's type (sans title, 12px floor), radius, `--elev-*` shadows, field style and underline tabs. The folder is covered by `check:colors` (only `wikiPreviewHelper.ts`, injected into the sandboxed preview iframe, is exempt).
  * Icons come from `@wikimedia/codex-icons` through `<CdxIcon />` (inline SVG); the Codex stylesheet is not loaded.
  * Desktop features: the queue is closed by default and opens **over** the article (`Q` or the header's `≡ N` button) with a scrim, closing after a pick; the pin button keeps it as a resizable side rail (`review_queue_pinned`, `--rq-panel-w` 260–640px, default 340px). Queue tabs (`Queue`, `My decisions`: the jury's judged articles, where a decision can be reopened and changed), search filtering with diacritic normalization, bulk selection with shift-click ranges, sandboxed Wikipedia preview iframe with `LIGHT_CSS`, `COLLAPSIBLE_JS` and `KEY_FORWARD_JS`, split-pane raw wikitext with copy-to-clipboard, flow progress (`X of Y judged · Z%`), and an 8-second undo toast (`UNDO_WINDOW_MS`).
  * **Jury safety rules (20 Dec 2026, from jury feedback; see `docs/board/2026-12-20-review-console.md`):** a rejection always needs a note (single and bulk; the backend still accepts empty comments). Juries save their own note presets (`review_queue_note_presets` in localStorage, max 9, none by default), inserted from the Presets menu or keys 1–9 unless the digit is bound to an action. The note being typed is kept per article (`rq-draft:<code>:<id>`) until the decision is saved. Delete sits in the header ⋯ menu, never next to Accept, and confirms in a `Dialog`. `?article=<id>` opens that article; review notifications get it appended in `NotificationBell`. The article header shows no word/byte counts and no rule tags: rules are validated at submission, and the red rule tags were removed at the user's request (20 Dec 2026); do not add them back.
  * **Layout (20 Dec 2026, from-scratch redesign by the board + jury; see `docs/board/2026-12-20-review-console.md`): the article gets the screen.** One flat frame, no gutter or floating cards. Header: one row ≤ 44px: `[‹] [☰] title↗ · by X · [▬▬── 34% judged] [Wikitext switch] [⋯]`. `‹` (back to the contest, contest name in its tooltip) and `☰` (queue, count in its tooltip) are icon-only and show only while the queue is closed. Progress is the site's meter (96x6, `bg-muted` track, `bg-primary` fill, not success so it never reads as Accept) beside "34% judged"; the tooltip adds the full counts and the viewer's own judged count. The byline is plain muted text, not a pill; Copy title lives in ⋯. Decision bar: Accept is the only solid button, Reject outlined, Skip ghost. The article frame uses the console surface colour (passed in, never pure white) and the article fills the frame's full width (padding `clamp(20px, 3vw, 40px)`; the 72ch column was dropped 21 Dec 2026 at the user's request: it left wide empty margins). Queue rows: full width, one hairline, title over submitter, a faint tint for the open article (no boxed card or edge bar); checkboxes appear on hover, focus or once a bulk selection exists. The title is the only wiki link (with the external-link icon inside it); no separate Wiki button. Wikitext is a `<Switch />` in the header (and `W`), never only in a menu: juries flip it constantly. The ⋯ menu (`DropdownMenu`) holds Discussion, shortcuts, View as (owners), language, appearance and, for organizers, Delete and bulk Delete (never in the bulk bar beside Accept/Reject). Decision bar: one fixed-height row `[note … Presets ▾][Accept][Reject][Skip]`; presets open in a menu from the note box (insert, save, "Edit presets…" dialog), so their number never changes the note's width. The navbar is hidden on this route, so the ⋯ menu also carries the site's own language and appearance menus (`<LanguageSwitcher submenu />`, `<ThemeToggle submenu />`: same lists as the navbar) and, for owners, "View as" (owner view or any jury); a "Viewing as …" tag shows in the header while it is not yourself. Desktop controls 32px (the site's `h-8`), 16px title. Measured: article 88% of 1280x760 (667px tall), 675px at 1366x768; keep it ≥ 70% of the area.
  * **Keys inside the article:** the sandboxed preview forwards single-character keys and Esc by `postMessage` (`KEY_FORWARD_JS`); the console accepts them only when `e.source` is its own iframe. Space, arrows and paging keys stay in the frame to scroll it.
  * **Preview cache:** parses are cached by `<wiki>::<title>` (30 entries, theme-independent) and the next two queue articles are prefetched while the jury reads (skipped with Save-Data).
  * Mobile features: phones open on the article (no tab bar). Header: `[≡ N] title↗ [switch] [⋯]` on one row (the switch without its label, title 16px, no copy button), tags on one sideways-scrolling row below. The `≡` button shows the queue full screen; its ✕ returns to the article. The `.rq-decision-panel` sits in normal flow at the bottom (never `position: fixed` over the article): note box (16px text, no iOS zoom) with its Presets button, then 3-column `Accept`, `Reject`, `Skip`, 48px tall. Phone controls ≥ 40px. Measured: article 74% of the height at 375x740. The undo toast sits just under the header (top right of the article on desktop, full width on phones) so it never covers the title, the note box or the buttons.
  * Top navigation bar and footer are hidden on the review route (`pathname.includes('/review')`) so the review console occupies the entire viewport (`100dvh`).
* **Scarcity-First Balancer:** Assignment of pending articles to juries is handled via `balancer.PlanScarcityFirst`. `balanceArticles` must not count the articles being (re)distributed as load of the jury that currently holds them, and must pass `CurrentOwnerID`, so juries keep articles within their fair share. Double-counting used to send every article to the idlest jury.
* **Conflict of Interest (COI):** Juries must not review their own articles unless explicitly permitted by contest settings.
* **Review Locking:** Juries acquire a soft lock on an article (`acquireArticleLock`) while reviewing to prevent collision.
* **Keyboard Navigation:** Review screen supports rapid customizable keyboard shortcuts (`A` accept, `R` reject, `S` skip, `C` comment, `Q` queue toggle, `U` undo, `W` wikitext toggle, `↑/↓` arrow queue list navigation, `PgUp/PgDn`, `Space` toggle selection, `Ctrl+A` select all, `Enter` open focused article, `Esc` cancel/close, `/` or `?` shortcut modal).
* **Bulk Review & Bulk Delete API:** Go backend endpoints `POST /api/articles/bulk-review` and `POST /api/articles/bulk-delete` handle batched operations returning `succeeded` and `failed` lists.

### E. Translatewiki-Compliant i18n & `l10n` Branch Synchronization
* **Absolute Zero Hardcoding Invariant:**
  * **NO hardcoded strings** in UI components, modals, inputs, placeholders, tooltips, buttons, badges, table headers, toasts, or error messages.
  * Every user-facing text snippet MUST be retrieved via `t("key", ...)` from the centralized i18n dictionary. Never leave inline English fallbacks or raw template literals in JSX.
* **Zero Parenthetical English Glosses:**
  * **NEVER include English terms in parentheses or brackets** in localized files (e.g., do NOT write `সমন্বয়কারী (Organizer)`, `বিচারক (Jury)`, or `ফিদার (Feather)`).
  * Translatewiki is a professional Wikimedia localization platform; translations in target languages (Bengali, Arabic, Persian, etc.) must be written natively and cleanly in that language without auxiliary English glosses in parentheses.
* **Synchronous 3-File Maintenance:**
  * All strings must be maintained across:
    * `frontend/src/i18n/bn.json` — Bengali (idiomatic, natural, formal/polite).
    * `frontend/src/i18n/en.json` — English (canonical base messages).
    * `frontend/src/i18n/qqq.json` — Parameter descriptions and translator notes for Translatewiki.
  * When adding or updating a key, update all three files synchronously with proper numeric placeholders (`$1`, `$2`) documented in `qqq.json`.
* **Mandatory `l10n` Branch Sync Invariant:**
  * The repository uses a pull-request localization workflow with Translatewiki.net (`Source branch: main`, `Push branch: l10n`).
  * Whenever any commit is pushed to `main` that touches i18n files, UI text, or source code, the `l10n` branch MUST be immediately synchronized with `main`:
    ```bash
    git checkout l10n
    git merge main
    git push origin l10n
    git checkout main
    ```
  * In addition, an automated GitHub Actions workflow (`.github/workflows/sync-l10n.yml`) automatically fast-forwards `l10n` on every push to `main` as a fail-safe.
  * translatewiki's pull requests (`l10n` → `main`, opened by the `translatewiki` account) are merged automatically by `.github/workflows/translatewiki-automerge.yml` when `frontend/scripts/check-i18n.mjs` passes: only `frontend/src/i18n/*.json` files changed, no message changed in `en.json`/`qqq.json` (translatewiki re-indents `qqq.json` with tabs; that alone passes), valid JSON, no `$n` placeholder the English message lacks, no `$n` dropped from the visible text (`{{PLURAL:$1|...}}` alone does not show the number), no markup. A failing check leaves the pull request open for a person. Merging never deploys.

### F. Global Rights & Auth Architecture
* **OAuth 2.0 Handshake:** Secure token exchange with Wikimedia Meta-Wiki.
* **Global Rights Recognition:** When fetching user rights, global steward, global sysop, and local admin rights must be recognized without requiring manual role overrides.
* **Dev Login Bypass (local only):** When Wikimedia OAuth is unavailable locally, use `http://localhost:8080/auth/dev-login?username=YourUsername[&role=owner|admin|participant]` to get a JWT session cookie without Meta-Wiki (8080 is the backend's default port; with the Next dev server in front, run the backend with `PORT=8081`, which `next.config.ts` proxies to, and use `http://localhost:3000/auth/dev-login?...`). It is enabled only when `config.DevLoginEnabled` is true: `FEATHER_DEV_LOGIN=1`, or no `WIKIMEDIA_CLIENT_ID` and a localhost `OAUTH_CALLBACK_URL`. Everywhere else it returns 404. Never weaken this gate: `/auth/*` is proxied to the backend in production, and dev-login hands out owner sessions.

### G. Clean "Feather" Branding
* Always brand the application simply as **Feather** (never "Feather 2.0" or "Feather New" in user-facing UI or copy).
* No version badge pills next to the logo in headers or footers.

### H. Next.js 16 & React 19 Standards (Server-Side Rendering SSR & Client Split)
* **Hybrid SSR Architecture:** Pages (`page.tsx`) MUST be Server Components without `"use client"`. They execute server-side data fetching (`getServerPlatformOverview`, `getServerContest`, `getServerMe`, `getServerContests`, `getServerUserProfile`, `getServerContestUserProfile` in `frontend/src/lib/server-api.ts`), generate dynamic SEO metadata (`generateMetadata()`), and pass pre-fetched data as `initialData` into interactive client components (`*Client.tsx`).
* **Covered SSR Routes:**
  * `/` (`page.tsx` -> `HomeClient.tsx`): Pre-fetches `getServerContests()` and `getServerPlatformOverview()`, completely eliminating skeleton flash on Platform Pulse metrics and daily activity sparkline.
  * `/contests/[code]` (`page.tsx` -> `ContestDashboardClient.tsx`): Pre-renders contest metadata, description, wiki details, and generates OpenGraph tags via `getServerContest()`.
  * Every contest section is a tab of `/contests/[code]` chosen with `?tab=` (`about`, `submissions`, `standings`, `people`, `stats`, `chat`, `jury`, `settings`, and `communities` for campaigns), rendered below the contest header (`ContestShell`). The tab is picked on the server, so the HTML already holds it. Statistics, the jury hub and settings are `ContestStatsClient`, `JuryHubClient` and `SettingsClient` with `embedded` (no header of their own); chat is `CommunityChatPanel`. `?tab=stats` fetches the statistics on the server. The old addresses `/contests/[code]/stats|statistics|chat|jury|settings` are permanent redirects in `next.config.ts`; never add separate pages for these sections again.
  * `/contests/[code]/review` (`page.tsx` -> `ReviewQueueClient.tsx`): Pre-fetches contest metadata and user auth session.
  * `/users/[username]` (`page.tsx` -> `UserGlobalProfileClient.tsx`): Pre-fetches user statistics via `getServerUserProfile()`.
  * `/contests/[code]/users/[username]` (`page.tsx` -> `ContestUserProfileClient.tsx`): Pre-fetches user contest contributions via `getServerContestUserProfile()`.
* **Zero-Stale-Data Invariant on Dynamic Management & Portal Routes:**
  * The home and contest pages (`/`, `/contests/[code]`) MUST declare `export const dynamic = "force-dynamic"` and `export const revalidate = 0`.
  * Server fetchers for editable entities (`getServerContest`, `getServerContests`) MUST use `cache: "no-store"` to prevent Next.js from caching stale entity snapshots.
  * Interactive queries in React Query (`useQuery`) that track contest states or listings MUST specify `initialDataUpdatedAt: 0`, `staleTime: 0`, and `refetchOnMount: "always"` to guarantee zero-latency live updates upon navigation.
  * All mutation handlers (e.g. `handleSaveSettings`) must call `router.refresh()` alongside React Query cache invalidation (`queryClient.invalidateQueries`) to bust Next.js client-side router caches.
* **Dual Route Resiliency:**
  * Contest update endpoints must support both `PUT /api/contests/{code}/settings` and `PUT /api/contests/{code}` in Chi router (`h.UpdateContest`), syncing both `status` and `is_draft`.
  * Client API caller `updateContest` in `frontend/src/lib/api.ts` must maintain automatic fallback to `PUT /contests/{code}` if `/settings` returns 404.
* **Interactive Client Components:** Use `"use client"` ONLY in leaf/interactive components (e.g. `JuryHubClient.tsx`, `ReviewQueueClient.tsx`, `HomeClient.tsx`, `SettingsClient.tsx`, `ContestDashboardClient.tsx`) that require state, browser event listeners, keyboard shortcuts, or React Query cache management.
* **Virtualization:** Table rows for contests with many submissions must use `@tanstack/react-virtual` to avoid rendering large numbers of DOM nodes.
* **Colours and depth come from theme tokens only** (`frontend/src/app/globals.css`, `:root` and `.dark`). Every token is computed from a few parameters (`--h --nc` shared neutrals; `--ph --pc --pl --pfl --pld --pfd` the accent); a colour theme (`[data-theme="ink|forest|plum|ember"]` on `<html>`, default Graphite, chosen in `ThemeToggle.tsx`, stored in `localStorage.feather_palette` and applied before paint in `layout.tsx`) only sets the accent parameters (surfaces stay neutral in every theme), so a new theme is one CSS line plus its name in `PALETTES` and the i18n files. Keep text contrast at 4.5:1 or more in light and dark. Neutrals are soft black on off-white, never pure `#000`/`#fff`. Depth: fields `bg-background inset-shadow-well`, raised controls `shadow-sm inset-shadow-highlight`. Status colours: `success` (accepted), `warning` (pending), `destructive` (rejected), `info` (neutral emphasis); medals: `medal-gold|silver|bronze`. Shadows use one elevation scale (`shadow-xs` controls, `shadow-sm` cards, `shadow-md` raised, `shadow-lg`/`xl` menus and dialogs). Never use Tailwind palette classes (`bg-emerald-500`, `text-zinc-400`, `text-white`) or colour literals in components: `pnpm check:colors` (run by `prebuild` and `lint`) fails the build. A line that truly needs a literal ends with `// color-ok: <reason>`; whole-file exceptions are listed with reasons in `frontend/scripts/check-colors.mjs`.
* **Button Primitives:** Button primitives in this repo use `@base-ui/react/button` and do not support Radix `asChild`. Use `buttonVariants({ variant, size })` on links.
* **Modern Switch Toggles:** Option, threshold, and rule toggles across forms (Contest Settings, Contest Creation Wizard, Submit on Behalf) MUST use the accessible animated `<Switch />` primitive (`frontend/src/components/ui/switch.tsx`) built on `@base-ui/react/switch`. Never use raw native checkbox ticks for settings/rule toggles (multi-select batch lists such as Review Queue bulk selection retain standard item checkboxes).
* **Contest Creation Form & Role Validation Invariant:**
  * **Standard Single-Wiki Contest:** Requires ≥1 contest organizer AND ≥1 jury member.
  * **Multi-Community Campaign (Umbrella):** Requires ≥1 contest organizer; 0 jury members are permitted on creation because juries are assigned per local community edition.
  * **Validation Error Visual Standard:** When validation fails on submission, the invalid field container MUST be immediately scrolled into view and styled with a high-contrast red outline (`border-destructive ring-1 ring-destructive/60 focus-within:border-destructive focus-within:ring-destructive`), a red label with required asterisk (`*`), and an informative `<AlertCircle />` error message underneath detailing what is required.
* **Mobile Responsiveness & Zero Slicing Invariant:**
  * **No Rigid Height Truncation:** Never combine a rigid fixed height (e.g. `h-8` = 32px) with multiline line clamping (`line-clamp-2` with `leading-relaxed` = 39px+). Doing so forcefully chops off the lower half of text glyphs. Always use fluid `min-h-[...]` or flex/grid containers.
  * **Wrap On Narrow Viewports:** All metadata rows, badges, action toolbars, and date ranges MUST use `flex-wrap` and `break-words` to prevent horizontal clipping on narrow mobile viewports (<390px).
* **Multi-Community Campaign Directory & Card Standards:**
  * **1:1 Unified Contest Card Pattern:** Community editions in the Participating Communities tab ARE the home page card: `RunningCard` from `components/home/ContestCard.tsx` (one component, never a fork). It shows the status/time pill (`LiveDot`, pinging only while running), the project badge, the localized date range, the title linking to `/contests/${sub.code}`, rule chips (`RuleChips`), the inline metrics (no time-used bar on top: removed 20 Dec 2026 at the user's request) (submitted, accepted, pending, judged share) and the actions: leaderboard (`#standings`) and Submit (hidden once the edition has ended). Campaign organizers get the unlink button through its `extra` slot. Change the card there and both pages follow.
  * **No Dashed Cards in Participant Grids:** Do not inject dashed "Attach community" placeholder cards into the directory grid. Admin and organizer creation/linking actions belong exclusively in the header toolbars and modal dialogs.
  * **Frictionless Quick Submit for Umbrella Campaigns:** Central umbrella dashboards provide a dedicated Community Submit Picker modal (`feather-campaign-submit-picker-title`) allowing users to pick their Wikipedia edition and jump directly to submission in one click without confusion.
  * **Zero Hardcoding & Clean Localization:** All directory badges, headers, filter inputs, rule pills, and stats must use Translatewiki i18n keys (`t(...)`) and localized numerals (`n(...)`). Never include parenthetical English glosses in Bengali or other non-English translation files.

### I. Modern Web Guidance (Google Chrome Platform Standards)
* Native primitives over heavy polyfills: `<dialog>` for modals, HTML `popover` for popovers, CSS Anchor Positioning, and View Transitions API.
* Core Web Vitals: Optimize INP with `scheduler.yield()`, prevent CLS, and use `content-visibility: auto` on lengthy DOM fragments.

### J. Ponytail Engineering Discipline (Lazy Senior Dev Mode)
* **The Principle:** Lazy means efficient and disciplined, not careless. The best code is code you never had to write.
* **Climb the Ladder Before Writing Code:**
  1. YAGNI: Does this feature or abstraction actually need to exist?
  2. Internal reuse: Does a helper, util, or component already exist in this repo?
  3. Standard library: Does Go stdlib or JS/Web standard library already do this?
  4. Native platform: Does SQLite, HTML5, or modern CSS solve it directly?
  5. Installed dependencies: Does an existing package (`chi`, `shadcn`, `@tanstack/react-query`) solve it?
  6. Concise code: Can it be a clean one-liner?
  7. Minimum working code: Write the shortest working diff once root cause is proven.
* **Anti-Bloat Invariants:** No unrequested abstractions, no speculative generic layers, no new dependencies without explicit necessity.
* **Shortcut Accountability:** Mark any intentional shortcut with a `// ponytail:` comment detailing the boundary and upgrade path.

### K. MCP Tooling & Diagnostic Protocol
* **Puppeteer MCP (`puppeteer`):**
  * Use `puppeteer_navigate`, `puppeteer_screenshot`, and `puppeteer_evaluate` to verify live deployments on Toolforge (`https://feather.toolforge.org`), inspect rendered DOM trees, test inputs, and validate responsive layouts.
* **Ponytail MCP (`ponytail`):**
  * Channels senior developer discipline via `ponytail_instructions`. Enforce minimal working diffs, stdlib-first solutions, and prompt root-cause resolutions over symptomatic patches.
* **Context-Mode MCP (`context-mode`):**
  * Use `ctx_execute` / `ctx_stats` for processing large command outputs, log diagnostics, and audit outputs to avoid context bloat.
* **Shadcn MCP (`shadcn`):**
  * Leverage `get_audit_checklist`, registry searches, and accessible Base-UI component patterns.

### L. Contest Lifecycle & Analytics Architecture
* **Contest Soft-Delete & Restore:**
  * Deleting a contest MUST NEVER wipe submitted articles, jury evaluations, talk-page queue jobs, or historical records.
  * `DELETE /api/contests/{code}` and `DELETE /api/admin/contests/{code}` perform a non-destructive soft delete: the current status is saved in `pre_delete_status`, then `status = 'deleted'` (for the contest and its sub-contests). Restore puts back `pre_delete_status`, so a contest awaiting approval or rejected can never come back as `active`. Contests deleted before that column existed fall back to `ended`/`active` by end date.
  * Allowed: platform owner, contest creator, and contest organizers (`isUserOrganizer`). Restore: platform admin/owner and the creator.
  * Soft-deleted contests are excluded from public discovery queries (`AND c.status != 'deleted'`), home page, and search, but are accessible to platform admins/owners in `/admin` with a "Restore" capability (`POST /api/contests/{code}/restore`).
* **Zury-Grade Statistics & Analytics (`/contests/[code]?tab=stats` & `/statistics`):**
  * Provides a comprehensive Wikimedia contest analytics suite matching and exceeding Zury (`zury.toolforge.org`):
    * 4 Summary KPI cards: Submissions with word breakdown, Participants with active reviewers & reviews conducted, Judging Progress bar, and Article Survival rate (100% intact).
    * Submissions by Day Interactive SVG Chart with dual linear/log scale, series toggles, hover crosshair tooltips, drag-to-zoom, and 4-metric strip (Busiest day, Daily average, Active submission days, This week volume).
    * Top 10 Participants Horizontal Stacked Bar Chart (Accepted, Pending, Rejected segments and word counts).
    * Status & Word Distribution with Top Largest Articles list.
    * Cumulative Growth Chart over time (Total Words & Total Articles).
    * Reviewer / Jury Performance Table (Reviewer UserBadge, total reviews, accepted count, rejected count, acceptance rate % with visual mini-bar, active days, last review timestamp).
    * Submitter Standings preview table with direct link to leaderboard.

### M. Talk Page Queue Invariants (`internal/worker`)
* **Jobs are queued at submission time.** `SubmitArticles` must select `add_talk_template` and `talk_template_name` from the contest; when either was missing, no submission ever queued a job. The organizer's "Enqueue missing" button (`POST /contests/{code}/talk-queue/enqueue-all`) backfills older articles.
* **Whose account edits:** `talk_page_jobs.requested_by_id` is the user who caused the job: the participant for their own submission, or the organizer who submitted on someone's behalf, pressed "Enqueue missing" or retried an auth-failed job. Jobs with `requested_by_id IS NULL` (from before the column existed) use the submitter. Never fall back to the contest creator's, the platform owner's or any other user's token: the edit would look as if that person submitted the article (owner fallback rejected 6 Dec 2026). `$USER` / `$SUBMITTER` in templates always mean the submitter.
* **CAPTCHA / rate limits:** edits send `assert=user`, so a token the wiki does not accept is refused instead of editing logged out. A CAPTCHA reply fails the job at once (`mwclient.ErrCaptchaRequired`; the error names who the wiki took the token for). A `ratelimited` reply uses no attempt and holds all of that editor's queued jobs for 90 s.
* **Expired sessions:** an expired token is refreshed with the refresh token. If Wikimedia rejects the refresh token itself (`mwclient.ErrRefreshTokenRejected`), it is cleared so the monitor shows "log in again". A job whose editor cannot authenticate is held (`maxAuthHolds = 3`, 300s apart) and then marked `failed`. Its error must start with `Wikimedia OAuth session expired`: startup recovery and the monitor UI match on that prefix.
* **No stranded jobs:** only the worker goroutine sets `processing`, and it re-queues any leftover `processing` job at the start of each run. All job status writes go through `setJobStatus` (checked and retried). Never ignore an UPDATE error in the worker.
* **Talk title:** always `worker.TalkPageTitle(title)` (`Talk:` + title, even when the title contains a colon).
* **Edits** use the edit API's `prependtext` (never resend the whole page), and `mwclient.MissingTemplates` skips templates already transcluded.
* **Order:** jobs of `active` contests go first, then `attempts ASC, id ASC`. An ended contest's backlog (29k jobs for `86be15` on 1 Dec 2026) must never delay a running contest.
  * On 1 Dec 2026 the 29,379 still-queued jobs of the ended contest `86be15` (উইকিঅভিধান প্রতিযোগিতা ২০২৬) were cancelled: set to `failed` with an error starting "Cancelled on 1 Dec 2026: the contest had already ended". A pre-cancel copy of the database is in `/data/project/feather/backup/pre-cancel-20261201-1105/`. "Retry failed jobs" in that contest's Talk Queue Monitor would queue them all again.
* **Times:** store and compare `retry_after` with `sqlTime(t)` (UTC `YYYY-MM-DD HH:MM:SS`), never a raw `time.Time` parameter (see N).

### N. Database Rules (production: MariaDB on ToolsDB; local default: SQLite)
* **Write SQL that runs on both engines.** No `COLLATE NOCASE` (use `LOWER(x) = LOWER(?)`), no `INSERT OR IGNORE`/`ON CONFLICT` (check-then-insert, or `upsertReview`-style UPDATE-then-INSERT), alias every derived table (`FROM (...) AS t`), day buckets with `SUBSTR(col, 1, 10)` not `DATE(col)`, case-insensitive search with `LOWER(col) LIKE LOWER(?)`. MariaDB uses `utf8mb4_bin` (exact matching, like SQLite) and `clientFoundRows` (RowsAffected = matched rows, like SQLite).
* **Index-friendly contest filters.** Never `contest_id = ? OR contest_id IN (...)` or `a.contest_id = ? OR c.parent_contest_id = ?`. Write `a.contest_id IN (SELECT id FROM contests WHERE id = ? OR parent_contest_id = ?)` (add `AND status != 'deleted'` where editions must be live). For per-contest counts in lists, use correlated subqueries, not a join multiplied by the jury rows.
* **Expensive aggregates are cached** (`handlers/aggcache.go`): stats, statistics, standings and jury-stats are wrapped in `CachedAggregate`. An entry lives up to 5 minutes, is per viewer, and is dropped as soon as `datagen` moves on. Every non-GET request under `/api` bumps it (`InvalidateOnWrite`). The live word-count refresh writes only counts that differ and bumps only the contests it changed (`datagen.BumpContests`); an entry also remembers the generations of its contest scope (the contest and its live editions, via `ContestScope`), so an ended contest's stats are not recomputed for recounts elsewhere. A new heavy aggregate endpoint should be wrapped too, and any background job that changes contest data must call `datagen.BumpContests(ids...)` for the contests it changed (or `datagen.Bump()` when it cannot tell).
* **Verification tooling**: `FEATHER_DISABLE_BACKGROUND=1` serves the API without the talk worker, word counts or rights sync (for runs on copies of real data; the copy holds real OAuth tokens). The SQLite rules below still apply to local development and to the rollback file.
* **Per-connection pragmas go in the DSN** (`database.sqliteDSN`, `_pragma=busy_timeout(10000)` etc.). Never set `busy_timeout`, `synchronous`, `cache_size`, `temp_store` or `wal_autocheckpoint` with `db.Exec`: that configures only one pooled connection, and the others fail instantly with `SQLITE_BUSY`.
* **Never write through `h.db` while a transaction is open** (e.g. `createNotification`, `talkQueue.Enqueue`, `balanceArticles` inside `tx`). The second connection waits for the transaction's write lock until it times out. Collect the work and run it after `tx.Commit()` (see `BulkReview`'s `afterCommit`). Close `rows` before writing.
* **Times as SQL parameters:** `modernc.org/sqlite` stores a `time.Time` parameter as `t.String()` (`2026-12-01 10:00:00 +0600 +06 m=+1.2`), which compares wrongly as text against `CURRENT_TIMESTAMP` and leaves monotonic-clock junk. Pass UTC strings for anything compared in SQL.
* **Schema changes** are additive only: add the column to `schema.sql` and a guarded `ALTER TABLE ... ADD COLUMN` in `database.Connect`.
* **Tests on `:memory:`** must call `db.SetMaxOpenConns(1)`; every pooled connection to `:memory:` is a separate empty database.
* **Never open the live database from the bastion while the webservice runs.** The bastion is a different host from the pod, and WAL mode cannot be shared across hosts over NFS: it fails with `disk I/O error` or, worse, corrupts the file. Read data through the API, or stop the webservice first (`kubectl get pods` must be empty). Never run `sqlite3.connect(...)` or `.backup()` against `/data/project/feather/feather.db` while it is up.
* **One writer process only.** The production file is on NFS, and two processes writing one WAL-mode SQLite file from different hosts can corrupt it. A webservice restart can briefly run the old and new pod together. `database.Connect` takes an exclusive flock on `<db>.lock` (`writerlock_unix.go`), so a new process waits for the old one to exit (up to 3 min; set `FEATHER_DB_LOCK=0` to disable). Look for `[DB] Acquired single-writer lock` in the logs. Memory-mapped I/O is off (`mmap_size(0)`). Startup runs `PRAGMA quick_check(1)` and logs `[DB] ALERT` when the file is damaged.
* **Worker circuit breaker:** when a job's status write fails, the job is parked for 15 min so the rest of the queue keeps moving. After 3 database failures in a row the worker pauses for 5 min. A corrupt file logs `[TalkQueueWorker] ALERT: the database file is corrupt` (throttled). Never let a failed write leave a job eligible on the next tick.

### N.1 Database corruption runbook (`database disk image is malformed`)
Signs: `[TalkQueueWorker] ALERT ... corrupt`, `[DB] ALERT: SQLite quick_check failed`, or `malformed (779)` errors. Recovery is `scripts/repair_sqlite.py`, which rebuilds every table through the table B-tree into a fresh verified file and never modifies the source. As `tools.feather`:
```bash
cd /data/project/feather
toolforge webservice stop
until [ -z "$(kubectl get pods --no-headers 2>/dev/null)" ]; do sleep 2; done   # nothing may touch the file while we work
python3 -c "import sqlite3; c=sqlite3.connect('file:feather.db?mode=ro', uri=True); print(c.execute('PRAGMA integrity_check(20)').fetchall())"   # confirm the damage
python3 ~/feather-lite/scripts/repair_sqlite.py feather.db feather-repaired.db   # or wherever the repo checkout / a copy of the script is
# Only if it prints "REBUILT OK": keep the damaged files, then swap
mkdir -p corrupt-$(date +%Y%m%d-%H%M) && mv feather.db feather.db-wal feather.db-shm corrupt-$(date +%Y%m%d-%H%M)/ 2>/dev/null
mv feather-repaired.db feather.db
toolforge webservice buildservice start --mount=all
toolforge webservice logs | grep -E "DB\]|ALERT|TalkQueueWorker" | tail -20
```
The repair keeps the last copy of a row whose rowid appears twice on a damaged page. Check the script's output and, if needed, compare against the moved originals (on 1 Dec 2026 two talk jobs had a stale `queued` copy next to the real `done` copy; the `done` copies were kept). The 1 Dec 2026 repair found the damage already in the 08:30 backup, dating it to around 26 Nov 16:19 UTC.
Afterwards, organizers press "Enqueue missing" in the Talk Queue Monitor to recreate any lost `talk_page_jobs` rows (the script lists lost row ids), and users whose sessions expired log in again. Long term, moving to ToolsDB/MariaDB (`DB_TYPE=mysql`) removes this failure mode. That needs a schema port and an SQL audit (e.g. `ON CONFLICT`, derived-table aliases), and must not be done during an outage.

### O. Auth, Roles & Security Invariants
* **Session secret:** sessions are HS256 JWTs signed with `SESSION_SECRET` (set on Toolforge). When it is unset outside local dev, `config.Load` generates a random key and keeps it in `.feather_session_secret` beside the database. Never reintroduce a hard-coded fallback key.
* **Role model:** platform roles live in `users.role` and the JWT (`owner` from `OWNER_USERNAME`, `admin` for Wikimedia admins, `jury`, `participant`). Per-contest rights come from `isUserOrganizer` (creator, `contest_organizers`, and the organizers of a parent campaign; owner/admin always) and `isUserJuryOrOrganizer`. Use these helpers rather than hand-written role SQL. The JWT role is a snapshot from login time.
* **Who may do what** (verified by the role-matrix test, see section 7):

  | Action | Allowed |
  |---|---|
  | Submit own articles | Any logged-in user (owner, admin, jury, organizer, participant) |
  | Submit on behalf of another user | Contest organizers + platform owner/admin only (backend 403; the UI toggle is hidden from others) |
  | Submit outside the contest dates / to a pending contest | Organizers only, for out-of-window; nobody, for pending or deleted contests |
  | Edit settings, redistribute, talk-queue retry/enqueue, delete articles | Contest organizers (incl. creator) + owner/admin |
  | Review / bulk review / undo | Contest juries + organizers; never their own article (COI) |
  | Approve / reject contests, admin pages | Platform admin/owner |
  | Chat delete / moderate | Juries/organizers of the contest the message belongs to |
  | Link an existing contest into a campaign | That contest's organizers + owner/admin, and only if it has no other parent campaign |
* Saving settings never changes `pending_approval` / `rejected` status unless the caller is a platform admin/owner.
* A chat ban stays in force until an explicit `unban`; later warnings or timeouts never lift it (`activeChatBan`).
* **Renamed accounts stay one user (21 Dec 2026).** `users.central_id` holds the CentralAuth id (OAuth `sub`), which a rename does not change. The OAuth callback matches on it before the name and, if the name differs, calls `database.RenameUser`. The EventStreams watcher does the same for Meta's `gblrename/rename` events (`livecount.OnRename`), ignoring each wiki's local `renameuser` copy. `RenameUser` merges a row that already exists under the new name into the old one (references first, the duplicate row last; unique pairs deduplicated; newest tokens and the higher role kept) and rewrites the usernames copied into chat rows. Any new table with a user id column must be added to `mergeUser`. Users from before this change: `feather-server-amd64 merge-renamed-users` prints the plan, `... -apply` runs it (back up first). A session whose user row was merged away or renamed is dropped by `LiveSession` (cookie cleared; the next login matches by central id). A rename is applied only when both names share one central id: when someone else registers a renamed name, the login callback moves the old row to its owner's current name (`mwclient.NameOfCentralID`) and creates a new user, and `merge-renamed-users` leaves such names for a person. `OWNER_USERNAME` is a name, so an owner rename needs the envvar changed.

### P. Submission Rules (`SubmitArticles`)
* Login required (401). The username in the body only matters for on-behalf submissions, and is normalized with `normalizeWikiUsername` (spaces, first letter upper-case).
* Validation rules are **independent checks**, never one `else if` chain (the chain used to skip min words/bytes/refs and the per-user limit). Order: exists, main namespace, redirect, disambiguation, creator, creation window, min words/bytes/refs, duplicate, per-user limit.
* **Main namespace only** (21 Dec 2026): the page's `ns` from the wiki (`PageInfo.Namespace`) must be 0, so a talk, user or draft page is refused ("Not an article"). Never decide by a colon in the title: article titles contain colons. A Commons/Wikisource contest would need its content namespaces added here.
* An article can be entered in a contest only once. The stored title is MediaWiki's canonical title (`canonicalTitle`). The response keeps the title as submitted, because the UI matches on it.
* Word/ref counts come from the **current** revision (`FetchPagesBatch` overlays `FetchLatestPageMetrics`). Creator and creation date come from the first revision.
* Every rejected title is logged as `[Submit] <actor> rejected "<title>" for <submitter> in contest <code>: <reason>`.
* Frontend: only titles the server accepted are marked submitted; rejected ones stay selectable, and an error toast shows the reason (`feather-submit-failed-toast`). API errors are read as `err.error || err.message` (the backend sends `{"error": ...}`).

### Q. Live Word Counts (`internal/livecount`)
* `livecount.Watcher` follows `https://stream.wikimedia.org/v2/stream/recentchange` (Server-Sent Events, resumes with `Last-Event-ID`, reconnects with backoff).
* It tracks the articles of contests that have not ended (reloaded every minute). When a tracked main-namespace article is edited, it re-reads the latest revision after a 20s debounce and updates `byte_count` / `word_count` in those contests only. Counts freeze once a contest ends.
* Wiki/title matching ignores `https://`, trailing `/` and `_` vs space.
* **Startup refresh:** after each start, every article of a running contest is re-counted once (`refreshAll`, one request per 250 ms), so edits made while the server was down, or counts from an older counting rule, are corrected. Look for `[LiveCount] Startup refresh` in the logs.
* **Moved articles** keep their submitted title in the database; counts are read from where the page lives now. Move events (`type: log`, `log_type: move`) record the new title (`movedTo` / `alias`), so edits there refresh the article. A redirect is never counted: if the submitted title has become a redirect (move missed, e.g. during a restart), `refresh` resolves it (`mwclient.RedirectTargets`) and counts the target, and `sweepMoves` checks all tracked titles for redirects at startup and every hour (50 titles per request).
* **Ranking:** a campaign's "All communities" leaderboard follows the campaign's own `rank_by_words` (the ranking choice is on the campaign settings page and in the creation wizard). Filtered to one community (`?wiki=`), it follows that community edition's `rank_by_words` / `min_words` / `min_bytes`.

### R. Re-review Requests
* A re-review request notifies only the jury whose review rejected the article; if no rejection is on record, the assigned jury, then all of the contest's juries. A submitter's comment in the article discussion goes the same way to the juries who judged it (accepted or rejected), and only an unjudged article falls back to the assigned jury, then all juries (`articleJuryRecipients`, regression test `TestSubmitterCommentReachesOnlyTheJudgingJury`). Jury notifications open the review console on the article with the discussion open: `/contests/<code>/review?article=<id>&comment=<msg>` (comments) or `&discussion=1` (re-review requests). In the review console the request shows (Re-review tab, "Pending re-reviews" filter) only to that jury, or to all juries when no rejection is on record; owners in owner mode see all.

---

## 6. Database Schema Summary

Key tables in SQLite (`feather.db`) / MariaDB:

1. **`users`**: Wikimedia users (`wiki_username`, `role` = `participant` | `jury` | `admin` | `owner`, `oauth_access_token`, `oauth_refresh_token`).
2. **`contests`**: Contest configurations, rules (creator check, byte/word minimums, date windows, talk template options), `parent_contest_id` / `is_umbrella` for multi-community campaigns, `pre_delete_status` (status to restore after a soft delete).
3. **`contest_juries`**: Association of users acting as juries for a contest.
4. **`contest_jury_restrictions`**: COI and submitter-jury restrictions.
5. **`articles`**: Submitted articles with verification metadata (`status` = `pending` | `accepted` | `rejected` | `validation_failed`, word/byte counts, assigned jury).
6. **`reviews`**: Jury decisions (`accepted`, `rejected`, `skipped`) with optional comments and timestamps.
7. **`talk_page_jobs`**: Throttled queue for writing talk page templates (`status` = `queued` | `processing` | `done` | `failed`, `attempts`, `error`, `retry_after` as a UTC string, `requested_by_id` = the user whose Wikimedia account makes the edit; see 5.M).
8. **`contest_organizers`**, **`notifications`**, **`article_messages`**, **`community_chat_messages`**, **`user_chat_moderation`**: created or extended in `database.Connect`.

---

## 7. Git & Commit Guidelines

* **Do NOT commit local test binaries or databases:** Ensure `*.exe`, `*.db`, `*.db-wal`, and `*.db-shm` remain ignored.
* **Toolforge Precompiled Linux Binaries:** `backend/feather-server-amd64` and `backend/feather-server-linux` ARE tracked in Git because Toolforge's Buildpack pipeline relies on them via `start-toolforge.sh`. Always compile and commit both whenever backend Go code changes.
* **Keep commits clean and focused:** Write descriptive, conventional commit messages (`feat: ...`, `fix: ...`, `refactor: ...`, `docs: ...`).
* Keep `pnpm-lock.yaml` and `go.sum` consistent when adding dependencies.

---

## 8. Testing & Verification

* **Before every backend commit:** `go vet ./...` and `go test -count=1 ./...` from `backend/`. Regression tests worth knowing:
  * `database/busy_test.go`: concurrent writers wait instead of failing with SQLITE_BUSY.
  * `worker/queue_test.go`: the editor's token, orphaned jobs, auth holds, UTC `retry_after`, talk titles (MediaWiki calls stubbed through the `prependTemplates` variable).
  * `handlers/submit_talk_test.go`: login required, on-behalf for organizers only, talk job queued at submit, dev-login disabled. It uses a local fake MediaWiki via `httptest`.
  * `handlers/redistribute_test.go`, `mwclient/talk_edit_test.go`, `livecount/livecount_test.go`, `config/config_test.go`.
* **Prove a regression test:** temporarily restore the old code and confirm the test fails, then restore the fix.
* **Frontend:** `node node_modules/typescript/bin/tsc --noEmit --incremental false -p tsconfig.json` from `frontend/` (on Windows, `npx tsc` can fail to resolve). ESLint already reports pre-existing `no-explicit-any` errors; don't add new ones.
* **End-to-end locally:** run the backend with a throwaway `DATABASE_URL` and a localhost `OAUTH_CALLBACK_URL`, then sign in each role with `/auth/dev-login?username=X&role=Y` and exercise the API with `Authorization: Bearer <feather_token>`. Check every protected endpoint as anonymous, participant, contest jury, contest organizer, contest creator, an organizer of a *different* contest, admin and owner. Dev users have no OAuth token, so talk-page jobs are held and never edit a real wiki.
* **Windows notes:** `gofmt -l` reports every CRLF checkout file. Check formatting on LF content (`tr -d '\r' < f | gofmt -l`). Several files were already unformatted at HEAD; don't reformat unrelated lines. Pass non-ASCII (Bengali) request bodies from UTF-8 files (`curl --data-binary @file`), not as shell arguments.
