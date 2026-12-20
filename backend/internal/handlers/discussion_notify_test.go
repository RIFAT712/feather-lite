package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"feather-backend/internal/auth"
)

// A comment notification must link to the article's discussion at that exact
// comment: for the submitter on the contest page, for a jury in the review console.
func TestCommentNotificationLinksToTheComment(t *testing.T) {
	f := newSubmitFixture(t)
	participant := &auth.Claims{UserID: f.userID, WikiUsername: "Participant", Role: "participant"}
	organizer := &auth.Claims{UserID: f.organizerID, WikiUsername: "Organizer", Role: "participant"}
	if rec := f.submit(t, participant, "", "Commented Article"); rec.Code != http.StatusOK {
		t.Fatalf("submit: got %d. Body: %s", rec.Code, rec.Body.String())
	}
	var articleID int64
	if err := f.db.QueryRow(`SELECT id FROM articles WHERE title = 'Commented Article'`).Scan(&articleID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO contest_juries (contest_id, user_id) VALUES (?, ?)`, f.contestID, f.otherID); err != nil {
		t.Fatal(err)
	}

	post := func(claims *auth.Claims, text string) int64 {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"message": text})
		req := httptest.NewRequest(http.MethodPost, "/api/articles/x/messages", bytes.NewReader(body))
		req = withChiParam(req, "id", strconv.FormatInt(articleID, 10))
		req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, claims))
		rec := httptest.NewRecorder()
		f.h.PostArticleMessage(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("post message: got %d. Body: %s", rec.Code, rec.Body.String())
		}
		var res struct {
			MessageID int64 `json:"message_id"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &res)
		return res.MessageID
	}
	link := func(userID int64) string {
		t.Helper()
		var l string
		if err := f.db.QueryRow(`SELECT link_url FROM notifications WHERE user_id = ? AND type = 'article_message' ORDER BY id DESC LIMIT 1`, userID).Scan(&l); err != nil {
			t.Fatalf("no comment notification for user %d: %v", userID, err)
		}
		return l
	}

	m1 := post(participant, "Please take another look")
	if got, want := link(f.otherID), fmt.Sprintf("/contests/sub1/review?article=%d&comment=%d", articleID, m1); got != want {
		t.Fatalf("jury link = %q, want %q", got, want)
	}
	m2 := post(organizer, "Sure, looking now")
	if got, want := link(f.userID), fmt.Sprintf("/contests/sub1?article=%d&comment=%d", articleID, m2); got != want {
		t.Fatalf("submitter link = %q, want %q", got, want)
	}
}

// Once a jury has judged the article, the submitter's comments and re-review
// request go to that jury only, never to every jury of the contest.
func TestSubmitterCommentReachesOnlyTheJudgingJury(t *testing.T) {
	f := newSubmitFixture(t)
	participant := &auth.Claims{UserID: f.userID, WikiUsername: "Participant", Role: "participant"}
	if rec := f.submit(t, participant, "", "Judged Article"); rec.Code != http.StatusOK {
		t.Fatalf("submit: got %d. Body: %s", rec.Code, rec.Body.String())
	}
	var articleID int64
	if err := f.db.QueryRow(`SELECT id FROM articles WHERE title = 'Judged Article'`).Scan(&articleID); err != nil {
		t.Fatal(err)
	}
	res, err := f.db.Exec(`INSERT INTO users (wiki_username, role) VALUES ('BystanderJury', 'participant')`)
	if err != nil {
		t.Fatal(err)
	}
	bystander, _ := res.LastInsertId()
	for _, jid := range []int64{f.otherID, bystander} {
		if _, err := f.db.Exec(`INSERT INTO contest_juries (contest_id, user_id) VALUES (?, ?)`, f.contestID, jid); err != nil {
			t.Fatal(err)
		}
	}
	// The bystander is even the assigned jury; the other jury judged it.
	if _, err := f.db.Exec(`UPDATE articles SET status = 'rejected', assigned_to_id = ? WHERE id = ?`, bystander, articleID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO reviews (article_id, reviewer_id, status, comment) VALUES (?, ?, 'rejected', 'too short')`, articleID, f.otherID); err != nil {
		t.Fatal(err)
	}

	call := func(path string, body map[string]string, handle func(http.ResponseWriter, *http.Request)) {
		t.Helper()
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
		req = withChiParam(req, "id", strconv.FormatInt(articleID, 10))
		req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, participant))
		rec := httptest.NewRecorder()
		handle(rec, req)
		if rec.Code >= 300 {
			t.Fatalf("%s: got %d. Body: %s", path, rec.Code, rec.Body.String())
		}
	}
	call("/api/articles/x/messages", map[string]string{"message": "I expanded it"}, f.h.PostArticleMessage)
	call("/api/articles/x/request-re-review", map[string]string{"note": "Expanded to 400 words"}, f.h.RequestArticleReReview)

	count := func(userID int64) int {
		var c int
		_ = f.db.QueryRow(`SELECT COUNT(*) FROM notifications WHERE user_id = ? AND type IN ('article_message', 're_review_requested')`, userID).Scan(&c)
		return c
	}
	if c := count(f.otherID); c != 2 {
		t.Fatalf("judging jury got %d notifications, want 2 (comment and re-review)", c)
	}
	if c := count(bystander); c != 0 {
		t.Fatalf("other jury got %d notifications, want 0", c)
	}
	var link string
	_ = f.db.QueryRow(`SELECT link_url FROM notifications WHERE user_id = ? AND type = 're_review_requested'`, f.otherID).Scan(&link)
	if want := fmt.Sprintf("/contests/sub1/review?article=%d&discussion=1", articleID); link != want {
		t.Fatalf("re-review link = %q, want %q", link, want)
	}
}
