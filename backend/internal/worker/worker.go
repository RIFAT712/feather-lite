package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"feather-backend/internal/config"
	"feather-backend/internal/models"
	"feather-backend/internal/mwclient"
)

type TalkQueueWorker struct {
	db       *sql.DB
	cfg      *config.Config
	notifyCh chan struct{}
	mu       sync.Mutex
	running  bool
	// lastEditAt records when the last talk-page edit was attempted, so
	// the worker can enforce Wikimedia's 1-edit-per-3-seconds limit even
	// when it wakes up immediately on a new submission.
	lastEditMu sync.Mutex
	lastEditAt time.Time

	// Circuit breaker for database errors (only touched by the worker
	// goroutine). A job whose status cannot be written is parked so it
	// does not stay at the head of the queue and starve every other job;
	// repeated failures pause the whole worker.
	parked      map[int64]time.Time // job id -> parked until
	dbErrStreak int
	pausedUntil time.Time
	lastAlarmAt time.Time
	now         func() time.Time // time source (tests)
}

const (
	parkDuration    = 15 * time.Minute // how long a job whose status write failed is skipped
	processingLease = 10 * time.Minute // a 'processing' job older than this is treated as orphaned
	pauseAfterErrs  = 3                // consecutive database failures before pausing the worker
	pauseDuration   = 5 * time.Minute
	alarmEvery      = 10 * time.Minute // throttle for the corruption alarm log line
	rateLimitHold   = 90 * time.Second // wait after a wiki "ratelimited" reply (its per-user window is 60s)
)

// isCorruptionError reports whether err is SQLite reporting a damaged
// database file (SQLITE_CORRUPT, e.g. "database disk image is malformed
// (779)"). Retrying such a write can never succeed.
func isCorruptionError(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "malformed") || strings.Contains(s, "corrupt")
}

// maxAuthHolds is how many times a job may be held for an expired
// submitter OAuth session before it is marked failed (instead of
// looping forever in 'queued'). A failed job can be retried from the
// Talk Queue Monitor after the submitter re-logs in.
const maxAuthHolds = 3

// authHoldShouldFail reports whether a job that has just been held for
// an expired submitter session should be marked failed instead of
// being re-queued for another hold.
func authHoldShouldFail(nextAttempt int) bool {
	return nextAttempt >= maxAuthHolds
}

// rateLimitDelay returns how long to wait before the next talk-page
// edit, given the time of the last edit attempt. It enforces the
// Wikimedia 1-edit-per-3-seconds rule.
func rateLimitDelay(lastEditAt, now time.Time) time.Duration {
	const minEditInterval = 3 * time.Second
	if lastEditAt.IsZero() {
		return 0
	}
	elapsed := now.Sub(lastEditAt)
	if elapsed >= minEditInterval {
		return 0
	}
	return minEditInterval - elapsed
}

func NewTalkQueueWorker(db *sql.DB, cfg *config.Config) *TalkQueueWorker {
	return &TalkQueueWorker{
		db:       db,
		cfg:      cfg,
		notifyCh: make(chan struct{}, 100),
		parked:   map[int64]time.Time{},
		now:      time.Now,
	}
}

// Notify pings the background worker that new jobs are ready in the database.
func (w *TalkQueueWorker) Notify() {
	select {
	case w.notifyCh <- struct{}{}:
	default:
	}
}

// Enqueue persists a job to the database queue and notifies the worker.
func (w *TalkQueueWorker) Enqueue(job models.TalkPageJob) bool {
	if w.db == nil {
		return false
	}

	// One job per article and contest. A failed job (including the
	// deliberately cancelled ones) is retried only by an organizer's
	// "Retry failed jobs", never re-created here by accepting the article.
	var exists int
	_ = w.db.QueryRow(`
		SELECT 1 FROM talk_page_jobs
		WHERE contest_id = ? AND article_id = ?
		LIMIT 1
	`, job.ContestID, job.ArticleID).Scan(&exists)
	if exists == 1 {
		return true // a job already exists
	}

	// requested_by_id is the user whose Wikimedia account makes the
	// edit (see processNextJob); NULL falls back to the submitter.
	var requestedBy any
	if job.RequestedByID > 0 {
		requestedBy = job.RequestedByID
	}
	_, err := w.db.Exec(`
		INSERT INTO talk_page_jobs (contest_id, article_id, title, status, attempts, error, requested_by_id)
		VALUES (?, ?, ?, 'queued', 0, '', ?)
	`, job.ContestID, job.ArticleID, job.Title, requestedBy)
	if err != nil {
		log.Printf("[TalkQueueWorker] Failed to enqueue job: %v", err)
		return false
	}
	w.Notify()
	return true
}

