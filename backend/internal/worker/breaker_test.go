package worker

import (
	"testing"
	"time"

	"feather-backend/internal/models"
)

// Reproduces the 1 Dec 2026 outage: every status write for one job fails
// with "database disk image is malformed". The old worker re-picked that
// job every 3 seconds forever and starved the queue.
func TestCorruptJobIsParkedAndQueueKeepsMoving(t *testing.T) {
	valid := testJWT(t, time.Now().Add(time.Hour).Unix())
	f := newQueueFixture(t, valid, "", "submitter") // job A (the stuck one)
	calls := stubEdits(t, nil)

	var contestID, jobA int64
	if err := f.db.QueryRow(`SELECT contest_id, id FROM talk_page_jobs`).Scan(&contestID, &jobA); err != nil {
		t.Fatal(err)
	}
	res, err := f.db.Exec(`INSERT INTO articles (contest_id, title, submitter_id, status) VALUES (?, 'Second', ?, 'pending')`, contestID, f.submitterID)
	if err != nil {
		t.Fatal(err)
	}
	artB, _ := res.LastInsertId()
	if !f.w.Enqueue(models.TalkPageJob{ContestID: contestID, ArticleID: artB, Title: "Second", RequestedByID: f.submitterID}) {
		t.Fatal("enqueue B")
	}
	<-f.w.notifyCh
	if _, err := f.db.Exec(`CREATE TRIGGER corrupt_a BEFORE UPDATE ON talk_page_jobs WHEN OLD.id = ` +
		itoa(jobA) + ` BEGIN SELECT RAISE(ABORT, 'database disk image is malformed'); END`); err != nil {
		t.Fatal(err)
	}

	clock := time.Now()
	f.w.now = func() time.Time { return clock }

	f.w.processNextJob() // picks A, cannot mark it processing -> parked
	if _, ok := f.w.parked[jobA]; !ok {
		t.Fatalf("job A was not parked after its status write failed")
	}
	f.w.processNextJob() // must now pick B instead of A again
	var statusB string
	_ = f.db.QueryRow(`SELECT status FROM talk_page_jobs WHERE article_id = ?`, artB).Scan(&statusB)
	if statusB != "done" || len(*calls) != 1 || (*calls)[0].title != "Talk:Second" {
		t.Fatalf("queue did not move past the broken job: B=%q edits=%d", statusB, len(*calls))
	}

	// After the park expires A is tried again; three failures in a row open the breaker.
	for i := 0; i < pauseAfterErrs; i++ {
		clock = clock.Add(parkDuration + time.Second)
		f.w.processNextJob()
	}
	if !clock.Before(f.w.pausedUntil) {
		t.Fatalf("worker not paused after %d consecutive database failures", pauseAfterErrs)
	}
	before := len(*calls)
	f.w.processNextJob()
	if len(*calls) != before {
		t.Fatalf("worker ran while paused")
	}
}

func TestIsCorruptionError(t *testing.T) {
	for _, s := range []string{"database disk image is malformed (779)", "SQLITE_CORRUPT: x"} {
		if !isCorruptionError(errString(s)) {
			t.Errorf("%q not recognised as corruption", s)
		}
	}
	if isCorruptionError(errString("database is locked (5) (SQLITE_BUSY)")) {
		t.Errorf("SQLITE_BUSY must stay retryable")
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func itoa(n int64) string {
	b := []byte{}
	if n == 0 {
		return "0"
	}
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// An ended contest's large backlog must not delay a running contest's jobs.
func TestActiveContestJobsGoFirst(t *testing.T) {
	valid := testJWT(t, time.Now().Add(time.Hour).Unix())
	f := newQueueFixture(t, valid, "", "submitter") // contest 'q1', status active, older job
	calls := stubEdits(t, nil)
	var activeContest int64
	_ = f.db.QueryRow(`SELECT contest_id FROM talk_page_jobs`).Scan(&activeContest)

	res, err := f.db.Exec(`INSERT INTO contests (code, name, wiki_url, wiki_lang, start_date, end_date, status, add_talk_template, talk_template_name, created_by_id)
		VALUES ('old', 'Old Contest', 'https://bn.wiktionary.org', 'bn', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, 'ended', 1, 'Old', ?)`, f.organizerID)
	if err != nil {
		t.Fatal(err)
	}
	ended, _ := res.LastInsertId()
	// Make the ended contest's backlog OLDER (lower ids) than the active job.
	if _, err := f.db.Exec(`UPDATE talk_page_jobs SET id = 1000`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		r, _ := f.db.Exec(`INSERT INTO articles (contest_id, title, submitter_id, status) VALUES (?, ?, ?, 'pending')`, ended, "Old"+itoa(int64(i)), f.submitterID)
		aid, _ := r.LastInsertId()
		if _, err := f.db.Exec(`INSERT INTO talk_page_jobs (id, contest_id, article_id, title, status, attempts, error) VALUES (?, ?, ?, ?, 'queued', 0, '')`, int64(i+1), ended, aid, "Old"+itoa(int64(i))); err != nil {
			t.Fatal(err)
		}
	}

	f.w.processNextJob()
	if len(*calls) != 1 || (*calls)[0].title != "Talk:Star Wars: Andor" {
		t.Fatalf("first edit went to %v, want the active contest's job", *calls)
	}
}
