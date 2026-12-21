package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"feather-backend/internal/auth"
)

// A session of a user row that was merged away, or issued before a rename,
// is treated as logged out; a current one passes through.
func TestLiveSessionDropsStaleSessions(t *testing.T) {
	f := newSubmitFixture(t)
	seen := func(c *auth.Claims) *auth.Claims {
		t.Helper()
		var got *auth.Claims
		req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
		req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, c))
		f.h.LiveSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = auth.GetUser(r.Context())
		})).ServeHTTP(httptest.NewRecorder(), req)
		return got
	}
	if seen(&auth.Claims{UserID: f.userID, WikiUsername: "Participant"}) == nil {
		t.Fatal("current session was dropped")
	}
	if seen(&auth.Claims{UserID: f.userID, WikiUsername: "Old Name"}) != nil {
		t.Fatal("session with a pre-rename name kept")
	}
	if seen(&auth.Claims{UserID: 999999, WikiUsername: "Gone"}) != nil {
		t.Fatal("session of a deleted user kept")
	}
}
