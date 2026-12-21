package handlers

import (
	"strings"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"feather-backend/internal/auth"
	"feather-backend/internal/config"
	"feather-backend/internal/database"
	"feather-backend/internal/worker"
)

type submitFixture struct {
	h           *Handler
	db          *database.DB
	contestID   int64
	organizerID int64
	userID      int64
	otherID     int64
}

// newSubmitFixture builds a contest with talk templates enabled whose
// wiki is a local fake MediaWiki that reports every page as existing.
func newSubmitFixture(t *testing.T) *submitFixture {
	t.Helper()
	wiki := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("action") == "parse" {
			_, _ = io.WriteString(w, `{"parse":{"text":"<p>one two three four five</p>"}}`)
			return
		}
		title := r.URL.Query().Get("titles")
		ns := "0"
		if strings.HasPrefix(title, "বাৰ্তা:") { // aswiki's Talk namespace
			ns = "1"
		}
		_, _ = io.WriteString(w, `{"query":{"pages":[{"pageid":7,"ns":`+ns+`,"title":`+jsonQuote(title)+`,"length":4000,
			"revisions":[{"revid":1,"user":"Someone","timestamp":"`+time.Now().UTC().Format(time.RFC3339)+`",
			"slots":{"main":{"content":"one two three four five"}}}]}]}}`)
	}))
	t.Cleanup(wiki.Close)

	cfg := &config.Config{DBType: "sqlite", DatabaseURL: ":memory:", OwnerUsername: "PlatformOwner"}
	db, err := database.Connect(cfg)
	if err != nil {
		t.Fatalf("database.Connect: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1) // one shared in-memory database

	f := &submitFixture{db: db}
	insertUser := func(name string) int64 {
		// role 'admin' keeps SubmitArticles from starting a background
		// Wikimedia rights lookup for the user.
		res, err := db.Exec(`INSERT INTO users (wiki_username, role) VALUES (?, 'admin')`, name)
		if err != nil {
			t.Fatalf("insert %s: %v", name, err)
		}
		id, _ := res.LastInsertId()
		return id
	}
	f.organizerID = insertUser("Organizer")
	f.userID = insertUser("Participant")
	f.otherID = insertUser("OtherUser")

	res, err := db.Exec(`INSERT INTO contests (code, name, wiki_url, wiki_lang, start_date, end_date, status,
			add_talk_template, talk_template_name, created_by_id,
			rule_must_be_creator, rule_no_redirect, rule_no_disambig, rule_created_in_window, min_bytes, min_words, min_refs)
		VALUES ('sub1', 'Submit Contest', ?, 'bn', ?, ?, 'active', 1, 'Contest', ?, 0, 0, 0, 0, 0, 0, 0)`,
		wiki.URL, time.Now().Add(-24*time.Hour), time.Now().Add(24*time.Hour), f.organizerID)
	if err != nil {
		t.Fatalf("insert contest: %v", err)
	}
	f.contestID, _ = res.LastInsertId()

	f.h = New(cfg, db, worker.NewTalkQueueWorker(db.DB, cfg))
	return f
}

func jsonQuote(s string) string { b, _ := json.Marshal(s); return string(b) }

func (f *submitFixture) submit(t *testing.T, claims *auth.Claims, username string, titles ...string) *httptest.ResponseRecorder {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"titles": titles, "username": username})
	req := httptest.NewRequest(http.MethodPost, "/api/contests/sub1/submit", bytes.NewReader(body))
	req = withChiParam(req, "code", "sub1")
	if claims != nil {
		req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, claims))
	}
	rec := httptest.NewRecorder()
	f.h.SubmitArticles(rec, req)
	return rec
}

