# Feather TODO

Open issues from the 5 Dec 2026 audit (code review, production logs and read-only checks on the MariaDB database). Line numbers are approximate; search for the function names.

## Done (deployed 5 Dec 2026, commit c1126c3)

- [x] OAuth tokens are sent only to https Wikimedia hosts (`mwclient.setBearer`). Contest settings reject other wiki URLs.
- [x] Talk templates must be a single `{{...}}` template. Placeholder values can't inject wikitext.
- [x] Article delete, bulk delete and redistribute are organizer-only (backend and UI).
- [x] Undo checks conflict of interest and never wipes another jury's decision (`undoReviewDecision`).
- [x] A failed article INSERT is reported as a failed submission.

## High

- [ ] **Duplicate submissions.** The duplicate check and the per-user limit in `SubmitArticles` are check-then-insert. Add `UNIQUE (contest_id, title)` to `articles` in `schema.sql` (plus a guarded ALTER) and `schema_mysql.sql`, and turn the duplicate-key error into "already submitted". Production had 0 duplicates on 5 Dec, so the key applies cleanly.
- [ ] **The review lock isn't atomic** (`AcquireArticleLock`, `ReviewArticle`). Make it `UPDATE articles SET locked_by_id=?, locked_until=? WHERE id=? AND (locked_by_id IS NULL OR locked_by_id=? OR locked_until < ?)` and check RowsAffected. Production has 1 article with conflicting accept and reject decisions.
- [ ] **No single-worker guard on MariaDB.** The flock exists only for SQLite. Claim jobs with `UPDATE ... SET status='processing' WHERE id=? AND status='queued'` and check RowsAffected (`worker.go`), so overlapping pods can't edit a talk page twice.
- [ ] **The review console loses the typed comment.** `handleShortcut` in `ReviewQueueClient.tsx` has a stale `handleDecision`/`comment`. With `C`, typing, `Esc`, `R`, the rejection reason is dropped.

## Medium (backend)

- [ ] **Saving settings re-activates a soft-deleted contest** (`UpdateContest` status handling). Keep `deleted` and refuse writes to deleted contests. Reviews, bulk review and the lock should also refuse deleted contests.
- [ ] **Article delete leaves orphans.** Wrap the deletes in one transaction and also delete `article_messages` and `notifications` (MariaDB has no foreign keys). Production has 1 orphaned comment.
- [ ] **`syncContestRoleUsers` ignores INSERT errors after `DELETE`.** A failed insert silently removes a jury member or organizer. The same applies to the `contest_juries` inserts in CreateContest and CreateSubContest.
- [ ] **Accepting an article re-queues `failed` talk jobs,** including the 86be15 jobs cancelled on purpose. The job has no `requested_by_id` either. Enqueue should skip cancelled jobs and record the acting user.
- [ ] **"Share queues" clears `assigned_to_id` for every status.** Limit it to `pending`; jury stats reset otherwise.
- [ ] **A double-clicked review returns a 500** (`upsertReview` hits the unique key on the second insert). Treat a duplicate key as an update.
- [ ] **Re-review tracking:** `BulkReview` never sets `re_reviewed_at`.
- [ ] **The balancer ignores `wiki_creator` and `contest_jury_restrictions`** when assigning articles.
- [ ] **Live counts:** check `end_date` in the update so counts freeze right at the end of a contest.

## Medium (frontend)

- [ ] **Bulk review hides failures.** Show the `failed` list. `postBulkInChunks` reads `result.detail`, but the backend sends `{"error": ...}`.
- [ ] **`reviewArticle` / `redistributeContestQueues` throw a fixed English message.** Show the backend's `error` text.
- [ ] **Undo shortcut:** `U` doesn't work after judging the last article, still works after the 2 s window, and the restored article shows its old status.
- [ ] **The lock heartbeat isn't restarted** when a decision fails.
- [ ] **`getServerUserProfile` calls `/api/users/{name}` (404).** The route is `/api/users/{name}/profile`.
- [ ] **The contest wizard links to `/login?return_to=`,** but the login page reads `returnTo`.
- [ ] **The dashboard server render (`contests/[code]/page.tsx`) requests jury stats for umbrella campaigns.** The backend answers 400, which accounts for all 28 jury-stats 400s in the logs.

## Low

- [ ] **`GET /articles/{id}/messages` needs no login or contest check.** Anyone can read submitter–jury threads by counting through IDs.
- [ ] **Deleted contests' articles, stats, standings and talk queue are still publicly readable.**
- [ ] **The session cookie has `Secure: false`** (`auth.go`). A demoted admin keeps admin rights until the JWT expires (7 days).
- [ ] **About 120 hardcoded English strings remain.** The worst files are `admin/page.tsx`, `ContestDashboardClient.tsx`, `ContestStatsClient.tsx` and `ReviewQueueClient.tsx`.
- [ ] **i18n:** `feather-jury-export-json` is untranslated in bn, and `feather-license-translators-p1` has an English gloss.
- [ ] **`admin/page.tsx` and `contests/new/page.tsx` are whole-page `"use client"`** (AGENTS.md 5.H).
- [ ] **`ArticleDiscussionModal` invalidates the unused `["contest-articles"]` key.**
- [ ] **`start-toolforge.sh` logs the SQLite `DATABASE_URL`** even when `DB_TYPE=mysql`.

## Ops and docs

- [ ] **Pre-deploy backup:** the AGENTS.md deploy steps still copy the SQLite files, and `mariadb-dump` isn't installed on the bastion. Document a one-off run of the backup job (`toolforge jobs run` with the `mariadb` image) as the pre-deploy step.
- [ ] **AGENTS.md:** the dev-login example uses port 8080, but through the Next dev server the backend must run on 8081.
