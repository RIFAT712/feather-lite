# Feather TODO

Open issues from the 5 Dec 2026 audit (code review, production logs and read-only checks on the MariaDB database). Line numbers are approximate; search for the function names.

## Done

Round 1 (deployed 5 Dec 2026, commit c1126c3):
- [x] OAuth tokens are sent only to https Wikimedia hosts (`mwclient.setBearer`). Contest settings reject other wiki URLs.
- [x] Talk templates must be a single `{{...}}` template. Placeholder values can't inject wikitext.
- [x] Article delete, bulk delete and redistribute are organizer-only (backend and UI).
- [x] Undo checks conflict of interest and never wipes another jury's decision (`undoReviewDecision`).
- [x] A failed article INSERT is reported as a failed submission.

Round 2 (backend; tests in `handlers/audit_fixes_test.go` and `worker/queue_test.go`):
- [x] **Duplicate submissions:** a unique index `uq_articles_contest_title` exists on both engines (fatal on MariaDB if duplicates exist, guarded on SQLite). A losing concurrent submit gets "already submitted". The per-user limit is still check-then-insert, so a race can exceed it by one.
- [x] **Atomic review lock:** `tryLockArticle` is used by the lock endpoint, `ReviewArticle` and `BulkReview`. It also refuses soft-deleted contests.
- [x] **Talk queue on MariaDB:** jobs are claimed only while `queued`, with a 10-minute lease in `retry_after`. Worker and startup recovery re-queue only `processing` jobs whose lease has expired.
- [x] **Settings save on a deleted contest:** refused (409). Only restore brings a contest back.
- [x] **Article delete:** one transaction that also removes `article_messages` and `notifications` (`deleteArticleRows`).
- [x] **Saving juries and organizers:** `syncContestRoleUsers` returns errors and the save rolls back. The hand-copied loops in CreateContest and CreateSubContest now use it (they could panic on a failed insert).
- [x] **`Enqueue`:** one job per article. Failed or cancelled jobs come back only through "Retry failed jobs". Accepting an article records the jury as requester.
- [x] **"Share queues"** clears `assigned_to_id` only for pending articles.
- [x] **Double-clicked review:** a duplicate key now updates instead of returning a 500.
- [x] **`BulkReview`** sets `re_reviewed_at`.
- [x] **Live counts** also check each contest's end date at write time.
- [x] **Deleted contests' data:** GETs under `/api/contests/{code}/…` answer 404 except to admins/owners (`HideDeletedContests` middleware).
- [x] **Session cookie** is `Secure` when the OAuth callback URL is https.
- [x] **`start-toolforge.sh`** logs the real database engine.
- [x] **AGENTS.md:** the pre-deploy backup is now a one-off backup job, and the dev-login port is documented.

## Audit 2 (5 Dec 2026, after deploy 9777dae)

