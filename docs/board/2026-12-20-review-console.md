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