// Start spawns the rate-limited background worker (1 edit per 3 seconds max, Wikimedia rate limit).
// A Notify() wakes the worker immediately so a talk-page edit is made
// as soon as possible after a submission, instead of waiting for the
// next 3-second tick; the 3-second gap between edits is still enforced
// inside processNextJob, so bulk submissions stay within the limit.
func (w *TalkQueueWorker) Start(ctx context.Context) {
	w.mu.Lock()
	if w.running {
		w.mu.Unlock()
		return
	}
	w.running = true
	w.mu.Unlock()

	go func() {
		log.Println("[TalkQueueWorker] Throttled worker started (1 edit per 3.0s max, persistent queue).")
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				log.Println("[TalkQueueWorker] Stopping background worker...")
				return
			case <-ticker.C:
				w.processNextJob()
			case <-w.notifyCh:
				// New submission: process right away. The ticker
				// remains as a fallback for retries and for jobs
				// whose retry_after has just become due.
				w.processNextJob()
			}
		}
	}()
}

// waitForRateLimit sleeps until at least 3 seconds have passed since
// the last talk-page edit attempt, so immediate processing on Notify()
// never violates Wikimedia's rate limit.
func (w *TalkQueueWorker) waitForRateLimit() {
	w.lastEditMu.Lock()
	delay := rateLimitDelay(w.lastEditAt, time.Now())
	w.lastEditMu.Unlock()
	if delay > 0 {
		time.Sleep(delay)
	}
}

// markEditAttempted records the time of a talk-page edit attempt for
// rate limiting. It is called once per edit attempt, success or not.
func (w *TalkQueueWorker) markEditAttempted() {
	w.lastEditMu.Lock()
	w.lastEditAt = time.Now()
	w.lastEditMu.Unlock()
}

// getBackoffSeconds calculates exponential/stepped retry delay
func getBackoffSeconds(attempts int) int {
	switch {
	case attempts <= 1:
		return 15 // 15 seconds
	case attempts == 2:
		return 45 // 45 seconds
	case attempts == 3:
		return 120 // 2 minutes
	case attempts == 4:
		return 300 // 5 minutes
	case attempts == 5:
		return 600 // 10 minutes
	default:
		return 900 // 15 minutes max
	}
}