Round 3 (6 Dec 2026, not yet deployed): everything below is fixed except the two Low (frontend) refactors left open. New tests: `handlers/audit2_test.go` (stats days in the wiki's time zone, chat ban/timeout state) and `wikitext.TestAudit2WordCounterDetails`. Deploying lowers some word counts again (categories, captions, entities, `__NOTOC__`), and the startup refresh applies that to running contests. Contest stats now bucket days in the contest's `wiki_tz`.

Production since the deploy: every request answered 200, no errors. Items marked ✔ were verified by hand; the rest come from code-reading reviewers.

### High
- [x] ✔ **Piped links count both the target and the label** (`wikitext.go:123`, `rePunctuation` turns `|` into a space). `[[Dhaka University|DU]] is old.` counts 5 words instead of 3. Word counts are too high on every wiki, which affects min-words eligibility and word rankings. Fix: rewrite `[[a|b]]` to `b` before the punctuation pass. Note: after the fix, the startup refresh lowers the counts of running contests.
- [x] ✔ **Approving or rejecting a campaign overwrites every linked edition's status** (`ApproveContest` :4610, `RejectContest` :4681). A running contest linked into a campaign that is then rejected becomes `rejected`. Deleted editions come back. Approving turns ended or draft editions into `active`.
- [x] ✔ **Umbrella submit page:** `handleFetchArticles` depends on `[contest, targetUsername, code]` but uses `effectiveCode`/`effectiveWikiUrl`. After switching community it still fetches the first community's articles, and those titles are then submitted to the new edition.
- [x] ✔ **The dashboard badge says "Active" for ended contests.** `isActive` is checked before `isEnded`, and no code ever sets `status='ended'`.

### Medium (backend)
- [x] **Regression from round 1:** organizers of the parent campaign don't see Delete (review console) or Redistribute (jury hub) on an edition. The backend allows them; `contest.organizers` lists only the edition's own organizers.
- [x] Saving a campaign's settings unlinks its soft-deleted editions (UpdateContest :1324 clears every child, then re-links only the listed codes).
- [x] An admin saving a pending or rejected contest's settings approves it: the form sends `pending_approval`, which UpdateContest turns into `active` (:1176). No notification, no cascade.
- [x] The "All communities" leaderboard (GetStandings ~:3988) and the campaign article list (`db.go:375`, `:532`) include soft-deleted editions.
- [x] Campaign leaderboard links to `/contests/{campaign}/users/X` show nothing: GetContestUserProfile filters on the campaign's id only.
- [x] A re-review request rewrites word and byte counts after the contest has ended (`discussions.go:291`).
- [x] A MediaWiki failure (maxlag, readonly, 5xx, timeout) is reported as "Page does not exist" (`FetchPageInfo`, `FetchLatestPageMetrics`, `FetchPagesBatch` returns a nil error).
- [x] `{{Disambiguation needed}}` inside a normal article is treated as a disambiguation page (substring check on `{{disambig`).
- [x] Talk templates are prepended to `Talk:Old` when the article was moved, turning the redirect into a page (no `redirect=1`).
- [x] The admin status cache never expires, and caches `false` when the lookups failed.
- [x] Word counts: category or interwiki links that are not alone on their line, and file captions that contain a link, leave words behind.
- [x] CreateContest accepts an end date before the start date (only Update checks).

### Medium (frontend)
- [x] The home page formats dates without `wiki_tz` (ListContests doesn't select it), so start dates can show a day early.
- [x] Submit page: the button uses the campaign's dates, not the edition's, and blocks organizers, who may submit outside the window.
- [x] On-behalf fetch: a response for an earlier username (`A`) is applied while the target is now `Abc`.
- [x] Dashboard search filters only the loaded rows; it never sends `q`.
- [x] Countdown uses `Date.now()` during SSR, which causes a hydration mismatch.
- [x] Load-more can append a response from the previous filter.

### Low
- [x] Undo restores by `ORDER BY r.id DESC`, but `upsertReview` keeps a jury's id. Order by `timestamp DESC, id DESC`.
- [x] `ReviewArticle` "pending" from a jury with no review reports success. A failed `upsertReview` leaves the lock held. Lock database errors are reported as "being judged by another jury".
- [x] `HideDeletedContests` checks admin rights before the contest status: two extra queries per GET. `/api/campaigns/{code}/chat` isn't covered.
- [x] Chat: a later warning lifts an active timeout (newest row only), and `lift_timeout` also lifts a ban. Timeouts are written as RFC3339; MariaDB parses `...Z` in a CAST, but no real insert has been seen yet.
- [x] Stats: day buckets use UTC dates, busiest-day ties are random (map order), standings have no final tiebreaker, and skipped reviews count as judged.
- [x] Comment notification snippets are cut at byte 77, which splits Bengali characters.
- [x] SubmitArticles doesn't refuse an umbrella campaign. CreateSubContest makes editions `active` under a pending campaign.
- [x] Word counter details: `__NOTOC__`, a heading with a trailing space, an unclosed `<!--`, `&ndash;`, `</gallery >`, and `CountRefs` counting refs inside comments.
- [x] livecount: no idle timeout on the stream, `movedTo`/`alias` never pruned, and `refreshAll` ignores shutdown.
- [x] Frontend: manual titles aren't parsed (URLs, `#fragment`, duplicates), new chat messages show local server time, the dashboard query breaks the zero-stale rule, `fetchWikiSiteinfo` is unused (no default time zone), and the settings form can lose early edits.

## High

- [x] **The review console loses the typed comment.** `handleShortcut` in `ReviewQueueClient.tsx` has a stale `handleDecision`/`comment`. With `C`, typing, `Esc`, `R`, the rejection reason is dropped.

## Medium (frontend)

- [x] **Bulk review hides failures.** Show the `failed` list. `postBulkInChunks` reads `result.detail`, but the backend sends `{"error": ...}`.
- [x] **`reviewArticle` / `redistributeContestQueues` throw a fixed English message.** Show the backend's `error` text, including the new 409 "being judged by another jury, or its contest is closed".
- [x] **Undo shortcut:** `U` doesn't work after judging the last article, still works after the 2 s window, and the restored article shows its old status.
- [x] **The lock heartbeat isn't restarted** when a decision fails.
- [x] **`getServerUserProfile` calls `/api/users/{name}` (404).** The route is `/api/users/{name}/profile`.
- [x] **The contest wizard links to `/login?return_to=`,** but the login page reads `returnTo`.
- [x] **The dashboard server render (`contests/[code]/page.tsx`) requests jury stats for umbrella campaigns.** The backend answers 400, which accounts for all 28 jury-stats 400s in the logs.

## Low (frontend)

- [ ] **About 120 hardcoded English strings remain.** The worst files are `admin/page.tsx`, `ContestDashboardClient.tsx`, `ContestStatsClient.tsx` and `ReviewQueueClient.tsx`.
- [x] **i18n:** `feather-jury-export-json` is untranslated in bn, and `feather-license-translators-p1` has an English gloss.
- [ ] **`admin/page.tsx` and `contests/new/page.tsx` are whole-page `"use client"`** (AGENTS.md 5.H).
- [x] **`ArticleDiscussionModal` invalidates the unused `["contest-articles"]` key.**

## Decisions needed / deliberately left

- [ ] **Article discussion threads are publicly readable** (`GET /articles/{id}/messages`). The dashboard shows the Discussion button to everyone, logged out too, and review comments are public in the article list, so this looks intended (Wikimedia openness). Decide whether threads should be private to the submitter and juries/organizers. If so, require login plus `isUserJuryOrOrganizer` or submitter, and hide the button.
- [ ] **A demoted admin keeps admin rights until their JWT expires** (up to 7 days). The fix is to re-read `users.role` per request instead of trusting the JWT role. Only worth it if demotions happen.
- [ ] **The balancer ignores an on-wiki creator who isn't the submitter.** Eligibility is per submitter. The article sits in a queue its jury can't review until a redistribution. `contest_jury_restrictions` is not used anywhere in the code (schema only).
