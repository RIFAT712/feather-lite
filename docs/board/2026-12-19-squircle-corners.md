# Board decision: corner shapes and squircles (19 Dec 2026)

**Question:** the founder feels the UI is "too rounded" and proposed squircle corners.
**Members:** Maya, Leo, Priya, Sami (design); Arif, Tanvir, Nadia, Joel, Rumana (backend); Elena (SEO); Hasan (chair). Agent definitions in `.claude/agents/`.
**Process:** round 1, independent code investigation; chair's draft; round 2, members answered each other and voted. **Result: unanimous (10/10).**

## Findings
- Radii are not too big: `--radius: 0.5rem` (`frontend/src/app/globals.css:104`), so md 6.4px, lg 8px, xl 10px.
- The "too rounded" feel comes from ~154 `rounded-full` (about 89 of them chips and filter buttons) and from too many radius values (11 arbitrary `rounded-[..]`, 12 inline `borderRadius`).

## Decision
| Point | Decision |
|---|---|
| A. Radius scale | Existing tokens only: `rounded-md` controls, `rounded-lg` surfaces, `rounded-xl` overlays. `rounded-full` only for dots, avatars, live indicators, status pills, scrollbar. |
| B. Pills | Status pills (~11) stay full. Chips and filter buttons (~89) go to `rounded-md`, keeping ~44px tap height on mobile. |
| C. `--radius` | Keep 0.5rem. Revisit only after the pill pass and squircles, with Chrome + Safari screenshots. |
| D. Timing | 0) commit the current `redesign` work; then the review console and SSR/perf (incl. fetch timeouts and a non-blocking `getServerMe`, `layout.tsx:140`); then steps 1–3 as one small PR. |

## Steps (one PR)
1. Replace the arbitrary `rounded-[..]` and inline `borderRadius` with tokens.
2. Pill pass: mechanical `rounded-full` → `rounded-md` on chips/filters only, nothing else in those files (revertable with one `git revert`).
3. One `@supports (corner-shape: squircle)` rule in `globals.css` on card, dialog, popover and the ContestCard shell (and its `after:` focus overlay), radius ~1.5x inside the block. Never on virtualized rows, inputs, tables, the date picker or scrollbars.

**Rejected:** any JS/SVG/clip-path squircle library (clips shadows and focus rings, costs INP).

## Merge checks
- Rumana: one regex in `frontend/scripts/check-colors.mjs` failing on `rounded-[..]` and inline `borderRadius`.
- Tanvir: after `pnpm build`, grep `.next` CSS for `corner-shape`; verify browser support against a primary source (members' "Chromium 139+, not Safari/Firefox" was unverified).
- Arif: DevTools trace at 6x CPU throttle; frame time must not regress.
- Nadia: screenshots in Chrome and Safari, light and dark, cards/dialogs/menus with keyboard focus rings.

## Open
- Tanvir asked that the regex also cover `ReviewQueue.css` (9+ hard-coded radii). AGENTS.md 5.D makes the review console a 1:1 port, so it stays exempt unless the founder decides otherwise.
- Bengali URLs + hreflang (Elena): separate agenda item.
