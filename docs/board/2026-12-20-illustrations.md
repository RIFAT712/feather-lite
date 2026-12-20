# Illustrations (20 Dec 2026)

User: removed the big feather on the home hero ("didn't like the feather doodle"), then asked for "beautiful doodles", planned first.

Why the old ones failed (Maya, Leo): the hero was a 24px lucide icon scaled ~12x (a 24px-wide stroke, icon proportions, accidental crop, 10% primary reading as a stain); illustrations.tsx held filled UI mockups (cards, pills, donut, sparkles) with mixed stroke widths (1.2-6) and 8-second infinite loops.

Decision (Hasan): Maya's single line family under Leo's limits.
- Drawn on the grid they render at (never scaled), 1.5px lines, round caps and joins; ink currentColor (muted-foreground); one --primary accent per drawing; the only fill a flat --muted paper shape; no gradients, sparkles, faces or UI shapes; static; each small and aria-hidden.
- v1 placements: review queue done (160px, only when the queue is clear), home "no contests" empty state (160px), login (360x260). The old EmptyScene/DoneScene/WritingScene and the fx-* keyframes are retired.
- Never: article area, tables, admin, stats, settings, filtered "no results", the home hero (the user removed it). Follow-up: error.tsx.
- Removal rules: pushes data below the fold at 1280x760, fails contrast in any theme, reads as an enlarged icon, a jury sees it more than once a session, or the board rejects its screenshot.

Review: Maya reviewed screenshots in graphite, ember and plum, light and dark, and asked for fixes (quill vane joined to the shaft and its tip on the end of the script line; no barb ticks; book dropped; inkwell widening to its base with the accent on the ink; one back page; the notebook's right page blank under the pencil; the login page turned 2deg). Applied and re-checked.
