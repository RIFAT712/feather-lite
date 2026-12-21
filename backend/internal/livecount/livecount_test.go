package livecount

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"feather-backend/internal/config"
	"feather-backend/internal/database"
	"feather-backend/internal/datagen"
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

// pages is a fake wiki: title -> metrics; redirects: title -> target.
func fakeWiki(w *Watcher, pages map[string]*mwclient.PageInfo, redirects map[string]string, fetched *[]string) {
	w.fetch = func(_ string, title string) (*mwclient.PageInfo, error) {
		*fetched = append(*fetched, title)
		if to, ok := redirects[title]; ok {
			return &mwclient.PageInfo{Exists: true, IsRedirect: true, ByteSize: 104, WordCount: 7, Title: title + "->" + to}, nil
		}
		if p, ok := pages[title]; ok {
			return p, nil
		}
		return &mwclient.PageInfo{Exists: false}, nil
	}
	w.resolve = func(_ string, titles []string) (map[string]string, error) {
		out := map[string]string{}
		for _, t := range titles {
			if to, ok := redirects[t]; ok {
				out[t] = to
			}
		}
		return out, nil
	}
}

func TestMoveEventIsFollowed(t *testing.T) {
	db, ids := setup(t)
	w := New(db.DB)
	w.Debounce = 0
	var fetched []string
	pages := map[string]*mwclient.PageInfo{"Moved Article": {Exists: true, ByteSize: 4000, WordCount: 400}}
	fakeWiki(w, pages, map[string]string{"Second Article": "Moved Article"}, &fetched)
	if err := w.reindex(); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	w.handle(event{Type: "log", LogType: "move", Namespace: 0, Title: "Second Article", ServerURL: "https://bn.wikipedia.org",
		LogParams: []byte(`{"target":"Moved Article","noredir":"0"}`)}, now)
	w.flush(now.Add(time.Second))
	if b, wc := counts(t, db, ids["runningAccepted"]); b != 4000 || wc != 400 {
		t.Fatalf("after the move = %d/%d, want the moved page's 4000/400", b, wc)
	}

	// Edits at the new title now refresh the submitted article.
	pages["Moved Article"] = &mwclient.PageInfo{Exists: true, ByteSize: 6000, WordCount: 600}
	w.handle(event{Type: "edit", Namespace: 0, Title: "Moved_Article", ServerURL: "https://bn.wikipedia.org"}, now)
	w.flush(now.Add(2 * time.Second))
	if b, wc := counts(t, db, ids["runningAccepted"]); b != 6000 || wc != 600 {
		t.Fatalf("after an edit at the new title = %d/%d, want 6000/600", b, wc)
	}
	// Re-indexing (every minute) must not forget the move.
	if err := w.reindex(); err != nil {
		t.Fatal(err)
	}
	pages["Moved Article"] = &mwclient.PageInfo{Exists: true, ByteSize: 7000, WordCount: 700}
	w.handle(event{Type: "edit", Namespace: 0, Title: "Moved Article", ServerURL: "https://bn.wikipedia.org"}, now)
	w.flush(now.Add(3 * time.Second))
	if b, wc := counts(t, db, ids["runningAccepted"]); b != 7000 || wc != 700 {
		t.Fatalf("after reindex + edit = %d/%d, want 7000/700", b, wc)
	}
}

func TestRedirectNeverOverwritesCounts(t *testing.T) {
	db, ids := setup(t)
	w := New(db.DB)
	w.Debounce = 0
	var fetched []string
	// The move was missed; an edit to the redirect left behind arrives.
	pages := map[string]*mwclient.PageInfo{"New Title": {Exists: true, ByteSize: 9000, WordCount: 900}}
	fakeWiki(w, pages, map[string]string{"Second Article": "New Title"}, &fetched)
	if err := w.reindex(); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	w.handle(event{Type: "edit", Namespace: 0, Title: "Second Article", ServerURL: "https://bn.wikipedia.org"}, now)
	w.flush(now.Add(time.Second))
	if b, wc := counts(t, db, ids["runningAccepted"]); b != 9000 || wc != 900 {
		t.Fatalf("= %d/%d, want the redirect target's 9000/900 (never the redirect's 104/7)", b, wc)
	}

	// If the target cannot be resolved, the last counts stay.
	w2 := New(db.DB)
	w2.Debounce = 0
	fakeWiki(w2, map[string]*mwclient.PageInfo{}, map[string]string{"নদী মাতৃক দেশ": ""}, &fetched)
	if err := w2.reindex(); err != nil {
		t.Fatal(err)
	}
	w2.handle(event{Type: "edit", Namespace: 0, Title: "নদী মাতৃক দেশ", ServerURL: "https://bn.wikipedia.org"}, now)
	w2.flush(now.Add(time.Second))
	if b, wc := counts(t, db, ids["running"]); b != 10 || wc != 1 {
		t.Fatalf("= %d/%d, want the last known 10/1", b, wc)
	}
}

