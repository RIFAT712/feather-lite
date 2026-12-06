# Feather redesign: page layouts

Status: proposal for review (6 Dec 2026). Local branch `redesign`, nothing pushed.
Applies to every UI route. Colours, fonts and the shared components (`StatusBadge`,
`DateRange`, `PageHeader`, `StatCard`, `EmptyState`, `ProgressBar` in
`src/components/feather/ui.tsx`) are already built; this file decides where things go.

## 1. Rules for every page

**Three page widths, nothing else**

| Width | Container | Pages |
|---|---|---|
| Wide | `max-w-7xl` (1280px), same edges as the navbar | Home, contest overview, statistics, jury hub, admin, both user profiles, chat |
| Narrow | `max-w-3xl` (768px), one column | Submit, settings, new contest, login, license (text at `max-w-prose`) |
| Full screen | whole viewport, no navbar/footer | Review console |

**One header per page.** `PageHeader`: small meta row (status, wiki, dates) above the
title, one line of description, actions on the right. At most **one** filled (primary)
button per screen; everything else is outline, ghost or inside a menu.

**Each destination appears once per screen.** Today the contest dashboard links to
Chat 3 times and Stats/Settings/Jury twice; Home has "Create contest" twice.

**Mobile (< 768px):** actions wrap under the title; the primary action goes full width,
the rest go into a "⋯ More" menu. Tab bars scroll sideways. Tables become card lists
(the dashboard already has both). Nothing wider than the screen at 360px.

**States use shared pieces:** loading = skeleton of the same layout; empty, not
found and access denied = `EmptyState` with one way forward.

**Dates:** always `DateRange` / `formatDate` in the contest's wiki time zone.
**Numbers:** `n()`, tabular figures, never monospace.

## 2. The contest shell (new, shared)

Every page under `/contests/[code]` except the review console gets the same top part,
so moving between them feels like one place:

```
Contests › Wiki Loves Children 2026 (campaign) › Bengali Wikipedia edition   ← breadcrumb
● Active   Bengali Wikipedia   13 Oct – 13 Dec 2026
Bengali Wiktionary Article Drive 2026                    [Submit articles] [Share] [⋯]
Overview   Statistics   Chat   Jury hub*   Settings*                      ← route tabs
──────────────────────────────────────────────────────────────────────────────────────
(page content)
```

- Route tabs are real links (`/contests/x`, `/stats`, `/chat`, `/jury`, `/settings`);
  `*` = only juries/organizers (Jury hub) or organizers/admins (Settings).
- Primary button by role: participant → **Submit articles**; jury → **Open review queue**;
  ended contest → none (standings are the point). Share opens the existing share dialog.
- `⋯` holds the rest: Export results, Copy link, Delete (organizers).
- Status banners (pending approval, rejected, "part of campaign X") sit directly under
  the tabs, full width, one line each.
- Built as one `ContestShell` client component that each page wraps its content in
  (no file moves). Submit and user pages use the shell without the tab row.

## 3. Pages

### `/` Home
```
Contests  (6)                                                       ← no button: navbar has Create
Coordinate, submit and judge writing drives across Wikimedia projects.
┌ 20.9M words accepted │ 12,489 articles │ 56 contributors │ 6 wikis │ ▂▃▅▆▇ last 30 days ┐
[Search contests…........]  Active | Upcoming | Ended | All    Format ▾  Project ▾  Language ▾
┌──────────────┐ ┌──────────────┐ ┌──────────────┐
│● Active  13 Oct–13 Dec        │  status + DateRange
│Contest title (serif)          │
│Bengali Wiktionary · campaign  │  wiki / type, one line
│━━━━━━━━━━━━━━━━──── 6 days left│  ProgressBar + time left
│48,976 submitted · 12,481 acc. │
│[View contest]  Submit  Review*│  1 primary, text buttons
└──────────────┘ ...                                    3 / 2 / 1 columns
```
- Platform pulse becomes one flat stat row (no pastel icon circles, no collapse);
  "this month" numbers go into the sparkline tooltip.
