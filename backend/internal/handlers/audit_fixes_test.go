package handlers

import (
	"context"
	"database/sql"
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
			if rec := call(fn, jury2, idParam(a), `{"status":"pending"}`); rec.Code != http.StatusConflict {
				// Nothing of theirs to undo: reported, not a silent success.
				t.Fatalf("%s = %d, want 409: %s", name, rec.Code, rec.Body.String())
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

	t.Run("an article can be entered in a contest only once", func(t *testing.T) {
		article("Only once", part, "pending")
		_, err := db.Exec("INSERT INTO articles (contest_id, submitter_id, title, status) VALUES (?, ?, 'Only once', 'pending')", contestID, org.UserID)
		if !isDuplicateKey(err) {
			t.Fatalf("second insert of the same title: err=%v, want a duplicate-key error", err)
		}
	})

	t.Run("two juries can never hold the review lock at once", func(t *testing.T) {
		a := article("Contested", part, "pending")
		if ok, _ := tryLockArticle(db, a, jury1.UserID); !ok {
			t.Fatal("jury one could not lock a free article")
		}
		if ok, _ := tryLockArticle(db, a, jury2.UserID); ok {
			t.Fatal("jury two took a lock jury one still holds")
		}
		if ok, _ := tryLockArticle(db, a, jury1.UserID); !ok {
			t.Fatal("jury one could not refresh its own lock")
		}
		if rec := call(h.ReviewArticle, jury2, idParam(a), `{"status":"accepted"}`); rec.Code != http.StatusConflict {
			t.Errorf("jury two reviewing a locked article = %d, want 409", rec.Code)
		}
		mustExec("UPDATE articles SET locked_until = '2000-01-01 00:00:00' WHERE id = ?", a)
		if ok, _ := tryLockArticle(db, a, jury2.UserID); !ok {
			t.Fatal("an expired lock was not taken over")
		}
	})

	t.Run("deleting an article removes its comments and notifications", func(t *testing.T) {
		a := article("With history", part, "pending")
		mustExec("INSERT INTO article_messages (article_id, user_id, message) VALUES (?, ?, 'hi')", a, part.UserID)
		mustExec("INSERT INTO notifications (user_id, contest_id, article_id, type, title, message, link_url) VALUES (?, ?, ?, 'x', 't', 'm', '')", part.UserID, contestID, a)
		if rec := call(h.DeleteArticle, org, idParam(a), ""); rec.Code != http.StatusOK {
			t.Fatalf("DeleteArticle = %d: %s", rec.Code, rec.Body.String())
		}
		var n int
		_ = db.QueryRow("SELECT (SELECT COUNT(*) FROM article_messages WHERE article_id = ?) + (SELECT COUNT(*) FROM notifications WHERE article_id = ?)", a, a).Scan(&n)
		if n != 0 {
			t.Errorf("%d orphaned comment/notification rows left", n)
		}
	})

	t.Run("sharing queues keeps the assignment of judged articles", func(t *testing.T) {
		judged := article("Judged", part, "accepted")
		mustExec("UPDATE articles SET assigned_to_id = ? WHERE id = ?", jury1.UserID, judged)
		if rec := call(h.RedistributeQueues, org, map[string]string{"code": "aud1"}, "{}"); rec.Code != http.StatusOK {
			t.Fatalf("RedistributeQueues = %d: %s", rec.Code, rec.Body.String())
		}
		var owner sql.NullInt64
		_ = db.QueryRow("SELECT assigned_to_id FROM articles WHERE id = ?", judged).Scan(&owner)
		if owner.Int64 != jury1.UserID {
			t.Errorf("judged article lost its jury (assigned_to_id=%v)", owner)
		}
	})

	t.Run("a soft-deleted contest stays deleted and hidden", func(t *testing.T) {
		mustExec("UPDATE contests SET status = 'deleted' WHERE id = ?", contestID)
		defer mustExec("UPDATE contests SET status = 'active' WHERE id = ?", contestID)

		if rec := call(h.UpdateContest, org, map[string]string{"code": "aud1"}, `{"name":"Back"}`); rec.Code != http.StatusConflict {
			t.Errorf("saving settings of a deleted contest = %d, want 409", rec.Code)
		}
		a := article("In deleted contest", part, "pending")
		if ok, _ := tryLockArticle(db, a, jury1.UserID); ok {
			t.Error("a jury locked an article of a deleted contest")
		}

		hidden := h.HideDeletedContests(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
		for who, claims := range map[string]*auth.Claims{"anonymous": nil, "participant": part, "owner": {UserID: 999, WikiUsername: "Owner", Role: "owner"}} {
			req := httptest.NewRequest(http.MethodGet, "/api/contests/aud1/articles", nil)
			if claims != nil {
				req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, claims))
			}
			rec := httptest.NewRecorder()
			hidden.ServeHTTP(rec, req)
			want := http.StatusNotFound
			if who == "owner" {
				want = http.StatusOK
			}
			if rec.Code != want {
				t.Errorf("%s GET articles of a deleted contest = %d, want %d", who, rec.Code, want)
			}
		}
	})

	t.Run("rejected and pending contests are listed only to their creator and the owner", func(t *testing.T) {
		for _, st := range []string{"rejected", "pending_approval"} {
			code := "hid-" + st
			mustExec(`INSERT INTO contests (code, name, wiki_dbname, wiki_url, status, start_date, end_date, created_by_id)
				VALUES (?, ?, 'bnwiki', 'https://bn.wikipedia.org', ?, '2026-01-01 00:00:00', '2027-01-01 00:00:00', ?)`, code, code, st, org.UserID)
			for who, c := range map[string]struct {
				claims *auth.Claims
				sees   bool
			}{
				"anonymous": {nil, false},
				"another user": {part, false},
				"its creator": {org, true},
				"the owner": {&auth.Claims{UserID: 999, WikiUsername: "Owner", Role: "owner"}, true},
			} {
				rec := call(h.ListContests, c.claims, nil, "")
				if got := strings.Contains(rec.Body.String(), `"code":"`+code+`"`); got != c.sees {
					t.Errorf("%s contest listed to %s = %v, want %v", st, who, got, c.sees)
				}
			}
		}
	})

	t.Run("approving or rejecting a campaign moves only its pending editions", func(t *testing.T) {
		owner := &auth.Claims{UserID: 999, WikiUsername: "Owner", Role: "owner"}
		for _, decision := range []struct {
			fn   http.HandlerFunc
			want string
		}{{h.ApproveContest, "active"}, {h.RejectContest, "rejected"}} {
			mustExec("DELETE FROM contests WHERE code LIKE 'camp%'")
			camp := mustExec(`INSERT INTO contests (code, name, wiki_dbname, wiki_url, status, is_umbrella, start_date, end_date)
				VALUES ('camp', 'Camp', 'bnwiki', 'https://bn.wikipedia.org', 'pending_approval', 1, '2026-01-01 00:00:00', '2027-01-01 00:00:00')`)
			edition := func(code, status string) {
				mustExec(`INSERT INTO contests (code, name, wiki_dbname, wiki_url, status, parent_contest_id, start_date, end_date)
					VALUES (?, ?, 'bnwiki', 'https://bn.wikipedia.org', ?, ?, '2026-01-01 00:00:00', '2027-01-01 00:00:00')`, code, code, status, camp)
			}
			edition("camp-p", "pending_approval")
			edition("camp-e", "ended")
			edition("camp-d", "deleted")
			if rec := call(decision.fn, owner, map[string]string{"code": "camp"}, `{}`); rec.Code != http.StatusOK {
				t.Fatalf("decision = %d %s", rec.Code, rec.Body.String())
			}
			for code, want := range map[string]string{"camp-p": decision.want, "camp-e": "ended", "camp-d": "deleted"} {
				var got string
				_ = db.QueryRow("SELECT status FROM contests WHERE code = ?", code).Scan(&got)
				if got != want {
					t.Errorf("after %s, edition %s is %q, want %q", decision.want, code, got, want)
				}
			}
		}
	})

	t.Run("a campaign organizer is reported as organizer of its editions", func(t *testing.T) {
		mustExec("DELETE FROM contests WHERE code LIKE 'camp%'")
		camp := mustExec(`INSERT INTO contests (code, name, wiki_dbname, wiki_url, status, is_umbrella, start_date, end_date)
			VALUES ('camp', 'Camp', 'bnwiki', 'https://bn.wikipedia.org', 'active', 1, '2026-01-01 00:00:00', '2027-01-01 00:00:00')`)
		mustExec(`INSERT INTO contests (code, name, wiki_dbname, wiki_url, status, parent_contest_id, start_date, end_date)
			VALUES ('camp-x', 'X', 'bnwiki', 'https://bn.wikipedia.org', 'active', ?, '2026-01-01 00:00:00', '2027-01-01 00:00:00')`, camp)
		campOrg := user("CampOrg")
		mustExec("INSERT INTO contest_organizers (contest_id, user_id) VALUES (?, ?)", camp, campOrg.UserID)
		for who, c := range map[*auth.Claims]bool{campOrg: true, jury1: false} {
			body := call(h.GetContest, who, map[string]string{"code": "camp-x"}, "").Body.String()
			if got := strings.Contains(body, `"viewer_is_organizer":true`); got != c {
				t.Errorf("%s: viewer_is_organizer = %v, want %v", who.WikiUsername, got, c)
			}
		}
	})
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
