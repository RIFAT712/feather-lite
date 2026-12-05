package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"feather-backend/internal/auth"
	"feather-backend/internal/config"
	"feather-backend/internal/database"
)

// Regression tests for the 5 Dec 2026 audit: organizer-only deletes and
// redistribution, conflict of interest on undo, undo never wiping another
// jury's decision, and Wikimedia-only contest wiki URLs.
func TestAuditFixes(t *testing.T) {
	cfg := &config.Config{DBType: "sqlite", DatabaseURL: ":memory:", OwnerUsername: "Owner"}
	db, err := database.Connect(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	h := New(cfg, db, nil)

	mustExec := func(q string, args ...any) int64 {
		t.Helper()
		res, err := db.Exec(q, args...)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		id, _ := res.LastInsertId()
		return id
	}
	user := func(name string) *auth.Claims {
		id := mustExec("INSERT INTO users (wiki_username, role) VALUES (?, 'participant')", name)
		return &auth.Claims{UserID: id, WikiUsername: name, Role: "participant"}
	}
	org, jury1, jury2, part := user("Org"), user("JuryOne"), user("JuryTwo"), user("Part")
	contestID := mustExec(`INSERT INTO contests (code, name, wiki_dbname, wiki_url, status, start_date, end_date, created_by_id)
		VALUES ('aud1', 'Audit', 'bnwiki', 'https://bn.wikipedia.org', 'active', '2026-01-01 00:00:00', '2027-01-01 00:00:00', ?)`, org.UserID)
	mustExec("INSERT INTO contest_juries (contest_id, user_id) VALUES (?, ?), (?, ?)", contestID, jury1.UserID, contestID, jury2.UserID)
	article := func(title string, submitter *auth.Claims, status string) int64 {
		return mustExec("INSERT INTO articles (contest_id, submitter_id, title, status) VALUES (?, ?, ?, ?)", contestID, submitter.UserID, title, status)
	}

	call := func(fn http.HandlerFunc, claims *auth.Claims, params map[string]string, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		rctx := chi.NewRouteContext()
		for k, v := range params {
			rctx.URLParams.Add(k, v)
		}
		ctx := context.WithValue(req.Context(), chi.RouteCtxKey, rctx)
		ctx = context.WithValue(ctx, auth.UserContextKey, claims)
		rec := httptest.NewRecorder()
		fn(rec, req.WithContext(ctx))
		return rec
	}
	idParam := func(id int64) map[string]string { return map[string]string{"id": itoa(id)} }
	statusOf := func(id int64) (s string) {
		_ = db.QueryRow("SELECT status FROM articles WHERE id = ?", id).Scan(&s)
		return
	}

	t.Run("a plain jury cannot delete articles or redistribute", func(t *testing.T) {
		a := article("Keep me", part, "pending")
		if rec := call(h.DeleteArticle, jury1, idParam(a), ""); rec.Code != http.StatusForbidden {
			t.Errorf("jury DeleteArticle = %d, want 403", rec.Code)
		}
		if rec := call(h.BulkDeleteArticles, jury1, nil, `{"article_ids":[`+itoa(a)+`]}`); !strings.Contains(rec.Body.String(), "Permission denied") {
			t.Errorf("jury BulkDelete should be refused, got %d %s", rec.Code, rec.Body.String())
		}
		if statusOf(a) == "" {
			t.Fatal("a jury deleted the article")
		}
		if rec := call(h.RedistributeQueues, jury1, map[string]string{"code": "aud1"}, "{}"); rec.Code != http.StatusForbidden {
			t.Errorf("jury RedistributeQueues = %d, want 403", rec.Code)
		}
		if rec := call(h.DeleteArticle, org, idParam(a), ""); rec.Code != http.StatusOK {
			t.Errorf("organizer DeleteArticle = %d, want 200: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("undo is refused on one's own article", func(t *testing.T) {
		a := article("Jury two's own", jury2, "rejected")
		mustExec("INSERT INTO reviews (article_id, reviewer_id, status) VALUES (?, ?, 'rejected')", a, jury1.UserID)
		if rec := call(h.UndoReview, jury2, idParam(a), ""); rec.Code != http.StatusForbidden {
			t.Errorf("COI undo = %d, want 403", rec.Code)
		}
		if s := statusOf(a); s != "rejected" {
			t.Errorf("status = %q after a refused undo, want rejected", s)
		}
	})

	t.Run("undo never wipes another jury's decision", func(t *testing.T) {
		a := article("Judged by one", part, "accepted")
		mustExec("INSERT INTO reviews (article_id, reviewer_id, status) VALUES (?, ?, 'accepted')", a, jury1.UserID)
		for name, fn := range map[string]http.HandlerFunc{"UndoReview": h.UndoReview, "ReviewArticle(pending)": h.ReviewArticle} {
			if rec := call(fn, jury2, idParam(a), `{"status":"pending"}`); rec.Code != http.StatusOK {
				t.Fatalf("%s = %d: %s", name, rec.Code, rec.Body.String())
			}
			if s := statusOf(a); s != "accepted" {
				t.Errorf("%s by a jury who never judged it reset the status to %q", name, s)
			}
		}
		// Two decisions on record: undoing the later one restores the earlier one.
		mustExec("INSERT INTO reviews (article_id, reviewer_id, status) VALUES (?, ?, 'rejected')", a, jury2.UserID)
		mustExec("UPDATE articles SET status = 'rejected' WHERE id = ?", a)
		call(h.UndoReview, jury2, idParam(a), "")
		if s := statusOf(a); s != "accepted" {
			t.Errorf("after undoing the later rejection, status = %q, want accepted", s)
		}
		// The only decision undone by its own jury: back to pending.
		call(h.UndoReview, jury1, idParam(a), "")
		if s := statusOf(a); s != "pending" {
			t.Errorf("after undoing the only decision, status = %q, want pending", s)
		}
	})

	t.Run("contest settings refuse a non-Wikimedia wiki URL and injected templates", func(t *testing.T) {
		for _, body := range []string{
			`{"name":"Audit","wiki_url":"https://evil.example","wiki_dbname":"bnwiki"}`,
			`{"name":"Audit","talk_template_name":"X}} spam {{Y","add_talk_template":true}`,
		} {
			rec := call(h.UpdateContest, org, map[string]string{"code": "aud1"}, body)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("UpdateContest(%s) = %d, want 400: %s", body, rec.Code, rec.Body.String())
			}
		}
		var url string
		_ = db.QueryRow("SELECT wiki_url FROM contests WHERE id = ?", contestID).Scan(&url)
		if url != "https://bn.wikipedia.org" {
			t.Errorf("wiki_url changed to %q", url)
		}
	})
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
