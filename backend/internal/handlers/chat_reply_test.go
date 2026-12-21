package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"feather-backend/internal/auth"
	"feather-backend/internal/models"
)

// Chat rules of 21 Dec 2026: only participants (submitters), juries and
// organizers write; replies quote their parent; the author may edit for
// ChatEditWindow; @mentions notify the mentioned user once.
func TestChatPostingRepliesEditsAndMentions(t *testing.T) {
	f := newSubmitFixture(t)
	participant := &auth.Claims{UserID: f.userID, WikiUsername: "Participant", Role: "participant"}
	outsider := &auth.Claims{UserID: f.otherID, WikiUsername: "OtherUser", Role: "participant"}
	organizer := &auth.Claims{UserID: f.organizerID, WikiUsername: "Organizer", Role: "participant"}

	post := func(claims *auth.Claims, body map[string]any) *httptest.ResponseRecorder {
		t.Helper()
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/api/contests/sub1/chat", bytes.NewReader(b))
		req = withChiParam(req, "code", "sub1")
		req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, claims))
		rec := httptest.NewRecorder()
		f.h.PostChatMessage(rec, req)
		return rec
	}
	edit := func(claims *auth.Claims, id int, text string) *httptest.ResponseRecorder {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"message": text})
		req := httptest.NewRequest(http.MethodPut, "/api/contests/sub1/chat/x", bytes.NewReader(b))
		req = withChiParam(req, "code", "sub1")
		req = withChiParam(req, "messageId", strconv.Itoa(id))
		req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, claims))
		rec := httptest.NewRecorder()
		f.h.EditChatMessage(rec, req)
		return rec
	}
	mentions := func(userID int64) int {
		var n int
		_ = f.db.QueryRow(`SELECT COUNT(*) FROM notifications WHERE user_id = ? AND type = 'chat_mention'`, userID).Scan(&n)
		return n
	}

	// Not a participant yet: refused.
	if rec := post(participant, map[string]any{"message": "hello"}); rec.Code != http.StatusForbidden {
		t.Fatalf("non-participant post: got %d, want 403. Body: %s", rec.Code, rec.Body.String())
	}
	// The organizer may always write.
	rec := post(organizer, map[string]any{"message": "Welcome everyone"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("organizer post: got %d. Body: %s", rec.Code, rec.Body.String())
	}
	var first models.CommunityChatMessage
	_ = json.Unmarshal(rec.Body.Bytes(), &first)

	// After submitting, the participant may write, reply and mention.
	if rec := f.submit(t, participant, "", "Chat Article"); rec.Code != http.StatusOK {
		t.Fatalf("submit: got %d. Body: %s", rec.Code, rec.Body.String())
	}
	rec = post(participant, map[string]any{"message": "Thanks @Organizer and @Organizer.", "reply_to_id": first.ID})
	if rec.Code != http.StatusCreated {
		t.Fatalf("participant reply: got %d. Body: %s", rec.Code, rec.Body.String())
	}
	var reply models.CommunityChatMessage
	_ = json.Unmarshal(rec.Body.Bytes(), &reply)
	if reply.ReplyToID == nil || *reply.ReplyToID != first.ID || reply.ReplyToUsername != "Organizer" || reply.ReplyToMessage != "Welcome everyone" {
		t.Fatalf("reply preview = %+v", reply)
	}
	if got := mentions(f.organizerID); got != 1 {
		t.Fatalf("organizer mention notifications = %d, want 1", got)
	}

	// Replying to a message of another chat is refused.
	if rec := post(participant, map[string]any{"message": "x", "reply_to_id": 999999}); rec.Code != http.StatusBadRequest {
		t.Fatalf("reply to unknown message: got %d, want 400", rec.Code)
	}

	// The listing carries the reply preview.
	req := httptest.NewRequest(http.MethodGet, "/api/contests/sub1/chat", nil)
	req = withChiParam(req, "code", "sub1")
	lrec := httptest.NewRecorder()
	f.h.GetChatMessages(lrec, req)
	var list models.ChatMessageKeysetResult
	_ = json.Unmarshal(lrec.Body.Bytes(), &list)
	if len(list.Items) != 2 || list.Items[1].ReplyToUsername != "Organizer" {
		t.Fatalf("listing = %+v", list.Items)
	}

	// Edits: only the author, and the newly mentioned user is notified once.
	if rec := edit(organizer, reply.ID, "hijack"); rec.Code != http.StatusForbidden {
		t.Fatalf("edit by someone else: got %d, want 403", rec.Code)
	}
	if rec := edit(participant, reply.ID, "Thanks @Organizer and @OtherUser"); rec.Code != http.StatusOK {
		t.Fatalf("edit: got %d. Body: %s", rec.Code, rec.Body.String())
	}
	if got := mentions(f.organizerID); got != 1 {
		t.Fatalf("organizer notified again on edit: %d", got)
	}
	if got := mentions(f.otherID); got != 1 {
		t.Fatalf("new mention on edit: %d notifications, want 1", got)
	}
	var editedAt string
	_ = f.db.QueryRow(`SELECT COALESCE(edited_at, '') FROM community_chat_messages WHERE id = ?`, reply.ID).Scan(&editedAt)
	if editedAt == "" {
		t.Fatal("edited_at not set")
	}

	// After the edit window the message is frozen.
	old := chatTime(time.Now().Add(-ChatEditWindow - time.Minute))
	if _, err := f.db.Exec(`UPDATE community_chat_messages SET created_at = ? WHERE id = ?`, old, reply.ID); err != nil {
		t.Fatal(err)
	}
	if rec := edit(participant, reply.ID, "too late"); rec.Code != http.StatusForbidden {
		t.Fatalf("late edit: got %d, want 403", rec.Code)
	}

	// Someone who never submitted still cannot write.
	if rec := post(outsider, map[string]any{"message": "hi"}); rec.Code != http.StatusForbidden {
		t.Fatalf("outsider post: got %d, want 403", rec.Code)
	}
}

func TestChatMentionsParsing(t *testing.T) {
	got := chatMentions("hi @some_user, @Bob! email a@b.com @some_user @বাংলা_নাম।")
	want := []string{"Some user", "Bob", "বাংলা নাম"}
	if len(got) != len(want) {
		t.Fatalf("chatMentions = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("chatMentions = %q, want %q", got, want)
		}
	}
}
