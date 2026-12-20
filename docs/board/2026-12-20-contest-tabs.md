# Board decision: contest tab pages (20 Dec 2026)

**Question:** the founder asked to "redesign the pages under those tabs, those are odd looking": Statistics, Community Chat, Jury stats and Settings, moved from separate pages into `?tab=` tabs under the contest header in 3f271da.
**Process:** round 1, ten members investigated independently, with screenshots at 390 and 1440; round 2, everyone saw all positions and voted per point (all committed to the majority); Hasan (chair) decided.

## Root cause (agreed in round 1)
The four bodies still behaved like standalone pages: they repeated the numbers the header already shows (Jury KPI cards, Stats KPI row, Stats standings preview), kept their own title cards (Settings rendered a second `<h1>` and a second save control), and used their own type scale (98 sizes under 12px, 7 faded muted texts), 31 cards and 6 shadow variants against the redesigned tabs' 0 / 0 / 6 / 3.

## Facts checked by the facilitator
- The standalone pages are gone, so every `embedded` branch is dead code.
- The empty jury charts in the Playwright screenshots were an artefact: both charts draw bars in a real browser (Brave).
- `CommunityChatPanel.tsx:138` used `scrollIntoView`, which drags the whole page on tab open and on every new message.
- The noindex these pages had was lost in 3f271da.

## Votes (yes / later / no) and decision
| # | Item | Vote | Decision |
|---|---|---|---|
| A1 | Delete `embedded` and dead branches, first commit | 10/0/0 | Approved |
| A2 | Remove header-duplicated numbers (Jury KPI + progress card; Stats KPI row, keeping the word breakdown as one line; donut total; standings preview, reviewer performance, judging progress become links) | 10/0/0 | Approved |
| A3 | Settings: no title card / second h1, one save bar, no dotted rules or access badge, toggles in one divided list | 10/0/0 | Approved |
| A3b | Save bar only when dirty | 7/1/2 | **Overruled by the chair:** bar always visible, Save disabled while clean, Cancel becomes Reset (a bar that mounts mid-edit shifts the layout at 390px) |
| A4 | Talk-queue monitor always visible + section index | 2/8/0 | Later |
| A5 | Warn about unsaved settings | 10/0/0 | Approved: confirm on tab change (incl. in-page `?tab=` links) + `beforeunload`; not `keepMounted` |
| A6 | Chat: scroll the list not the page, fluid height, no one-item pill, guidelines once | 10/0/0 | Approved |
| A7 | 12px floor, no faded muted text, mobile controls ≥40px | 10/0/0 | Approved |
| A8 | One tab frame (h2 per section, fewer cards, xs/sm shadows, no tints, existing primitives) | 10/0/0 | Approved |
| A9 | Hard-coded strings to `t()` | 10/0/0 | Approved |
| A10 | Logical direction classes | 4/6/0 | Later (own RTL pass) |
| A11 | noindex settings/jury/chat | 10/0/0 | Approved |
| A12 | `next/dynamic` + stats skeleton | 3/7/0 | Later; revisit after A2 removes the KPI row |
| A13 | Stats uses the dashboard's standings cache key | 10/0/0 | Approved |
| A14 | Server-fetch jury stats only for `tab=jury` | 8/2/0 | Not built: the dashboard's judging progress reads it |
| A15 | Charts behind `<details>` | 1/6/3 | Later |
| A16 | Chart hover in a child component | 0/9/1 | Later |
| A17 | Compact jury no-access state | 9/1/0 | Approved |

Cap: at most one day, no Stats restyle beyond A2/A7/A8 (10/10).

## Build order (one commit each; cut from the bottom if time runs out)
A1 → A6 → A11 → A13 → A2a (Jury) → A2b (Stats) → A3 → A3b+A5 → A17 → A8 → A7 → A9.

## Conditions for merge
tsc and `pnpm check:colors` pass; grep counts for sub-12px and `muted-foreground/NN` are 0 in the four files; no new components, tokens or dependencies; exactly one h1 on every tab; Brave screenshots at 390 and 1440, light and dark, for all four tabs; chat never scrolls the page; i18n in en/bn/qqq together; `l10n` synced after the push.

## Amendment during the build: reviewer performance stays in Statistics
A2 moved Stats' "Reviewer performance" and "Judging progress" to a link to the Jury stats tab. That tab is shown only to juries and organizers (`ContestShell` `show: isJuryOrOrganizer`), so the link would hide reviewer figures from the public, and AGENTS.md 5.L lists the reviewer table as part of the public statistics. That part of A2 was not built; the rest was (KPI row → one words line, donut centre total removed, standings preview → link).

## Build record (20 Dec 2026, branch `redesign`, not pushed)
All twelve items were built, one commit each (A7 only in part, see Open) (26c0a2e … 5464cee), plus 5e6d4ce (the chat rules hint was clipped at 390px).

Merge conditions checked:
- tsc and `check:colors` pass. Sub-12px and `muted-foreground/NN` counts are 0 in all four files.
- One h1 on every tab.
- No horizontal overflow at 390px.
- The unsaved-settings confirm fires from the tab ribbon. Checked with a stubbed `confirm`: declining stays on Settings and keeps the edits; accepting switches tabs.
- Unsaved-settings flow checked in Brave:
  - Save and Reset are disabled while the form is clean.
  - Changing a toggle enables both.
  - Reset restores the toggle and disables both again.
- i18n is updated in en, bn and qqq together.

Open:
- Screenshots were taken at 1280px only: the Brave window cannot be resized, so the 390px checks were done in a 390px same-origin iframe.
- Controls under 40px remain at 390px (stats 15, jury 15, settings 23: tab pills, chart toggles, field adornments). A7 raised only the jury action row and the chat buttons, so A7 is partial.
- Once, the settings tab scrolled itself to the bottom about 3 s after load in the 390px iframe. It did not happen in four reruns with scroll and focus calls instrumented, so it is unconfirmed. Chat measured y=297 once in the same 390px iframe run, then 0 in two later runs. "Chat never scrolls the page" is therefore unconfirmed too.

## About tab (20 Dec 2026)

User: "this about is weird". Maya, Leo and Priya agreed: no cards, no Timeline bar, no green ticks, no sidebar, no how-to after the end. Priya measured the description, on-wiki link and dates already in the header, the end date shown four times in two formats, and campaign steps naming one wiki. Hasan decided (Leo's version with Priya's fixes): one max-w-prose column; the header hides its description on About, which shows it in full once (still server-rendered); order before the end: description, on-wiki link, How to take part, Rules; after the end: description, link, Rules, "Ended <date>. See the standings". Rules are a plain muted list with locale dates. Campaigns: step 1 "Choose your community", and "Each community sets its own rules" with a link to Communities. Maya's countdown meter was rejected (the header already shows days left).

Same day, campaign statistics: the old campaign block (survival strip, five KPI cards, bar chart, three overlapping tables) became one Participating communities table, following the contest-tabs decision.