func TestSweepFindsMissedMoves(t *testing.T) {
	db, ids := setup(t)
	w := New(db.DB)
	w.Debounce = 0
	var fetched []string
	pages := map[string]*mwclient.PageInfo{
		"নতুন শিরোনাম":   {Exists: true, ByteSize: 3000, WordCount: 300},
		"Second Article": {Exists: true, ByteSize: 10, WordCount: 1},
	}
	fakeWiki(w, pages, map[string]string{"নদী মাতৃক দেশ": "নতুন শিরোনাম"}, &fetched)
	if err := w.reindex(); err != nil {
		t.Fatal(err)
	}
	w.sweepMoves()
	w.flush(time.Now())
	if b, wc := counts(t, db, ids["running"]); b != 3000 || wc != 300 {
		t.Fatalf("moved article = %d/%d after the sweep, want 3000/300", b, wc)
	}
	if b, wc := counts(t, db, ids["ended"]); b != 10 || wc != 1 {
		t.Errorf("ended contest's copy changed to %d/%d", b, wc)
	}
	for _, f := range fetched {
		if f == "Second Article" {
			t.Errorf("the sweep refreshed an article that was not moved")
		}
	}
}

func TestStartupRefreshRecountsRunningContests(t *testing.T) {
	db, ids := setup(t)
	w := New(db.DB)
	RefreshGap = 0
	var fetched []string
	w.fetch = func(_ string, title string) (*mwclient.PageInfo, error) {
		fetched = append(fetched, title)
		return &mwclient.PageInfo{Exists: true, ByteSize: 8000, WordCount: 955}, nil
	}
	if err := w.reindex(); err != nil {
		t.Fatal(err)
	}
	w.refreshAll(context.Background())
	for _, name := range []string{"running", "runningAccepted", "otherWiki"} {
		if b, wc := counts(t, db, ids[name]); b != 8000 || wc != 955 {
			t.Errorf("%s = %d/%d after the startup refresh, want 8000/955", name, b, wc)
		}
	}
	if b, wc := counts(t, db, ids["ended"]); b != 10 || wc != 1 {
		t.Errorf("ended contest's article changed to %d/%d; counts must stay frozen", b, wc)
	}
	if len(fetched) != 3 {
		t.Errorf("fetched %d pages, want one request per tracked article (3)", len(fetched))
	}
}

// A recount that changes nothing must not clear cached statistics, and a
// real change clears only the contests it touched.
func TestRefreshBumpsOnlyChangedContests(t *testing.T) {
	db, _ := setup(t)
	var run, other int64
	_ = db.QueryRow(`SELECT id FROM contests WHERE code = 'run'`).Scan(&run)
	_ = db.QueryRow(`SELECT id FROM contests WHERE code = 'en'`).Scan(&other)
	w := New(db.DB)
	words := 1
	w.fetch = func(string, string) (*mwclient.PageInfo, error) {
		return &mwclient.PageInfo{Exists: true, ByteSize: 10, WordCount: words}, nil
	}
	if err := w.reindex(); err != nil {
		t.Fatal(err)
	}
	tg := *w.tracked[key("https://bn.wikipedia.org", "নদী মাতৃক দেশ")]
	before, beforeOther := datagen.ContestsGen([]int64{run}), datagen.ContestsGen([]int64{other})
	if err := w.refresh(tg); err != nil {
		t.Fatal(err)
	}
	if datagen.ContestsGen([]int64{run}) != before {
		t.Fatal("an unchanged recount cleared the contest's cached statistics")
	}
	words = 2
	if err := w.refresh(tg); err != nil {
		t.Fatal(err)
	}
	if datagen.ContestsGen([]int64{run}) == before {
		t.Fatal("a changed word count did not clear the contest's cached statistics")
	}
	if datagen.ContestsGen([]int64{other}) != beforeOther {
		t.Fatal("a change on bnwiki cleared another contest's cached statistics")
	}
}

// A global rename arrives once from meta (gblrename/rename, Special namespace)
// and again as a local renameuser entry on every attached wiki; only the meta
// event renames the Feather user. The JSON is a real stream event's shape.
func TestGlobalRenameEventCallsOnRenameOnce(t *testing.T) {
	w := New(nil)
	var got [][2]string
	w.OnRename = func(o, n string) { got = append(got, [2]string{o, n}) }

	var meta, local event
	_ = json.Unmarshal([]byte(`{"type":"log","namespace":-1,"title":"Special:CentralAuth/New Name","server_url":"https://meta.wikimedia.org",
		"log_type":"gblrename","log_action":"rename","log_params":{"olduser":"Old Name","newuser":"New Name","movepages":true,"suppressredirects":false}}`), &meta)
	_ = json.Unmarshal([]byte(`{"type":"log","namespace":2,"title":"User:Old Name","server_url":"https://bn.wikipedia.org",
		"log_type":"renameuser","log_action":"renameuser","log_params":{"olduser":"Old Name","newuser":"New Name","edits":3}}`), &local)
	w.handle(meta, time.Now())
	w.handle(local, time.Now())

	if len(got) != 1 || got[0] != [2]string{"Old Name", "New Name"} {
		t.Fatalf("OnRename calls = %v, want one Old Name -> New Name", got)
	}
}
