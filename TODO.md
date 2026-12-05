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

## High

- [ ] **The review console loses the typed comment.** `handleShortcut` in `ReviewQueueClient.tsx` has a stale `handleDecision`/`comment`. With `C`, typing, `Esc`, `R`, the rejection reason is dropped.

## Medium (frontend)

- [ ] **Bulk review hides failures.** Show the `failed` list. `postBulkInChunks` reads `result.detail`, but the backend sends `{"error": ...}`.
- [ ] **`reviewArticle` / `redistributeContestQueues` throw a fixed English message.** Show the backend's `error` text, including the new 409 "being judged by another jury, or its contest is closed".
- [ ] **Undo shortcut:** `U` doesn't work after judging the last article, still works after the 2 s window, and the restored article shows its old status.
- [ ] **The lock heartbeat isn't restarted** when a decision fails.
- [ ] **`getServerUserProfile` calls `/api/users/{name}` (404).** The route is `/api/users/{name}/profile`.
- [ ] **The contest wizard links to `/login?return_to=`,** but the login page reads `returnTo`.
- [ ] **The dashboard server render (`contests/[code]/page.tsx`) requests jury stats for umbrella campaigns.** The backend answers 400, which accounts for all 28 jury-stats 400s in the logs.

## Low (frontend)

- [ ] **About 120 hardcoded English strings remain.** The worst files are `admin/page.tsx`, `ContestDashboardClient.tsx`, `ContestStatsClient.tsx` and `ReviewQueueClient.tsx`.
- [ ] **i18n:** `feather-jury-export-json` is untranslated in bn, and `feather-license-translators-p1` has an English gloss.
- [ ] **`admin/page.tsx` and `contests/new/page.tsx` are whole-page `"use client"`** (AGENTS.md 5.H).
- [ ] **`ArticleDiscussionModal` invalidates the unused `["contest-articles"]` key.**

## Decisions needed / deliberately left

- [ ] **Article discussion threads are publicly readable** (`GET /articles/{id}/messages`). The dashboard shows the Discussion button to everyone, logged out too, and review comments are public in the article list, so this looks intended (Wikimedia openness). Decide whether threads should be private to the submitter and juries/organizers. If so, require login plus `isUserJuryOrOrganizer` or submitter, and hide the button.
- [ ] **A demoted admin keeps admin rights until their JWT expires** (up to 7 days). The fix is to re-read `users.role` per request instead of trusting the JWT role. Only worth it if demotions happen.
- [ ] **The balancer ignores an on-wiki creator who isn't the submitter.** Eligibility is per submitter. The article sits in a queue its jury can't review until a redistribution. `contest_jury_restrictions` is not used anywhere in the code (schema only).