func TestNormalizeWikiUsername(t *testing.T) {
	cases := map[string]string{
		"otherUser":       "OtherUser",
		"other_user  two": "Other user two",
		"  ফাহিম ":        "ফাহিম",
		"éclair":          "Éclair",
		"":                "",
	}
	for in, want := range cases {
		if got := normalizeWikiUsername(in); got != want {
			t.Errorf("normalizeWikiUsername(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSubmitRequiresLogin(t *testing.T) {
	f := newSubmitFixture(t)
	if rec := f.submit(t, nil, "OtherUser", "Anything"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous submit: got %d, want 401. Body: %s", rec.Code, rec.Body.String())
	}
	var n int
	_ = f.db.QueryRow(`SELECT COUNT(*) FROM articles`).Scan(&n)
	if n != 0 {
		t.Fatalf("anonymous submit inserted %d articles", n)
	}
}

func TestSubmitOnBehalfIsOrganizerOnly(t *testing.T) {
	f := newSubmitFixture(t)
	participant := &auth.Claims{UserID: f.userID, WikiUsername: "Participant", Role: "participant"}
	jury := &auth.Claims{UserID: f.userID, WikiUsername: "Participant", Role: "jury"}

	for _, c := range []*auth.Claims{participant, jury} {
		if rec := f.submit(t, c, "OtherUser", "Article A"); rec.Code != http.StatusForbidden {
			t.Fatalf("on-behalf submit by role %q: got %d, want 403. Body: %s", c.Role, rec.Code, rec.Body.String())
		}
	}
	var n int
	_ = f.db.QueryRow(`SELECT COUNT(*) FROM articles`).Scan(&n)
	if n != 0 {
		t.Fatalf("forbidden on-behalf submits inserted %d articles", n)
	}

	// Submitting under your own name (any casing) is not "on behalf".
	if rec := f.submit(t, participant, "participant", "Own Article"); rec.Code != http.StatusOK {
		t.Fatalf("own submit: got %d. Body: %s", rec.Code, rec.Body.String())
	}
}

func TestSubmitQueuesTalkJobAsTheActingUser(t *testing.T) {
	f := newSubmitFixture(t)
	organizer := &auth.Claims{UserID: f.organizerID, WikiUsername: "Organizer", Role: "participant"}
	participant := &auth.Claims{UserID: f.userID, WikiUsername: "Participant", Role: "participant"}

	if rec := f.submit(t, organizer, "OtherUser", "Behalf Article"); rec.Code != http.StatusOK {
		t.Fatalf("organizer on-behalf submit: got %d. Body: %s", rec.Code, rec.Body.String())
	}
	if rec := f.submit(t, participant, "", "Own Article"); rec.Code != http.StatusOK {
		t.Fatalf("participant submit: got %d. Body: %s", rec.Code, rec.Body.String())
	}

	check := func(title string, wantSubmitter, wantRequester int64) {
		t.Helper()
		var submitter, requester int64
		var status string
		err := f.db.QueryRow(`
			SELECT a.submitter_id, COALESCE(q.requested_by_id, 0), q.status
			FROM articles a JOIN talk_page_jobs q ON q.article_id = a.id
			WHERE a.title = ?`, title).Scan(&submitter, &requester, &status)
		if err != nil {
			t.Fatalf("%s: no talk page job was queued on submission (%v)", title, err)
		}
		if submitter != wantSubmitter || requester != wantRequester || status != "queued" {
			t.Fatalf("%s: submitter=%d requested_by=%d status=%q, want %d/%d/queued", title, submitter, requester, status, wantSubmitter, wantRequester)
		}
	}
	check("Behalf Article", f.otherID, f.organizerID)
	check("Own Article", f.userID, f.userID)
}

func TestDevLoginDisabledUnlessEnabled(t *testing.T) {
	cfg := &config.Config{DBType: "sqlite", DatabaseURL: ":memory:", OwnerUsername: "PlatformOwner"}
	db, err := database.Connect(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	h := New(cfg, db, nil)

	rec := httptest.NewRecorder()
	h.DevLogin(rec, httptest.NewRequest(http.MethodGet, "/auth/dev-login?role=owner", nil))
	if rec.Code != http.StatusNotFound || len(rec.Result().Cookies()) != 0 {
		t.Fatalf("dev-login on a deployment: got %d with %d cookies, want 404 and no session", rec.Code, len(rec.Result().Cookies()))
	}
}
