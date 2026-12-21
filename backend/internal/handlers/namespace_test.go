package handlers

import (
	"net/http"
	"strings"
	"testing"

	"feather-backend/internal/auth"
)

// A talk page entered instead of its article ("বাৰ্তা:…" on aswiki, 17 Dec
// 2026) is refused; an article whose title has a colon is still accepted.
func TestSubmitAcceptsOnlyMainNamespace(t *testing.T) {
	f := newSubmitFixture(t)
	me := &auth.Claims{UserID: f.userID, WikiUsername: "Participant", Role: "participant"}
	rec := f.submit(t, me, "", "বাৰ্তা:ৰিকেটজনিত ৰোজাৰি", "ছোটা ভীম: কুং ফু ধামাকা")
	if rec.Code != http.StatusOK {
		t.Fatalf("submit: %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Not an article") {
		t.Fatalf("talk page was not refused: %s", body)
	}
	var talk, article int
	_ = f.h.db.QueryRow("SELECT COUNT(*) FROM articles WHERE title LIKE 'বাৰ্তা:%' AND status <> 'validation_failed'").Scan(&talk)
	_ = f.h.db.QueryRow("SELECT COUNT(*) FROM articles WHERE title = 'ছোটা ভীম: কুং ফু ধামাকা' AND status = 'pending'").Scan(&article)
	if talk != 0 || article != 1 {
		t.Fatalf("talk entries = %d (want 0), colon article pending = %d (want 1); %s", talk, article, body)
	}
}