func (w *TalkQueueWorker) processNextJob() {
	if w.db == nil {
		return
	}
	now := w.now()
	if now.Before(w.pausedUntil) {
		return // circuit breaker open: the database keeps failing
	}
	var parkedIDs []any
	for id, until := range w.parked {
		if now.After(until) {
			delete(w.parked, id)
		} else {
			parkedIDs = append(parkedIDs, id)
		}
	}
	skipParked := ""
	if len(parkedIDs) > 0 {
		skipParked = "AND q.id NOT IN (?" + strings.Repeat(", ?", len(parkedIDs)-1) + ")"
	}

	// 0. Only this goroutine ever moves a job to 'processing', and it
	// always moves it on before returning. Any job still 'processing'
	// here was orphaned by a status write that failed (e.g. SQLITE_BUSY)
	// or by a crash, and would otherwise sit there forever: the worker
	// only picks 'queued' jobs and Enqueue() skips articles that have a
	// 'processing' job. Put such jobs back in the queue.
	// Only jobs whose processing lease has run out: a job another worker is
	// editing right now keeps its claim.
	if res, err := w.db.Exec("UPDATE talk_page_jobs SET status = 'queued' WHERE status = 'processing' AND (retry_after IS NULL OR retry_after < ?)",
		sqlTime(w.now())); err == nil {
		if n, _ := res.RowsAffected(); n > 0 {
			log.Printf("[TalkQueueWorker] Re-queued %d orphaned 'processing' job(s)", n)
		}
	}

	// 1. Fetch the oldest queued job that is eligible for retry (retry_after is past or null).
	// Jobs of active contests go first: a finished contest's backlog
	// (29k jobs for an ended contest on 1 Dec 2026) must not delay the
	// talk templates of contests that are running now. Then attempts ASC,
	// so retried jobs do not starve fresh ones, then id ASC.
	//
	// The talk-page edit is made with the OAuth token of the user who
	// caused the job (q.requested_by_id: the participant submitting
	// their own article, or the organizer who submitted on someone's
	// behalf / enqueued it). Jobs created before requested_by_id
	// existed fall back to the submitter. If that user has no usable
	// session, the platform owner (OWNER_USERNAME) edits instead; never
	// any other user.
	// The submitter's username fills $USER/$SUBMITTER placeholders.
	row := w.db.QueryRow(`
		SELECT q.id, q.contest_id, q.article_id, q.title, q.attempts,
		       c.name, c.wiki_url, c.wiki_lang, c.add_talk_template, COALESCE(c.talk_template_name, ''),
		       COALESCE(u.id, 0),
		       COALESCE(u.oauth_access_token, ''),
		       COALESCE(u.oauth_refresh_token, ''),
		       COALESCE(u.wiki_username, ''),
		       COALESCE(sub.wiki_username, '')
		FROM talk_page_jobs q
		JOIN contests c ON q.contest_id = c.id
		LEFT JOIN articles a ON q.article_id = a.id
		LEFT JOIN users sub ON a.submitter_id = sub.id
		LEFT JOIN users u ON u.id = COALESCE(q.requested_by_id, a.submitter_id)
		WHERE q.status = 'queued' AND c.status != 'deleted'
		  AND (q.retry_after IS NULL OR q.retry_after <= ?)
		  `+skipParked+`
		ORDER BY CASE WHEN c.status = 'active' THEN 0 ELSE 1 END, q.attempts ASC, q.id ASC
		LIMIT 1
	`, append([]any{sqlTime(now)}, parkedIDs...)...)

	var (
		jobID             int64
		contestID         int64
		articleID         int64
		title             string
		attempts          int
		contestName       string
		wikiURL           string
		wikiLang          string
		addTalkTemplate   int
		talkTemplateName  string
		editorUserID      int64
		oauthToken        string
		refreshToken      string
		editorUsername    string
		submitterUsername string
	)

	err := row.Scan(
		&jobID, &contestID, &articleID, &title, &attempts,
		&contestName, &wikiURL, &wikiLang, &addTalkTemplate, &talkTemplateName,
		&editorUserID,
		&oauthToken,
		&refreshToken,
		&editorUsername,
		&submitterUsername,
	)
	if err == sql.ErrNoRows {
		// Queue is empty, nothing to do
		return
	}
	if err != nil {
		log.Printf("[TalkQueueWorker] Error querying queue: %v", err)
		w.noteDBFailure(0, err)
		return
	}

	// No fallback to the contest creator's token or to any other
	// user's token. If the editor's token is missing or expired, the
	// job is held/failed below instead of being edited as someone else.

	// If talk template is disabled or template name is empty, mark done immediately
	if addTalkTemplate == 0 || strings.TrimSpace(talkTemplateName) == "" {
		w.setJobStatus(jobID, "UPDATE talk_page_jobs SET status = 'done', processed_at = CURRENT_TIMESTAMP WHERE id = ?", jobID)
		return
	}

	// 2. Refresh the editor's OAuth access token if expired and a refresh token is available
	if mwclient.IsTokenExpired(oauthToken) && refreshToken != "" && w.cfg != nil {
		log.Printf("[TalkQueueWorker] OAuth token expired for user ID %d (%s), refreshing via refresh_token...", editorUserID, editorUsername)
		if newAccess, newRefresh, ok := w.refreshUserToken(editorUserID, refreshToken); ok {
			oauthToken, refreshToken = newAccess, newRefresh
		}
	}

	// Editor never logged in again (or never authorized): edit as the
	// platform owner (OWNER_USERNAME) instead, so jobs do not wait forever.
	if (oauthToken == "" || mwclient.IsTokenExpired(oauthToken)) && w.cfg != nil && w.cfg.OwnerUsername != "" {
		if id, access, refresh, name, ok := w.ownerToken(); ok && id != editorUserID {
			log.Printf("[TalkQueueWorker] %s has no usable Wikimedia session; editing %s as the owner %s", editorUsername, title, name)
			editorUserID, oauthToken, refreshToken, editorUsername = id, access, refresh, name
		}
	}

	// If neither the editor's nor the owner's token is usable, hold the job.
	// After maxAuthHolds holds, mark it failed so it stops looping
	// forever in 'queued' and shows up in the Talk Queue Monitor;
	// a failed job can be retried after the user logs in again.
	if oauthToken == "" || mwclient.IsTokenExpired(oauthToken) {
		authErr := authExpiredError(editorUsername)
		nextAttempt := attempts + 1
		if authHoldShouldFail(nextAttempt) {
			log.Printf("[TalkQueueWorker] [Attempt %d Failed] %s: %s (auth expired, marking failed)", nextAttempt, title, authErr)
			w.setJobStatus(jobID, `
				UPDATE talk_page_jobs
				SET status = 'failed', attempts = ?, error = ?, processed_at = CURRENT_TIMESTAMP
				WHERE id = ?
			`, nextAttempt, authErr, jobID)
			return
		}
		log.Printf("[TalkQueueWorker] [Attempt %d Held] %s: %s (backing off 300s)", nextAttempt, title, authErr)
		w.setJobStatus(jobID, `
			UPDATE talk_page_jobs
			SET status = 'queued', attempts = ?, error = ?, retry_after = ?
			WHERE id = ?
		`, nextAttempt, authErr, sqlTime(time.Now().Add(300*time.Second)), jobID)
		return
	}

	// 3. Claim the job: only if it is still 'queued' (a second worker,
	// e.g. an overlapping pod during a restart, may have taken it), with a
	// lease in retry_after so recovery leaves it alone while it runs. If
	// the write fails the job is still 'queued'; skip it this round.
	res, err := w.db.Exec("UPDATE talk_page_jobs SET status = 'processing', retry_after = ? WHERE id = ? AND status = 'queued'",
		sqlTime(w.now().Add(processingLease)), jobID)
	if err != nil {
		log.Printf("[TalkQueueWorker] Failed to claim job %d: %v", jobID, err)
		w.noteDBFailure(jobID, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return
	}

	// 4. Format templates (support multiple templates newline-separated or JSON array) and substitute dynamic parameters
	templates := FormatTemplates(talkTemplateName)
	if len(templates) == 0 {
		w.setJobStatus(jobID, "UPDATE talk_page_jobs SET status = 'done', processed_at = CURRENT_TIMESTAMP WHERE id = ?", jobID)
		return
	}

	currentYear := fmt.Sprintf("%d", time.Now().Year())
	templates = SubstitutePlaceholders(templates, submitterUsername, title, contestName, currentYear)
	templatesBlock := strings.Join(templates, "\n")

	// 5. Determine Talk Page Title
	talkTitle := TalkPageTitle(title)

	// 6. Prepend templates to talk page via MediaWiki API, as the
	// editor. Enforce the 3-second rate limit first, so a Notify()
	// wake-up right after a submission never edits too soon after
	// the previous edit.
	summary := GetTalkEditSummary(wikiLang, wikiURL, templates)
	w.waitForRateLimit()
	editErr := prependTemplates(wikiURL, talkTitle, templatesBlock, summary, oauthToken)
	w.markEditAttempted()

	// If edit returned 401/expired, try a refresh on the fly once
	if editErr != nil && refreshToken != "" && w.cfg != nil &&
		(strings.Contains(editErr.Error(), "401") || strings.Contains(strings.ToLower(editErr.Error()), "expired")) {
		log.Printf("[TalkQueueWorker] Edit 401 unauthorized, attempting token refresh for user ID %d (%s)...", editorUserID, editorUsername)
		if newAccess, _, ok := w.refreshUserToken(editorUserID, refreshToken); ok {
			// Retry edit with refreshed token
			w.waitForRateLimit()
			editErr = prependTemplates(wikiURL, talkTitle, templatesBlock, summary, newAccess)
			w.markEditAttempted()
		}
	}

	if editErr == nil {
		// Success!
		log.Printf("[TalkQueueWorker] [Success] Added templates to %s on %s as %s", talkTitle, wikiURL, editorUsername)
		w.setJobStatus(jobID, `
			UPDATE talk_page_jobs
			SET status = 'done', processed_at = CURRENT_TIMESTAMP, error = '', retry_after = NULL
			WHERE id = ?
		`, jobID)
	} else if errors.Is(editErr, mwclient.ErrCaptchaRequired) {
		// Retrying cannot pass a CAPTCHA: fail now with the reason, so
		// the organizer sees it (and can retry once the account qualifies).
		log.Printf("[TalkQueueWorker] [Failed] %s on %s as %s: %v", talkTitle, wikiURL, editorUsername, editErr)
		w.setJobStatus(jobID, `
			UPDATE talk_page_jobs
			SET status = 'failed', attempts = ?, error = ?, processed_at = CURRENT_TIMESTAMP
			WHERE id = ?
		`, attempts+1, editErr.Error(), jobID)
	} else if strings.Contains(editErr.Error(), "(ratelimited)") {
		// The editor's own per-user wiki limit (new accounts: ~8 edits/min).
		// Not the job's fault: don't use up an attempt, and hold all of
		// this editor's queued jobs so they don't each hit the limit too.
		until := sqlTime(time.Now().Add(rateLimitHold))
		log.Printf("[TalkQueueWorker] [Rate limited] %s on %s as %s: holding this editor's jobs for %s", talkTitle, wikiURL, editorUsername, rateLimitHold)
		w.setJobStatus(jobID, `
			UPDATE talk_page_jobs SET status = 'queued', error = ?, retry_after = ? WHERE id = ?
		`, editErr.Error(), until, jobID)
		if _, err := w.db.Exec(`
			UPDATE talk_page_jobs SET retry_after = ?
			WHERE status = 'queued' AND (retry_after IS NULL OR retry_after < ?)
			  AND COALESCE(requested_by_id, (SELECT a.submitter_id FROM articles a WHERE a.id = talk_page_jobs.article_id)) = ?
		`, until, until, editorUserID); err != nil {
			log.Printf("[TalkQueueWorker] Could not hold rate-limited editor %d's jobs: %v", editorUserID, err)
		}
	} else {
		// Failure: increment attempt and keep in queue for retry
		nextAttempt := attempts + 1
		backoffSec := getBackoffSeconds(nextAttempt)
		errStr := editErr.Error()
		log.Printf("[TalkQueueWorker] [Attempt %d Failed] %s on %s: %s (retrying in %ds)", nextAttempt, talkTitle, wikiURL, errStr, backoffSec)

		if nextAttempt >= 8 {
			// After 8 attempts, mark as failed so organizers see it highlighted with error in UI
			w.setJobStatus(jobID, `
				UPDATE talk_page_jobs
				SET status = 'failed', attempts = ?, error = ?, processed_at = CURRENT_TIMESTAMP
				WHERE id = ?
			`, nextAttempt, errStr, jobID)
		} else {
			// Keep in queue and schedule retry with exponential backoff.
			w.setJobStatus(jobID, `
				UPDATE talk_page_jobs
				SET status = 'queued', attempts = ?, error = ?, retry_after = ?
				WHERE id = ?
			`, nextAttempt, errStr, sqlTime(time.Now().Add(time.Duration(backoffSec)*time.Second)), jobID)
		}
	}
}

// prependTemplates is the MediaWiki edit call; a variable so tests can
// exercise the queue without network access.
var prependTemplates = mwclient.PrependTemplatesToTalkPage

// sqlTime formats t as a UTC "YYYY-MM-DD HH:MM:SS" string: the format
// SQLite's CURRENT_TIMESTAMP and datetime() produce, and a literal
// MariaDB/MySQL accept for DATETIME columns. Passing a time.Time
// directly does not work with modernc.org/sqlite, which stores
// time.Time.String() ("... +0600 +06 m=+300.0"): that compares wrongly
// as text whenever the server's zone is not UTC.
func sqlTime(t time.Time) string {
	return t.UTC().Format("2006-01-02 15:04:05")
}

// TalkPageTitle returns the talk page of an article title. Submitted
// articles are main-namespace pages, so their talk page is always
// "Talk:<title>" (the canonical name works on every language wiki),
// even when the title itself contains a colon, e.g. "Star Wars: Andor".
func TalkPageTitle(title string) string {
	title = strings.TrimSpace(title)
	if strings.HasPrefix(strings.ToLower(title), "talk:") {
		return title
	}
	return "Talk:" + title
}

// authExpiredError is the job error shown when the editor's Wikimedia
// session cannot be used. It must keep the "Wikimedia OAuth session
// expired" prefix: startup recovery and the monitor UI match on it.
func authExpiredError(username string) string {
	if username == "" {
		return "Wikimedia OAuth session expired. The user who submitted this article needs to log in to Feather again to authorize the talk page edit."
	}
	return fmt.Sprintf("Wikimedia OAuth session expired. %s needs to log in to Feather again to authorize the talk page edit.", username)
}

// refreshUserToken exchanges a refresh token for a new access token and
// saves both to that user's row. When Wikimedia rejects the refresh
// token itself (revoked, already used, consumer changed), the dead
// token is cleared, so the user shows as needing to log in again
// instead of every job being held forever behind a token that can
// never work.
// ownerToken returns the platform owner's usable OAuth token, refreshing it
// if it has expired.
func (w *TalkQueueWorker) ownerToken() (id int64, access, refresh, name string, ok bool) {
	err := w.db.QueryRow(`SELECT id, COALESCE(oauth_access_token, ''), COALESCE(oauth_refresh_token, ''), wiki_username
		FROM users WHERE LOWER(wiki_username) = LOWER(?)`, w.cfg.OwnerUsername).Scan(&id, &access, &refresh, &name)
	if err != nil || access == "" {
		return 0, "", "", "", false
	}
	if mwclient.IsTokenExpired(access) {
		if refresh == "" {
			return 0, "", "", "", false
		}
		if access, refresh, ok = w.refreshUserToken(id, refresh); !ok {
			return 0, "", "", "", false
		}
	}
	return id, access, refresh, name, true
}

func (w *TalkQueueWorker) refreshUserToken(userID int64, refreshToken string) (string, string, bool) {
	newAccess, newRefresh, err := mwclient.RefreshAccessToken(w.cfg, refreshToken)
	if err != nil {
		log.Printf("[TalkQueueWorker] Token refresh failed for user ID %d: %v", userID, err)
		if errors.Is(err, mwclient.ErrRefreshTokenRejected) {
			_, _ = w.db.Exec("UPDATE users SET oauth_refresh_token = '' WHERE id = ? AND oauth_refresh_token = ?", userID, refreshToken)
		}
		return "", "", false
	}
	if _, err := w.db.Exec("UPDATE users SET oauth_access_token = ?, oauth_refresh_token = ? WHERE id = ?", newAccess, newRefresh, userID); err != nil {
		log.Printf("[TalkQueueWorker] Could not save refreshed token for user ID %d: %v", userID, err)
	} else {
		log.Printf("[TalkQueueWorker] Refreshed OAuth token for user ID %d", userID)
	}
	return newAccess, newRefresh, true
}

// setJobStatus runs a job status UPDATE, retrying briefly on failure
// (e.g. SQLITE_BUSY while a request handler holds the write lock).
// The old code ignored these errors, which is how jobs got stranded in
// 'processing'. Reports whether the write succeeded.
func (w *TalkQueueWorker) setJobStatus(jobID int64, query string, args ...any) bool {
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		if _, err = w.db.Exec(query, args...); err == nil {
			w.dbErrStreak = 0
			return true
		}
		if isCorruptionError(err) {
			break // a damaged file never accepts the write; don't retry
		}
		time.Sleep(time.Duration(attempt+1) * 200 * time.Millisecond)
	}
	log.Printf("[TalkQueueWorker] Failed to update status of job %d: %v", jobID, err)
	w.noteDBFailure(jobID, err)
	return false
}

