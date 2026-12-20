# Board decision: contest dashboard redesign (19 Dec 2026)

**Question:** the founder asked to "redesign http://localhost:3000/contests/fx4b".
**Process:** round 1, ten members investigated independently (max 3 proposals each); round 2, everyone saw all positions and voted per point; all committed to the majority. Hasan (chair) decided.

## Root cause found by 10 of 10
`ContestDashboardClient.tsx` started `activeTab` as `""` and picked the tab in an effect, so the server HTML held no tab content: Standings popped in after hydration (layout shift; crawlers saw no content).

## Votes (yes / later / no) and decision
| # | Item | Vote | Decision |
|---|---|---|---|
| P1 | Default tab at first render from `serverNow` + `?tab=` | 10/0/0 | Approved, first and alone |
| P2 | One wrapping line of ≤5 facts + min words/bytes chips in `ContestShell` (data already loaded, no KPI cards) | 10/0/0 | Approved |
| P3 | Raised hero card behind the header | 0/0/10 | Rejected |
| P4 | 2-line clamped description, full text in DOM, "More" link to About | 9/1/0 | Approved |
| P5 | Fill the space below standings | 0/8/2 | Later |
| P6 | Virtualize standings + submissions, one of table/cards, `reduce` not spread | 7/3/0 | Approved (the "later" votes rested on facts that proved wrong: the spread is at :2238 and only the drawer is virtualized) |
| P7 | Contrast fix (13 × muted/60–80) + 12px type floor (table numbers may stay 12px) | 10/0/0 | Approved |
| P8 | 44px mobile touch targets, focus ring, tab-row edge fade (`mask-image`) | 10/0/0 | Approved |
| P9 | Shared StatusBadge + communities tab uses RunningCard/UpcomingCard | 8/2/0 | Approved as its own PR |
| P10 | Depth/radius audit (16 × `shadow-2xs`) | 3/6/1 | Later, inside the squircle PR |
| P11 | Localized meta description + Event JSON-LD | 10 / 7 | Approved |
| P12 | Export into the standings card header, drop duplicate heading | 10/0/0 | Approved |

## Build order (one concern per commit)
P1 → P12 → P6a reduce → P6b one layout → P6c virtualize submissions → P6d virtualize standings → P2 → P4 → P7 → P8 → P11a → P11b; then P9 as a separate PR.

## Amendment: P6b–d deferred (chair, same day)
Measured on the local 50K benchmark (`scale50k`, 48,976 articles): standings is 50 rows (one per participant, 13.8 KB) and already one table on every screen; submissions server-render 50 rows and grow 50 per "load more" (keyset); the table/card duplication exists only in list mode (the default view is grouped). Virtualizing would drop P1's server-rendered rows unless given `initialRect`, and a `matchMedia` layout switch would flash table→cards on phones. **P6b–d are deferred** until list mode holds over 1,000 loaded rows or INP exceeds 200 ms at 390px; then the fix is CSS only (breakpoints + `content-visibility: auto` on rows), never `matchMedia`. P6a (`reduce`) shipped.

## Conditions
No reformatting or splitting of the 3.3k-line file; theme tokens only (`pnpm check:colors`); strings in en/bn/qqq; no new endpoints or `/stats` calls; tsc clean per commit; light and dark screenshots at 390 and 1440 before merge; view-source check that the tab content is in the server HTML after P1.
