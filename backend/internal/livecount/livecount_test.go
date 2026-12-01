package livecount

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"feather-backend/internal/config"
	"feather-backend/internal/database"
	"feather-backend/internal/mwclient"
)

func setup(t *testing.T) (*database.DB, map[string]int64) {
	t.Helper()
	db, err := database.Connect(&config.Config{DBType: "sqlite", DatabaseURL: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(`INSERT INTO users (wiki_username, role) VALUES ('U', 'participant')`); err != nil {
		t.Fatal(err)
	}
	ids := map[string]int64{}
	contest := func(code, wiki string, end time.Time) int64 {
		res, err := db.Exec(`INSERT INTO contests (code, name, wiki_url, wiki_lang, start_date, end_date, status, created_by_id)
			VALUES (?, ?, ?, 'bn', ?, ?, 'active', 1)`, code, code, wiki, time.Now().Add(-48*time.Hour), end)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		return id
	}
	running := contest("run", "https://bn.wikipedia.org", time.Now().Add(24*time.Hour))
	ended := contest("old", "https://bn.wikipedia.org", time.Now().Add(-time.Hour))
	other := contest("en", "https://en.wikipedia.org", time.Now().Add(24*time.Hour))
	article := func(name string, contestID int64, title, status string) {
		res, err := db.Exec(`INSERT INTO articles (contest_id, title, submitter_id, status, byte_count, word_count) VALUES (?, ?, 1, ?, 10, 1)`, contestID, title, status)
		if err != nil {
			t.Fatal(err)
		}
		ids[name], _ = res.LastInsertId()
	}
	article("running", running, "নদী মাতৃক দেশ", "pending")
	article("runningAccepted", running, "Second Article", "accepted")
	article("ended", ended, "নদী মাতৃক দেশ", "pending")
	article("otherWiki", other, "নদী মাতৃক দেশ", "pending")
	return db, ids
}

func counts(t *testing.T, db *database.DB, id int64) (bytes, words int) {
	t.Helper()
	if err := db.QueryRow(`SELECT byte_count, word_count FROM articles WHERE id = ?`, id).Scan(&bytes, &words); err != nil {
		t.Fatal(err)
	}
	return
}

func TestEditOfTrackedArticleRefreshesRunningContestOnly(t *testing.T) {
	db, ids := setup(t)
	w := New(db.DB)
	w.Debounce = 0
	var fetched []string
	w.fetch = func(wikiURL, title string) (*mwclient.PageInfo, error) {
		fetched = append(fetched, wikiURL+"|"+title)
		return &mwclient.PageInfo{Exists: true, ByteSize: 5000, WordCount: 321}, nil
	}
	if err := w.reindex(); err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	// Underscores and a trailing-slash-free host must still match.
	w.handle(event{Type: "edit", Namespace: 0, Title: "নদী_মাতৃক_দেশ", ServerURL: "https://bn.wikipedia.org"}, now)
	// Ignored: talk namespace, log events, untracked titles.
	w.handle(event{Type: "edit", Namespace: 1, Title: "Second Article", ServerURL: "https://bn.wikipedia.org"}, now)
	w.handle(event{Type: "log", Namespace: 0, Title: "Second Article", ServerURL: "https://bn.wikipedia.org"}, now)
	w.handle(event{Type: "edit", Namespace: 0, Title: "Untracked", ServerURL: "https://bn.wikipedia.org"}, now)
	w.flush(now.Add(time.Second))

	if len(fetched) != 1 || fetched[0] != "https://bn.wikipedia.org|নদী মাতৃক দেশ" {
		t.Fatalf("fetched = %q, want exactly the edited bnwiki article", fetched)
	}
	if b, wc := counts(t, db, ids["running"]); b != 5000 || wc != 321 {
		t.Errorf("running contest article = %d bytes / %d words, want 5000/321", b, wc)
	}
	if b, wc := counts(t, db, ids["ended"]); b != 10 || wc != 1 {
		t.Errorf("ended contest article changed to %d/%d; counts must freeze when a contest ends", b, wc)
	}
	if b, wc := counts(t, db, ids["otherWiki"]); b != 10 || wc != 1 {
		t.Errorf("same title on another wiki changed to %d/%d", b, wc)
	}
}

func TestDebounceCoalescesEditBursts(t *testing.T) {
	db, _ := setup(t)
	w := New(db.DB)
	w.Debounce = 10 * time.Second
	calls := 0
	w.fetch = func(string, string) (*mwclient.PageInfo, error) {
		calls++
		return &mwclient.PageInfo{Exists: true, ByteSize: 1, WordCount: 1}, nil
	}
	if err := w.reindex(); err != nil {
		t.Fatal(err)
	}
	t0 := time.Now()
	for i := 0; i < 5; i++ {
		w.handle(event{Type: "edit", Title: "Second Article", ServerURL: "https://bn.wikipedia.org"}, t0.Add(time.Duration(i)*time.Second))
	}
	w.flush(t0.Add(8 * time.Second)) // last edit only 4s ago
	if calls != 0 {
		t.Fatalf("refreshed during an edit burst (%d calls)", calls)
	}
	w.flush(t0.Add(15 * time.Second))
	if calls != 1 {
		t.Fatalf("calls = %d after the burst settled, want 1", calls)
	}
}

func TestFollowParsesServerSentEvents(t *testing.T) {
	db, ids := setup(t)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(rw, ":ok\n\n")
		fmt.Fprint(rw, "event: message\nid: [{\"offset\":1}]\ndata: {\"type\":\"edit\",\"namespace\":0,\"title\":\"Unrelated\",\"server_url\":\"https://bn.wikipedia.org\"}\n\n")
		fmt.Fprint(rw, "event: message\nid: [{\"offset\":2}]\ndata: {\"type\":\"edit\",\"namespace\":0,\"title\":\"Second Article\",\"server_url\":\"https://bn.wikipedia.org\"}\n\n")
	}))
	defer srv.Close()

	w := New(db.DB)
	w.StreamURL = srv.URL
	w.Debounce = 0
	var mu sync.Mutex
	w.fetch = func(string, string) (*mwclient.PageInfo, error) {
		mu.Lock()
		defer mu.Unlock()
		return &mwclient.PageInfo{Exists: true, ByteSize: 777, WordCount: 77}, nil
	}
	if err := w.reindex(); err != nil {
		t.Fatal(err)
	}
	lastID := ""
	_ = w.follow(context.Background(), &lastID) // returns when the test server closes the stream
	if lastID != `[{"offset":2}]` {
		t.Errorf("lastID = %q, want the id of the last event (used to resume)", lastID)
	}
	w.flush(time.Now().Add(time.Second))
	if b, wc := counts(t, db, ids["runningAccepted"]); b != 777 || wc != 77 {
		t.Errorf("article = %d/%d after a streamed edit, want 777/77", b, wc)
	}
}