// noteDBFailure is the circuit breaker. The job whose status could not be
// stored is parked for parkDuration: its attempts/retry_after were not
// saved, so it would otherwise be picked again on the next 3-second tick
// forever and block every job behind it (this is what happened with
// "database disk image is malformed (779)" on 1 Dec 2026). After
// pauseAfterErrs consecutive failures the worker pauses for pauseDuration.
// A corrupt database gets one loud, throttled alarm instead of log spam.
func (w *TalkQueueWorker) noteDBFailure(jobID int64, err error) {
	now := w.now()
	if jobID > 0 {
		w.parked[jobID] = now.Add(parkDuration)
	}
	w.dbErrStreak++
	if isCorruptionError(err) && now.Sub(w.lastAlarmAt) >= alarmEvery {
		w.lastAlarmAt = now
		log.Printf("[TalkQueueWorker] ALERT: the database file is corrupt (%v). Talk page jobs cannot be saved. "+
			"Stop the webservice and rebuild the database with scripts/repair_sqlite.py (see AGENTS.md).", err)
	}
	if w.dbErrStreak >= pauseAfterErrs {
		w.pausedUntil = now.Add(pauseDuration)
		w.dbErrStreak = 0
		log.Printf("[TalkQueueWorker] %d database failures in a row; pausing the queue for %s", pauseAfterErrs, pauseDuration)
	}
}

