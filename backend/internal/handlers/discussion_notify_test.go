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
// comment, for the submitter and for the juries alike.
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
	if got, want := link(f.otherID), fmt.Sprintf("/contests/sub1?article=%d&comment=%d", articleID, m1); got != want {
		t.Fatalf("jury link = %q, want %q", got, want)
	}
	m2 := post(organizer, "Sure, looking now")
	if got, want := link(f.userID), fmt.Sprintf("/contests/sub1?article=%d&comment=%d", articleID, m2); got != want {
		t.Fatalf("submitter link = %q, want %q", got, want)
	}
}