- Card drops the icon-only leaderboard/jury buttons; "Review" text button only for juries.
- Countdown uses a server-provided `now` (fixes the hydration warning).
- Empty result → `EmptyState` with "Clear filters" (and "Create contest" when there are none at all).

### `/contests/[code]` Overview, single-wiki contest
```
[contest shell]
┌ Submitted 48,976 │ Accepted 12,481 │ Pending 36,495 │ Participants 56 ┐  StatCard row
Judging progress ━━━━━━━━━━━━━━━━━━━━──────── 25% judged   (accepted/rejected/pending legend)
Standings | Submissions | Rules | People
──────────────────────────────────────────
(tab content)
```
- **Standings**: table (rank, user, accepted, words, bytes) with the Export button in
  the tab's own header row. Mobile: card list.
- **Submissions**: search + status chips + list/grouped toggle on one toolbar row;
  virtualized table, keyset "Load more" unchanged.
- **Rules**: one compact definition list (min words, bytes, refs, creator, creation
  window, namespace, redirects, talk template) instead of a grid of cards.
- **People**: organizers, juries with their workload table + export, and per-community
  panels for campaigns.
- Description, organizer/jury rosters and the timeline move out of the header:
  description under the title (clamped, "Show more"), rosters into People.
- Removed: the secondary link row (lines ~1690–1795), the header chat button, the
  Chat tab (Chat is a route tab now).

### `/contests/[code]` Overview, multi-community campaign
Same shell; primary button **Submit articles** opens the existing community picker.
```
┌ Communities 4 │ Submitted │ Accepted │ Participants ┐
Communities | Leaderboard | Submissions | Rules | People
```
- **Communities** (first tab): grid of the standard contest card (same component as
  Home), "Add community" button in the tab header for organizers. The "How this
  campaign works" callout shows once (dismissible), not twice (lines 2244, 2853).
- Leaderboard has the "All communities / one community" filter in its header.

### `/contests/[code]/submit` Submit articles (narrow)
```
[contest shell, no tabs]  ← title "Submit articles", contest name in breadcrumb
(window notice: "Submissions open 13 Oct" / "closed")       ← one line, only when relevant
Community ▾ (campaigns)     Submit for another user (organizers, Switch)
Your articles | Enter titles
┌ Articles by R1F4T, created 13 Oct – 13 Dec ───────────┐
│[Filter…]                        Sort: newest ▾         │
│☐ Select all (12 eligible)                               │
│☐ Title ……………… 1,240 words · created 2 Nov            │
│▸ Already submitted (4)                                  │
└─────────────────────────────────────────────────────────┘
                              sticky bottom: [Submit 3 articles]
Results: ✓ accepted titles / ✗ rejected with reason
```
- Not logged in, or window closed → `EmptyState` with the one thing to do
  (log in / see standings), not a big disabled button.
- Submit button sticks to the bottom of the viewport while articles are selected.

### `/contests/[code]/review` Review console (full screen)
Keeps every behaviour (shortcuts, locks, undo, bulk, COI, re-review, preview,
wikitext, resizable queue). New look, same three areas:
```
┌ Queue (resizable) ─┬ Article ──────────────────────────────┐
│← Contest  12 left  │ Title · author · 1,240 words · Open ↗  │
│[Search…]           │ (notice: locked / COI / re-review)     │
│Queue|Re-review|Oth.│ ┌ preview iframe ┬ wikitext (toggle W)┐│
│☐ article  ·  2h    │ │                │                    ││
│☐ article  ·  5h    │ └────────────────┴────────────────────┘│
│(bulk bar when sel.)├────────────────────────────────────────┤
│                    │ comment…   [Reject R] [Skip S] [Accept A]│
└ 34 of 120 judged ━━┴────────────────────────────────────────┘
```
- Mobile: Queue / Review tabs at the bottom, decision buttons docked above them (as today).
- Drops `ReviewQueue.css` and the Codex stylesheet; tokens only. Fixes the hydration
  mismatch. AGENTS.md 5.D gets rewritten for the new console.

### `/contests/[code]/jury` Jury hub (wide)
```
[contest shell]  primary: Open review queue
┌ Submitted │ Needs review → │ Accepted │ Rejected ┐
Judging progress bar
Workload | Decisions | Wikitable report        Export ▾ (tab header)
```
- KPI "Needs review" card links to the queue; that replaces the extra CTA inside the table.

