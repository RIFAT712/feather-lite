# Review console: jury feedback and phase 1 (20 Dec 2026)

The user asked for opinions from juries, not only UI developers. Seven real agents read the code (read-only), in parallel:
five jury personas (veteran desktop bnwiki jury, mobile-only bnwiki jury, first-time jury, organizer who also judges,
strict enwiki/Wiktionary quality jury) and two board members (Sami, Priya). No chair decision was run.

## What they agreed on

| Problem | Raised by |
|---|---|
| Undo lasted 2 s; on phones the toast covered Accept/Reject | 6 of 7 |
| Rejecting needed no reason; bulk reject saved "Bulk reviewed" | 5 of 7 |
| Contest rules (min words/bytes/refs, creation window) not shown | 4 of 7 |
| No history / Earwig copyvio / XTools links; preview is the current page, not the counted revision | quality + veteran jury |
| Delete beside Accept on phones, browser `confirm()`, hard delete | mobile jury, organizer, Sami |
| Text down to ~10px, 36px buttons, Accept contrast 3.77:1 (2.54 on hover), folder exempt from `check:colors` | Priya, Sami |
| "Re-review" tab is actually the jury's own judged list | first-time jury, organizer |

Keep (everyone): A/R/S/U keys, wikitext split view, soft locks, COI blocks, shift-click bulk select, resizable drawer, auto-advance.

## Phases

1. **Safety and speed** — done 20 Dec 2026 (below).
2. **Evidence strip** — rule checklist (pass/fail), history/Earwig/XTools links, preview pinned to the counted `oldid`. Needs `ref_count` and the counted revision id stored (additive schema, both engines).
3. **Visual move to Feather tokens** — drop `--rq-*` literals and the `check:colors` exemption, 12px / 44px floors, contrast fixes.
4. **Organizer tools** — reversible article delete, jury consistency view in the jury hub, move "view as judge" there.

Risk for 2–3: juries' muscle memory. Ship between contests; keep the Accept/Reject/Skip order and keys.

## Phase 1 as built

- Undo window 8 s; on phones the toast is at the top.
- Reject (single and bulk) requires a note.
- **User decision:** no default reason presets. Each jury saves their own presets (chip "Save as preset", × to remove, keys 1–9), stored in the browser.
- The note being typed is kept per article until the decision is saved (survives reload / lost connection).
- `?article=<id>` deep link; review notifications get it appended client-side (no backend change).
- Delete moved to the article header with a confirmation dialog; phone action row is Accept / Reject / Skip at 44px.
- "Re-review" tab renamed "My decisions"; the row badge for author requests uses "Re-review requested".
- Not done, on purpose: arrow keys still open the focused article (changing it would break muscle memory and separate the highlighted row from the one A/R act on).


## Density round (20 Dec 2026, after the founder's review of 9b11e7d)

Founder: "everything became so big ... the container system is not matching ... our judgement focus is mainly the article". 9b11e7d had made the console *bigger* than the main site (36px controls vs the site's 32px `h-8`, 12px radius vs 8px, 22px title) and cut the article from 578px to 484px at 1280x760.

Board (Maya, Leo, Priya, Sami, Joel, Nadia) and three jury personas (veteran laptop, phone, close reader) were unanimous: hand-revert the sizes, keep the styling. Chair (Hasan) ruled:
- One card for the right column; 8px gutter/radius; 32px controls; 16px title; progress as a 2px line on the header; one-row decision bar.
- Phone decision panel in normal flow (no fixed overlay, no 150px margin); phone controls ≥ 40px; note text 16px.
- Deferred: a "⋯" overflow menu for theme/help/wikitext/delete, hiding the note until Reject on phones (two-tap reject, needs a jury test), presets in a popover, full list collapse on Q, split wikitext height.

Measured after the change: article 610px at 1280x760 (618 in dark/Forest), 626px at 1366x768, decision bar 48-56px. Phone 375x740: article 391px (was 318px), below the 480px target; the header is three short rows (back+title, tags, tools). Reaching 480 needs the deferred "⋯" menu and/or the two-tap reject.

## From-scratch redesign, phase A (20 Dec 2026)

The user handed the forks to the board; the chair's recommendations were built:

- Queue: overlay, closed by default, with a pin that keeps it as a rail (per device).
- Rules: red tag per broken rule, green "All rules met" otherwise. Later the same day the user asked for no rule tags at all; both were removed.
- Presets: a menu from the note box; keys 1-9 still insert directly; removal in an "Edit presets" dialog.
- Also: one-row header with a ⋯ menu (Delete and bulk Delete moved there), console theme button removed, phone tab bar removed, keys forwarded from the article frame, next two articles prefetched.

Measured: article 88% of 1280x760, 675px tall at 1366x768, 74% of the height at 375x740; header 44px; note width unchanged with 0 or 9 presets.

Phase B (optimistic advance, my-queue loading, list virtualization, my-assignment progress) and phase C (wiki tool links, organizer triage, Read/Wikitext/Split) remain.

## Round 2: "still awkward" (20 Dec 2026)

Leo, Maya, Sami, Priya and Shirin (jury) agreed the 2px progress line read as the site's active-tab underline, the header had no contest context, and the byline pill and unlabelled queue count looked like controls. Hasan decided: inline site meter (primary fill, not success), back link, plain byline, copy into ⋯, Accept the only solid button, article on the console surface in a 72ch column. Shirin's "my progress" bar was overruled (a personal denominator only exists for distributed queues); her count is in the tooltip. The user then asked for icon-only back and queue buttons shown only while the queue is closed, and a plainer queue list.