// FormatTemplates parses raw template configuration (newline-delimited or JSON array) and wraps in {{...}}
// Templates that are not a single transclusion are dropped (see isSingleTemplate).
func FormatTemplates(raw string) []string {
	var cleaned []string
	for _, t := range wrapTemplates(raw) {
		if !isSingleTemplate(t) {
			log.Printf("[TalkQueueWorker] Skipping talk template %q: not a single {{...}} transclusion", t)
			continue
		}
		cleaned = append(cleaned, t)
	}
	return cleaned
}

// InvalidTalkTemplates returns the configured talk templates that are not a
// single transclusion; settings containing any are refused.
func InvalidTalkTemplates(raw string) []string {
	var bad []string
	for _, t := range wrapTemplates(raw) {
		if !isSingleTemplate(t) {
			bad = append(bad, t)
		}
	}
	return bad
}

// wrapTemplates splits the raw configuration and wraps each entry in {{...}}.
func wrapTemplates(raw string) []string {
	var templates []string

	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "[") {
		_ = json.Unmarshal([]byte(trimmed), &templates)
	}

	if len(templates) == 0 {
		for _, line := range strings.Split(raw, "\n") {
			l := strings.TrimSpace(line)
			if l != "" {
				templates = append(templates, l)
			}
		}
	}

	var cleaned []string
	for _, t := range templates {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if !strings.HasPrefix(t, "{{") {
			t = "{{" + t
		}
		if !strings.HasSuffix(t, "}}") {
			t = t + "}}"
		}
		cleaned = append(cleaned, t)
	}
	return cleaned
}

