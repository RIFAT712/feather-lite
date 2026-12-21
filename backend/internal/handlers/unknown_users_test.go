package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"feather-backend/internal/auth"
)

// Handler tests use made-up names: treat every name as a Wikimedia account
// unless a test says otherwise, so no test asks the real Meta.
func TestMain(m *testing.M) {
	lookupCentralIDs = func(names []string) (map[string]string, error) {
		out := map[string]string{}
		for i, n := range names {
			if !strings.HasSuffix(n, "ঞ") {
				out[normalizeWikiUsername(n)] = string(rune('1' + i))
			}
		}
		return out, nil
	}
	os.Exit(m.Run())
}

// A typed name with no Wikimedia account (here a trailing stray letter, as
// "Duhita Ragini Kalitaঞ" on 2 Dec 2026) is refused, and no user is made.
func TestTypedNamesMustBeWikimediaAccounts(t *testing.T) {
	f := newSubmitFixture(t)
	organizer := &auth.Claims{UserID: f.organizerID, WikiUsername: "Organizer", Role: "participant"}
	users := func() (n int) { _ = f.h.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&n); return }
	before := users()

	rec := f.submit(t, organizer, "Typo Nameঞ", "Some Article")
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Typo Nameঞ") {
		t.Fatalf("on-behalf submit for an unknown account: %d %s", rec.Code, rec.Body.String())
	}

	body, _ := json.Marshal(map[string]any{"name": "Submit Contest", "juries": []string{"Participant", "Typo Juryঞ"}})
	req := httptest.NewRequest(http.MethodPut, "/api/contests/sub1/settings", bytes.NewReader(body))
	req = withChiParam(req, "code", "sub1")
	req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, organizer))
	upd := httptest.NewRecorder()
	f.h.UpdateContest(upd, req)
	if upd.Code != http.StatusBadRequest || !strings.Contains(upd.Body.String(), "Typo Juryঞ") {
		t.Fatalf("settings with an unknown jury: %d %s", upd.Code, upd.Body.String())
	}
	if got := users(); got != before {
		t.Fatalf("users = %d, want %d: a user was made for a typo", got, before)
	}
	if unknown := f.h.unknownWikiUsers([]string{"Participant", "New Real Name", "Other Typoঞ"}); len(unknown) != 1 || unknown[0] != "Other Typoঞ" {
		t.Fatalf("unknownWikiUsers = %v, want [Other Typoঞ]", unknown)
	}
}
