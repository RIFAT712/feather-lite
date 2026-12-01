package worker

import (
	"context"
	"database/sql"
	"encoding/json"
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

	// Avoid duplicate active jobs for the same article in this contest
	var exists int
	_ = w.db.QueryRow(`
		SELECT 1 FROM talk_page_jobs
		WHERE contest_id = ? AND article_id = ? AND status IN ('queued', 'processing', 'done')
		LIMIT 1
	`, job.ContestID, job.ArticleID).Scan(&exists)
	if exists == 1 {
		return true // already queued, processing, or done
	}

	_, err := w.db.Exec(`
		INSERT INTO talk_page_jobs (contest_id, article_id, title, status, attempts, error)
		VALUES (?, ?, ?, 'queued', 0, '')
	`, job.ContestID, job.ArticleID, job.Title)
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

	// 1. Fetch the oldest queued job that is eligible for retry (retry_after is past or null)
	// Order by attempts ASC first so failed jobs do not starve fresh jobs, then id ASC
	//
	// The talk-page edit is made with the SUBMITTER's OAuth token, not
	// the contest creator's and never another user's: the edit must
	// appear as the person who submitted the article. The submitter's
	// username is only used to fill $USER/$SUBMITTER placeholders in
	// the template.
	row := w.db.QueryRow(`
		SELECT q.id, q.contest_id, q.article_id, q.title, q.attempts,
		       c.name, c.wiki_url, c.wiki_lang, c.add_talk_template, c.talk_template_name,
		       COALESCE(u.id, 0),
		       COALESCE(u.oauth_access_token, ''),
		       COALESCE(u.oauth_refresh_token, ''),
		       COALESCE(u.wiki_username, '')
		FROM talk_page_jobs q
		JOIN contests c ON q.contest_id = c.id
		LEFT JOIN articles a ON q.article_id = a.id
		LEFT JOIN users u ON a.submitter_id = u.id
		WHERE q.status = 'queued' AND c.status != 'deleted' 
		  AND (q.retry_after IS NULL OR q.retry_after <= CURRENT_TIMESTAMP)
		ORDER BY q.attempts ASC, q.id ASC
		LIMIT 1
	`)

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
		submitterUserID   int64
		oauthToken        string
		refreshToken      string
		submitterUsername string
	)

	err := row.Scan(
		&jobID, &contestID, &articleID, &title, &attempts,
		&contestName, &wikiURL, &wikiLang, &addTalkTemplate, &talkTemplateName,
		&submitterUserID,
		&oauthToken,
		&refreshToken,
		&submitterUsername,
	)
	if err == sql.ErrNoRows {
		// Queue is empty, nothing to do
		return
	}
	if err != nil {
		log.Printf("[TalkQueueWorker] Error querying queue: %v", err)
		return
	}

	// No fallback to the contest creator's token or to any other
	// user's token: the talk-page edit must be made by the submitter,
	// and only by the submitter. If their token is missing or expired,
	// the job is held/failed below instead of being edited as someone
	// else.

	// 2. Refresh the SUBMITTER's OAuth access token if expired and a refresh token is available
	if mwclient.IsTokenExpired(oauthToken) && refreshToken != "" && w.cfg != nil {
		log.Printf("[TalkQueueWorker] OAuth token expired for submitter ID %d (%s), refreshing via refresh_token...", submitterUserID, submitterUsername)
		newAccess, newRefresh, refErr := mwclient.RefreshAccessToken(w.cfg, refreshToken)
		if refErr == nil {
			oauthToken = newAccess
			refreshToken = newRefresh
			_, _ = w.db.Exec("UPDATE users SET oauth_access_token = ?, oauth_refresh_token = ? WHERE id = ?", newAccess, newRefresh, submitterUserID)
			log.Printf("[TalkQueueWorker] Successfully refreshed OAuth token for submitter ID %d (%s)", submitterUserID, submitterUsername)
		} else {
			log.Printf("[TalkQueueWorker] Token refresh failed for submitter ID %d (%s): %v", submitterUserID, submitterUsername, refErr)
		}
	}

	// If talk template is disabled or template name is empty, mark done immediately
	if addTalkTemplate == 0 || strings.TrimSpace(talkTemplateName) == "" {
		_, _ = w.db.Exec("UPDATE talk_page_jobs SET status = 'done', processed_at = CURRENT_TIMESTAMP WHERE id = ?", jobID)
		return
	}

	// If the submitter's token is missing or still expired (no valid
	// refresh token), hold the job — never edit as someone else.
	// After maxAuthHolds holds, mark it failed so it stops looping
	// forever in 'queued' and the submitter can see it and re-login;
	// a failed job can be retried after they re-login.
	if oauthToken == "" || mwclient.IsTokenExpired(oauthToken) {
		authErr := fmt.Sprintf("Wikimedia OAuth session expired. Submitter %s needs to re-login to authorize their talk page edit.", submitterUsername)
		if submitterUsername == "" {
			authErr = "Wikimedia OAuth session expired. The submitter needs to re-login to authorize their talk page edit."
		}
		nextAttempt := attempts + 1
		if authHoldShouldFail(nextAttempt) {
			log.Printf("[TalkQueueWorker] [Attempt %d Failed] %s: %s (submitter auth expired, marking failed)", nextAttempt, title, authErr)
			_, _ = w.db.Exec(`
				UPDATE talk_page_jobs
				SET status = 'failed', attempts = ?, error = ?, processed_at = CURRENT_TIMESTAMP
				WHERE id = ?
			`, nextAttempt, authErr, jobID)
			return
		}
		log.Printf("[TalkQueueWorker] [Attempt %d Held] %s: %s (backing off 300s)", nextAttempt, title, authErr)
		retryAfter := time.Now().Add(300 * time.Second)
		_, _ = w.db.Exec(`
			UPDATE talk_page_jobs
			SET status = 'queued', attempts = ?, error = ?, retry_after = ?
			WHERE id = ?
		`, nextAttempt, authErr, retryAfter, jobID)
		return
	}

	// 3. Mark job as processing
	_, _ = w.db.Exec("UPDATE talk_page_jobs SET status = 'processing' WHERE id = ?", jobID)

	// 4. Format templates (support multiple templates newline-separated or JSON array) and substitute dynamic parameters
	templates := FormatTemplates(talkTemplateName)
	if len(templates) == 0 {
		_, _ = w.db.Exec("UPDATE talk_page_jobs SET status = 'done', processed_at = CURRENT_TIMESTAMP WHERE id = ?", jobID)
		return
	}

	currentYear := fmt.Sprintf("%d", time.Now().Year())
	templates = SubstitutePlaceholders(templates, submitterUsername, title, contestName, currentYear)
	templatesBlock := strings.Join(templates, "\n")

	// 5. Determine Talk Page Title (MediaWiki canonical namespace Talk: resolves across all languages)
	talkTitle := title
	if !strings.HasPrefix(strings.ToLower(talkTitle), "talk:") && !strings.Contains(talkTitle, ":") {
		talkTitle = "Talk:" + talkTitle
	}

	// 6. Prepend templates to talk page via MediaWiki API, as the
	// submitter. Enforce the 3-second rate limit first, so a Notify()
	// wake-up right after a submission never edits too soon after
	// the previous edit.
	summary := GetTalkEditSummary(wikiLang, wikiURL, templates)
	w.waitForRateLimit()
	editErr := mwclient.PrependTemplatesToTalkPage(wikiURL, talkTitle, templatesBlock, summary, oauthToken)
	w.markEditAttempted()

	// If edit returned 401/expired, try a refresh on the fly once
	if editErr != nil && refreshToken != "" && w.cfg != nil &&
		(strings.Contains(editErr.Error(), "401") || strings.Contains(strings.ToLower(editErr.Error()), "expired")) {
		log.Printf("[TalkQueueWorker] Edit 401 unauthorized, attempting token refresh for submitter ID %d (%s)...", submitterUserID, submitterUsername)
		newAccess, newRefresh, refErr := mwclient.RefreshAccessToken(w.cfg, refreshToken)
		if refErr == nil {
			oauthToken = newAccess
			refreshToken = newRefresh
			_, _ = w.db.Exec("UPDATE users SET oauth_access_token = ?, oauth_refresh_token = ? WHERE id = ?", newAccess, newRefresh, submitterUserID)
			// Retry edit with refreshed token
			w.waitForRateLimit()
			editErr = mwclient.PrependTemplatesToTalkPage(wikiURL, talkTitle, templatesBlock, summary, oauthToken)
			w.markEditAttempted()
		}
	}

	if editErr == nil {
		// Success!
		log.Printf("[TalkQueueWorker] [Success] Added templates to %s on %s", talkTitle, wikiURL)
		_, _ = w.db.Exec(`
			UPDATE talk_page_jobs
			SET status = 'done', processed_at = CURRENT_TIMESTAMP, error = '', retry_after = NULL
			WHERE id = ?
		`, jobID)
	} else {
		// Failure: increment attempt and keep in queue for retry
		nextAttempt := attempts + 1
		backoffSec := getBackoffSeconds(nextAttempt)
		errStr := editErr.Error()
		log.Printf("[TalkQueueWorker] [Attempt %d Failed] %s on %s: %s (retrying in %ds)", nextAttempt, talkTitle, wikiURL, errStr, backoffSec)

		if nextAttempt >= 8 {
			// After 8 attempts, mark as failed so organizers see it highlighted with error in UI
			_, _ = w.db.Exec(`
				UPDATE talk_page_jobs
				SET status = 'failed', attempts = ?, error = ?, processed_at = CURRENT_TIMESTAMP
				WHERE id = ?
			`, nextAttempt, errStr, jobID)
		} else {
			// Keep in queue and schedule retry with exponential backoff.
			// retry_after is computed in Go, not with SQLite's
			// datetime(), so it also works on MariaDB/MySQL.
			retryAfter := time.Now().Add(time.Duration(backoffSec) * time.Second)
			_, _ = w.db.Exec(`
				UPDATE talk_page_jobs
				SET status = 'queued', attempts = ?, error = ?, retry_after = ?
				WHERE id = ?
			`, nextAttempt, errStr, retryAfter, jobID)
		}
	}
}

// FormatTemplates parses raw template configuration (newline-delimited or JSON array) and wraps in {{...}}
func FormatTemplates(raw string) []string {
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

// SubstitutePlaceholders replaces $USER, $SUBMITTER, $TITLE, $ARTICLE, $CONTEST, $YEAR in templates
func SubstitutePlaceholders(templates []string, submitter, title, contest, year string) []string {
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
// Default is English; supports Bengali (bn). Tool name is kept as Feather linked to [[:m:Feather|Feather]].
func GetTalkEditSummary(wikiLang, wikiURL string, templates []string) string {
	templateList := strings.Join(templates, " ")
	lang := strings.ToLower(strings.TrimSpace(wikiLang))
	if lang == "" && strings.Contains(strings.ToLower(wikiURL), "bn.") {
		lang = "bn"
	}

	switch lang {
	case "bn":
		return fmt.Sprintf("[[:m:Feather|Feather]]-এর মাধ্যমে প্রতিযোগিতার টেমপ্লেট যুক্ত করা হচ্ছে: %s", templateList)
	default:
		return fmt.Sprintf("Adding contest templates via [[:m:Feather|Feather]]: %s", templateList)
	}
}