// isSingleTemplate reports whether t is exactly one transclusion: its braces
// balance and the opening "{{" closes only at the very end. "X}} text {{Y"
// (which wraps to "{{X}} text {{Y}}") would otherwise prepend arbitrary
// wikitext under the editing user's name. Markup ("<!--", "<nowiki>") could
// hide braces from this count, so "<" is refused too.
func isSingleTemplate(t string) bool {
	if !strings.HasPrefix(t, "{{") || !strings.HasSuffix(t, "}}") || strings.ContainsAny(t, "<\n\r") {
		return false
	}
	depth := 0
	for i, r := range t {
		switch r {
		case '{':
			depth++
		case '}':
			depth--
		}
		if depth < 0 || (depth == 0 && i != len(t)-1) {
			return false
		}
	}
	return depth == 0
}

// SubstitutePlaceholders replaces $USER, $SUBMITTER, $TITLE, $ARTICLE, $CONTEST, $YEAR in templates
func SubstitutePlaceholders(templates []string, submitter, title, contest, year string) []string {
	// Values must not close the template or add parameters (a contest name is
	// free text). MediaWiki usernames and titles cannot contain these anyway.
	clean := strings.NewReplacer("{", "", "}", "", "|", "", "<", "", "\n", " ", "\r", "")
	submitter, title, contest = clean.Replace(submitter), clean.Replace(title), clean.Replace(contest)
	res := make([]string, len(templates))
	for i, t := range templates {
		t = strings.ReplaceAll(t, "$USER", submitter)
		t = strings.ReplaceAll(t, "$SUBMITTER", submitter)
		t = strings.ReplaceAll(t, "$TITLE", title)
		t = strings.ReplaceAll(t, "$ARTICLE", title)
		t = strings.ReplaceAll(t, "$CONTEST", contest)
		t = strings.ReplaceAll(t, "$YEAR", year)
		res[i] = t
	}
	return res
}

// GetTalkEditSummary returns the localized edit summary according to the contest wiki language.
// Default is English; supports Bengali (bn). The link target is always [[:m:Feather|...]];
// only the display text after the pipe is localized (e.g. ফেদার in Bengali).
func GetTalkEditSummary(wikiLang, wikiURL string, templates []string) string {
	templateList := strings.Join(templates, " ")
	lang := strings.ToLower(strings.TrimSpace(wikiLang))
	if lang == "" && strings.Contains(strings.ToLower(wikiURL), "bn.") {
		lang = "bn"
	}

	switch lang {
	case "bn":
		return fmt.Sprintf("[[:m:Feather|ফেদার]]-এর মাধ্যমে প্রতিযোগিতার টেমপ্লেট যুক্ত করা হচ্ছে: %s", templateList)
	default:
		return fmt.Sprintf("Adding contest templates via [[:m:Feather|Feather]]: %s", templateList)
	}
}
