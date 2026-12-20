package worker

import (
	"errors"
	"feather-backend/internal/mwclient"
	"strings"
	"testing"
	"time"

	"feather-backend/internal/config"
	"feather-backend/internal/database"
	"feather-backend/internal/models"
)

func TestTalkPageTitle(t *testing.T) {
	cases := map[string]string{
		"বাংলাদেশ":         "Talk:বাংলাদেশ",
		"Star Wars: Andor": "Talk:Star Wars: Andor", // a colon in the title must not skip the Talk: prefix
		"Talk:Foo":         "Talk:Foo",
		"talk:Foo":         "talk:Foo",
		"  Padded  ":       "Talk:Padded",
	}
	for in, want := range cases {
		if got := TalkPageTitle(in); got != want {
			t.Errorf("TalkPageTitle(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSQLTimeComparesWithSQLiteTimestamps(t *testing.T) {
	cfg := &config.Config{DBType: "sqlite", DatabaseURL: ":memory:"}
	db, err := database.Connect(cfg)
	if err != nil {
		t.Fatalf("database.Connect: %v", err)
	}
	defer db.Close()

	// A non-UTC local time must still compare correctly against
	// SQLite's UTC CURRENT_TIMESTAMP.
	dhaka := time.FixedZone("BST", 6*60*60)
	var past, future int
	if err := db.QueryRow(`SELECT ? <= CURRENT_TIMESTAMP, ? <= CURRENT_TIMESTAMP`,
		sqlTime(time.Now().In(dhaka).Add(-time.Minute)),
		sqlTime(time.Now().In(dhaka).Add(time.Hour)),
	).Scan(&past, &future); err != nil {
		t.Fatalf("query: %v", err)
	}
	if past != 1 || future != 0 {
		t.Errorf("sqlTime comparison: past<=now=%d (want 1), future<=now=%d (want 0)", past, future)
	}
	if got := sqlTime(time.Date(2026, 12, 1, 10, 0, 0, 0, dhaka)); got != "2026-12-01 04:00:00" {
		t.Errorf("sqlTime = %q, want UTC 2026-12-01 04:00:00", got)
	}
}

// queueFixture seeds a contest with talk templates enabled, a
// submitter, an organizer and one queued job.
type queueFixture struct {
	db          *database.DB
	w           *TalkQueueWorker
	articleID   int64
	submitterID int64
	organizerID int64
}

func newQueueFixture(t *testing.T, submitterToken, organizerToken, requestedBy string) *queueFixture {
	t.Helper()
	cfg := &config.Config{DBType: "sqlite", DatabaseURL: ":memory:", OwnerUsername: "Owner"}
	db, err := database.Connect(cfg)
	if err != nil {
		t.Fatalf("database.Connect: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	// One connection: every pooled connection to ":memory:" would
	// otherwise be a separate empty database.
	db.SetMaxOpenConns(1)

	f := &queueFixture{db: db}
	res, err := db.Exec(`INSERT INTO users (wiki_username, role, oauth_access_token, oauth_refresh_token) VALUES ('Submitter', 'participant', ?, '')`, submitterToken)
	if err != nil {
		t.Fatalf("insert submitter: %v", err)
	}
	f.submitterID, _ = res.LastInsertId()
	res, err = db.Exec(`INSERT INTO users (wiki_username, role, oauth_access_token, oauth_refresh_token) VALUES ('Organizer', 'participant', ?, '')`, organizerToken)
	if err != nil {
		t.Fatalf("insert organizer: %v", err)
	}
	f.organizerID, _ = res.LastInsertId()

	res, err = db.Exec(`INSERT INTO contests (code, name, wiki_url, wiki_lang, start_date, end_date, status, add_talk_template, talk_template_name, created_by_id)
		VALUES ('q1', 'Queue Contest', 'https://bn.wikipedia.org', 'bn', CURRENT_TIMESTAMP, ?, 'active', 1, 'Contest|user=$USER', ?)`, sqlTime(time.Now().Add(30*24*time.Hour)), f.organizerID)
	if err != nil {
		t.Fatalf("insert contest: %v", err)
	}
	contestID, _ := res.LastInsertId()
	res, err = db.Exec(`INSERT INTO articles (contest_id, title, submitter_id, status) VALUES (?, 'Star Wars: Andor', ?, 'pending')`, contestID, f.submitterID)
	if err != nil {
		t.Fatalf("insert article: %v", err)
	}
	f.articleID, _ = res.LastInsertId()

	f.w = NewTalkQueueWorker(db.DB, cfg)
	job := models.TalkPageJob{ContestID: contestID, ArticleID: f.articleID, Title: "Star Wars: Andor"}
	switch requestedBy {
	case "organizer":
		job.RequestedByID = f.organizerID
	case "submitter":
		job.RequestedByID = f.submitterID
	}
	if !f.w.Enqueue(job) {
		t.Fatalf("Enqueue failed")
	}
	<-f.w.notifyCh // drain Notify(); the test drives processNextJob itself
	return f
}

func (f *queueFixture) job(t *testing.T) (status string, attempts int, jobErr string) {
	t.Helper()
	if err := f.db.QueryRow(`SELECT status, attempts, COALESCE(error, '') FROM talk_page_jobs WHERE article_id = ?`, f.articleID).
		Scan(&status, &attempts, &jobErr); err != nil {
		t.Fatalf("query job: %v", err)
	}
	return
}

type editCall struct{ wikiURL, title, block, summary, token string }

func stubEdits(t *testing.T, err error) *[]editCall {
	t.Helper()
	var calls []editCall
	orig := prependTemplates
	prependTemplates = func(wikiURL, talkTitle, templatesBlock, summary, oauthToken string) error {
		calls = append(calls, editCall{wikiURL, talkTitle, templatesBlock, summary, oauthToken})
		return err
	}
	t.Cleanup(func() { prependTemplates = orig })
	return &calls
}

func TestOnBehalfJobEditsAsRequestingOrganizer(t *testing.T) {
	valid := testJWT(t, time.Now().Add(time.Hour).Unix())
	f := newQueueFixture(t, "", valid, "organizer") // the submitter never logged in
	calls := stubEdits(t, nil)

	f.w.processNextJob()

	if status, _, jobErr := f.job(t); status != "done" {
		t.Fatalf("job status = %q (error %q), want done", status, jobErr)
	}
	if len(*calls) != 1 {
		t.Fatalf("edits = %d, want 1", len(*calls))
	}
	c := (*calls)[0]
	if c.token != valid {
		t.Errorf("edit made with the wrong token")
	}
	if c.title != "Talk:Star Wars: Andor" {
		t.Errorf("edited %q, want the talk page Talk:Star Wars: Andor", c.title)
	}
	if c.block != "{{Contest|user=Submitter}}" {
		t.Errorf("template block = %q, want $USER filled with the submitter", c.block)
	}
}

func TestLegacyJobWithoutRequesterEditsAsSubmitter(t *testing.T) {
	sub := testJWT(t, time.Now().Add(time.Hour).Unix())
	org := testJWT(t, time.Now().Add(2*time.Hour).Unix())
	f := newQueueFixture(t, sub, org, "") // requested_by_id NULL, as for jobs queued before this change
	calls := stubEdits(t, nil)

	f.w.processNextJob()

	if len(*calls) != 1 || (*calls)[0].token != sub {
		t.Fatalf("a legacy job must edit with the submitter's token; edits=%d", len(*calls))
	}
}

func TestExpiredRequesterIsHeldThenFailedNeverEditsAsSomeoneElse(t *testing.T) {
	expired := testJWT(t, time.Now().Add(-time.Hour).Unix())
	valid := testJWT(t, time.Now().Add(time.Hour).Unix())
	f := newQueueFixture(t, expired, valid, "submitter")
	calls := stubEdits(t, nil)

	for hold := 1; hold <= maxAuthHolds; hold++ {
		f.w.processNextJob()
		if _, err := f.db.Exec(`UPDATE talk_page_jobs SET retry_after = NULL`); err != nil {
			t.Fatal(err)
		}
	}
	status, attempts, jobErr := f.job(t)
	if status != "failed" || attempts != maxAuthHolds || !strings.Contains(jobErr, "Wikimedia OAuth session expired") || !strings.Contains(jobErr, "Submitter") {
		t.Fatalf("status=%q attempts=%d err=%q, want failed/%d naming the submitter", status, attempts, jobErr, maxAuthHolds)
	}
	if len(*calls) != 0 {
		t.Fatalf("an edit was made with someone else's token")
	}
}

func TestOrphanedProcessingJobIsRequeuedAndDone(t *testing.T) {
	valid := testJWT(t, time.Now().Add(time.Hour).Unix())
	f := newQueueFixture(t, valid, "", "submitter")
	calls := stubEdits(t, nil)

	// The old failure mode: the final status write was lost and the
	// job is stranded in 'processing'.
	if _, err := f.db.Exec(`UPDATE talk_page_jobs SET status = 'processing'`); err != nil {
		t.Fatal(err)
	}
	f.w.processNextJob()

	if status, _, _ := f.job(t); status != "done" || len(*calls) != 1 {
		t.Fatalf("orphaned job: status=%q edits=%d, want done/1", status, len(*calls))
	}
}

func TestEditFailureBacksOffWithUTCRetryAfter(t *testing.T) {
	valid := testJWT(t, time.Now().Add(time.Hour).Unix())
	f := newQueueFixture(t, valid, "", "submitter")
	stubEdits(t, errors.New("mediawiki edit error: read-only (readonly)"))

	f.w.processNextJob()

	status, attempts, jobErr := f.job(t)
	if status != "queued" || attempts != 1 || jobErr == "" {
		t.Fatalf("after failed edit: status=%q attempts=%d err=%q, want queued/1/non-empty", status, attempts, jobErr)
	}
	var retryAfter string
	var due int
	if err := f.db.QueryRow(`SELECT retry_after, retry_after <= CURRENT_TIMESTAMP FROM talk_page_jobs WHERE article_id = ?`, f.articleID).Scan(&retryAfter, &due); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(retryAfter, "m=") || strings.Contains(retryAfter, "+") || due != 0 {
		t.Fatalf("retry_after = %q (due now: %d), want a plain future UTC timestamp", retryAfter, due)
	}

	// Not picked again before the backoff elapses.
	calls := stubEdits(t, nil)
	f.w.processNextJob()
	if len(*calls) != 0 {
		t.Fatalf("job retried before retry_after")
	}
}

// Two workers (old and new pod during a restart) must never edit the same
// talk page twice: recovery leaves a job with a live processing lease
// alone, and a job that is no longer 'queued' cannot be claimed.
func TestLiveProcessingJobIsNotStolen(t *testing.T) {
	valid := testJWT(t, time.Now().Add(time.Hour).Unix())
	f := newQueueFixture(t, valid, "", "submitter")
	calls := stubEdits(t, nil)

	lease := sqlTime(time.Now().Add(5 * time.Minute))
	if _, err := f.db.Exec(`UPDATE talk_page_jobs SET status = 'processing', retry_after = ?`, lease); err != nil {
		t.Fatal(err)
	}
	f.w.processNextJob()
	if status, _, _ := f.job(t); status != "processing" || len(*calls) != 0 {
		t.Fatalf("job held by another worker: status=%q edits=%d, want processing/0", status, len(*calls))
	}

	// Once the lease has run out it is an orphan and is finished normally.
	if _, err := f.db.Exec(`UPDATE talk_page_jobs SET retry_after = ?`, sqlTime(time.Now().Add(-time.Minute))); err != nil {
		t.Fatal(err)
	}
	f.w.processNextJob()
	if status, _, _ := f.job(t); status != "done" || len(*calls) != 1 {
		t.Fatalf("expired lease: status=%q edits=%d, want done/1", status, len(*calls))
	}
}

// Accepting an article must not re-create a job that failed or was cancelled.
func TestEnqueueDoesNotRecreateFailedJob(t *testing.T) {
	valid := testJWT(t, time.Now().Add(time.Hour).Unix())
	f := newQueueFixture(t, valid, "", "submitter")
	if _, err := f.db.Exec(`UPDATE talk_page_jobs SET status = 'failed', error = 'Cancelled'`); err != nil {
		t.Fatal(err)
	}
	var contestID int64
	_ = f.db.QueryRow(`SELECT contest_id FROM talk_page_jobs`).Scan(&contestID)
	f.w.Enqueue(models.TalkPageJob{ContestID: contestID, ArticleID: f.articleID, Title: "X"})
	var n int
	_ = f.db.QueryRow(`SELECT COUNT(*) FROM talk_page_jobs`).Scan(&n)
	if n != 1 {
		t.Fatalf("Enqueue re-created a failed job: %d jobs", n)
	}
}

// A wiki rate limit is the editor's, not the job's: no attempt is used and
// the editor's other queued jobs wait too, instead of each hitting the limit.
func TestRateLimitHoldsEditorWithoutUsingAttempt(t *testing.T) {
	valid := testJWT(t, time.Now().Add(time.Hour).Unix())
	f := newQueueFixture(t, valid, "", "submitter")
	if _, err := f.db.Exec(`INSERT INTO talk_page_jobs (contest_id, article_id, title, status, attempts, error, requested_by_id)
		SELECT contest_id, article_id, 'Second', 'queued', 0, '', requested_by_id FROM talk_page_jobs`); err != nil {
		t.Fatal(err)
	}
	calls := stubEdits(t, errors.New("mediawiki edit error: You've exceeded your rate limit. (ratelimited)"))
	f.w.processNextJob()
	f.w.processNextJob()
	if len(*calls) != 1 {
		t.Fatalf("edits = %d, want 1 (second job must wait for the hold)", len(*calls))
	}
	var held, attempts int
	_ = f.db.QueryRow(`SELECT COUNT(*), SUM(attempts) FROM talk_page_jobs WHERE status = 'queued' AND retry_after > ?`, sqlTime(time.Now())).Scan(&held, &attempts)
	if held != 2 || attempts != 0 {
		t.Fatalf("held=%d attempts=%d, want 2/0", held, attempts)
	}
}

// A CAPTCHA can never be passed by retrying: the job fails at once with the reason.
func TestCaptchaFailsJobImmediately(t *testing.T) {
	valid := testJWT(t, time.Now().Add(time.Hour).Unix())
	f := newQueueFixture(t, valid, "", "submitter")
	stubEdits(t, mwclient.ErrCaptchaRequired)
	f.w.processNextJob()
	if status, _, jobErr := f.job(t); status != "failed" || !strings.Contains(jobErr, "CAPTCHA") {
		t.Fatalf("status=%q err=%q, want failed with CAPTCHA reason", status, jobErr)
	}
}

// An expired contest still marked 'active' (nothing flips the status when
// end_date passes) must not delay a running contest's jobs (AGENTS.md 5.M).
func TestRunningContestJobsBeforeExpiredActiveContest(t *testing.T) {
	valid := testJWT(t, time.Now().Add(time.Hour).Unix())
	f := newQueueFixture(t, valid, "", "submitter")
	calls := stubEdits(t, nil)
	// q1 ended yesterday but its status was never changed from 'active'.
	if _, err := f.db.Exec(`UPDATE contests SET end_date = ? WHERE code = 'q1'`, sqlTime(time.Now().Add(-24*time.Hour))); err != nil {
		t.Fatal(err)
	}

	res, err := f.db.Exec(`INSERT INTO contests (code, name, wiki_url, wiki_lang, start_date, end_date, status, add_talk_template, talk_template_name, created_by_id)
		VALUES ('q2', 'Running Contest', 'https://bn.wikipedia.org', 'bn', CURRENT_TIMESTAMP, ?, 'active', 1, 'Contest|user=$USER', ?)`,
		sqlTime(time.Now().Add(7*24*time.Hour)), f.organizerID)
	if err != nil {
		t.Fatal(err)
	}
	running, _ := res.LastInsertId()
	res, err = f.db.Exec(`INSERT INTO articles (contest_id, title, submitter_id, status) VALUES (?, 'Running Article', ?, 'pending')`, running, f.submitterID)
	if err != nil {
		t.Fatal(err)
	}
	art, _ := res.LastInsertId()
	if !f.w.Enqueue(models.TalkPageJob{ContestID: running, ArticleID: art, Title: "Running Article", RequestedByID: f.submitterID}) {
		t.Fatal("Enqueue failed")
	}
	<-f.w.notifyCh

	f.w.processNextJob()

	if len(*calls) != 1 || (*calls)[0].title != "Talk:Running Article" {
		t.Fatalf("first edit = %+v, want the running contest's article", *calls)
	}
}
