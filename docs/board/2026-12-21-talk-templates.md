# Board: smarter talk-page template addition (21 Dec 2026)

Backend team (Arif, Tanvir, Nadia, Joel, Rumana), two rounds as real agents; decision by Hasan (chair).

## Evidence (live data, read-only, 21 Dec 2026)

- Failed jobs in active contests: 67. 65 are CAPTCHA (hcaptcha) with `skipcaptcha=false`: 307p (hawiki) 31, bvyq (bnwiki) 29, ars6 (dtywiki) 4. 1 invalid title `Talk:বাৰ্তা:…` (aswiki: a talk page was accepted as an article). 1 expired session.
- Not the OAuth grant: `skipcaptcha` is in the `basic` grant (Meta, Special:ListGrants). On these wikis autoconfirmed, confirmed, bot and sysop have it.
- The templates hold no URLs, so the trigger is creating a missing talk page with an account that is not yet autoconfirmed.
- 12 of the 13 editors are autoconfirmed now (Fh.Fahim.Hasan is not): the failures were timing, new accounts.
- 30 of 307p's 31 failures are jobs Retry moved to the organizer (R1F4T) after the submitters' sessions expired; his local hawiki account was new then.
- Retry re-queues every failed job of the contest, cancelled ones included; the takeover UPDATE ignores its error.

## Rejected (unanimous)

- A shared bot account: breaks 5.M attribution, needs bot approval on every wiki, one credential with edit rights everywhere.
- Solving CAPTCHAs inside Feather: the queue runs with nobody present; ConfirmEdit widgets change (FancyCaptcha, hCaptcha).
- Mapping the talk namespace through siteinfo: once only main-namespace titles are accepted, `Talk:` is always right.
- Using the submitter's token for a real on-behalf job (5.M: the person who caused the edit makes it).

## Decision

| Point | Ruling | Who |
|---|---|---|
| Namespace | Reject ns≠0 titles at submission, an independent check (5.P) | unanimous |
| Retry | Skip jobs whose error starts with "Cancelled"; optional job id on the same endpoint; check the takeover's error | unanimous |
| CAPTCHA reply | Hold instead of fail: status stays `queued`, `retry_after` +6 h (`sqlTime`), `attempts`+1, error prefix `CAPTCHA hold:`, all writes via `setJobStatus`; one reply holds all of that editor's queued jobs in the contest (like the rate-limit branch) | unanimous; interval by Arif, Tanvir, Nadia |
| Cap | 28 holds (7 days), then `failed` | Arif, Tanvir, Nadia |
| Rights pre-check | Not built: the CAPTCHA reply is the wiki's own answer | chair, with Rumana |
| The 30 takeovers | Stay with R1F4T (allowed by 5.M, autoconfirmed now) | chair, with Nadia, Joel |
| Notification | To the job's editor, only when a hold expires; organizers see holds in the monitor | chair, with Rumana, Joel |
| "Add it myself" link | Not now (`preloadtext` only applies to `section=new`; `preload=` needs a page on every wiki); revisit if jobs still fail after 7 days | chair |

## Build order (one commit each, Linux binaries rebuilt for each)

1. `fix(submit)`: reject titles outside the main namespace (test with the বাৰ্তা: case).
2. `fix(talkqueue)`: Retry skips cancelled jobs, accepts one job id, checks the takeover error (test: a "Cancelled…" job stays failed).
3. `feat(worker)`: hold CAPTCHA-blocked jobs, every 6 h for 7 days (test in `queue_test.go`).
4. `feat(worker)`: notify the editor when a hold expires; update AGENTS.md 5.M.

## Data steps (through the monitor, not the database)

1. Confirm 307p, bvyq and ars6 hold no "Cancelled…" job (only 86be15 does).
2. An organizer deletes the aswiki `বাৰ্তা:…` article.
3. Press Retry in 307p, bvyq and ars6: the editors are autoconfirmed now.
4. An hour later only Fh.Fahim.Hasan's jobs should show CAPTCHA again; after commit 3 is live, press Retry once more and they wait in the hold.