### `/contests/[code]/stats` Statistics (wide)
```
[contest shell]
┌ Submissions │ Participants │ Judging progress │ Article survival ┐
Submissions and judgments per day  (chart full width, 4 small figures beside it on desktop, below on mobile)
┌ Top 10 participants ┐ ┌ Status & word distribution + largest articles ┐   2 columns → 1
Cumulative growth (full width)
Reviewer performance (table)
Standings preview → "Full standings" link
```
- Before submissions arrive: one `EmptyState` instead of the 3-stage timeline card.
- Chart colours from `--chart-1…5`. Fix the `useQuery` without `queryFn`; reviewer
  active days in the wiki time zone.

### `/contests/[code]/settings` Settings and `/contests/new` New contest (narrow, shared form)
Both pages already render the same four sections. They become one form layout:
```
Desktop: section index on the left (sticky), form on the right
  Details        Contest name, description, on-wiki page, mode (single / campaign),
  Schedule       wiki + time zone, start, end, duration presets
  Rules          min words / bytes / refs (Switch + number), max per user,
                 page checks, creation window
  People         organizers, juries, review-queue mode, talk-page template
  (settings only) Talk queue monitor, Status (admins), Danger zone: delete
Sticky footer bar: [Cancel]  [Save changes] / [Create contest]
```
- New contest: the draft-autosave notice is a small line in the footer bar, not a banner.
  The mode selector loses its duplicate "selected mode" box (`ContestModeSelector.tsx` 98–115).
- Validation keeps the AGENTS.md style (red outline, scroll into view).
- Both pages become server `page.tsx` + `*Client.tsx` (AGENTS 5.H).
- Proposal: extract the four sections into shared components used by both pages
  (removes ~800 duplicated lines). Can be done after the visual pass.

### `/admin` Platform admin (wide)
```
Platform administration
┌ Pending 2 → │ Active │ Total contests │ Articles │ Users ┐
Pending approvals (2) | All contests
  Pending: one row per contest — name, wiki, creator, dates, [Approve] [Reject] [View]
  All: filter bar + table (status, name, wiki, creator, dates, actions ⋯)
```
- No "Create contest" button here (navbar has it). Split into server page + client.

### `/users/[username]` Global profile (wide)
```
Contests › R1F4T
R1F4T  [Owner]                      User page ↗  Contributions ↗
┌ Contests │ Articles │ Accepted │ Words │ Reviews ┐
Participated | Judged          ← tabs instead of two stacked cards
  list of contests, each row expands to its articles / reviews
```
- Fix: the "User page" link is hard-coded to bn.wikipedia; use the home wiki or Meta.

### `/contests/[code]/users/[username]` Contest profile (wide)
```
[contest shell, no tabs]  title = username + badge, "Global profile" link
┌ Submitted │ Accepted │ Words │ Rank ┐
Submissions | Reviews (if they judged)
```

### `/contests/[code]/chat` Chat (wide)
Contest shell with the Chat tab active; the chat panel fills the remaining height.
The extra "Back to contest" buttons go (breadcrumb + tabs cover it).

### `/login` (narrow, no navbar)
Centred card: feather mark, "Sign in", one Wikimedia button, one line about what
Feather can do with the account, small footer links. Language and appearance at top right.

### `/license` (narrow prose)
`PageHeader` + plain sections for GPL-3.0 and CC BY-SA 4.0. No cards.

### Redirect-only routes (no layout)
`/statistics`, `/stats` → latest active contest's stats; `/contests/[code]/statistics` → `/stats`.

## 4. Order of work
1. `ContestShell` + contest overview (biggest change, sets the pattern)
2. Home
3. Submit
4. Stats, Jury hub, Chat, contest user profile (shell + content)
5. Settings + New contest (shared form layout)
6. Review console
7. Admin, global profile, login, license
Each step: layout → strings into en/bn/qqq → raw colour classes to tokens →
that page's bugs → tsc + screenshots at 1440/390, light/dark → local commit.
