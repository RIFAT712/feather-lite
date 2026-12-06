package handlers

import (
	"testing"
	"time"

	"feather-backend/internal/config"
	"feather-backend/internal/database"
)

func TestLocalDay(t *testing.T) {
	dhaka, _ := time.LoadLocation("Asia/Dhaka")
	kolkata, _ := time.LoadLocation("Asia/Kolkata")
	for _, c := range []struct {
		in   string
		loc  *time.Location
		want string
	}{
		{"2026-12-05 19:00", dhaka, "2026-12-06"}, // +06: next local day
		{"2026-12-05T17:59", dhaka, "2026-12-05"},
		{"2026-12-05 18:29", kolkata, "2026-12-05"}, // +05:30
		{"2026-12-05 18:30", kolkata, "2026-12-06"},
		{"2026-12-05", dhaka, "2026-12-05"},
	} {
		if got := localDay(c.in, c.loc); got != c.want {
			t.Errorf("localDay(%q, %s) = %s, want %s", c.in, c.loc, got, c.want)
		}
	}
}

// A warning must not end a timeout, and lift_timeout must not end a ban.
func TestChatModerationState(t *testing.T) {
	cfg := &config.Config{DBType: "sqlite", DatabaseURL: ":memory:", OwnerUsername: "Owner"}
	db, err := database.Connect(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	h := New(cfg, db, nil)
	mod := func(action, until string) {
		t.Helper()
		var u any
		if until != "" {
			u = until
		}
		if _, err := db.Exec("INSERT INTO user_chat_moderation (user_id, username, contest_id, action, timeout_until, reason, moderated_by) VALUES (7, 'U', 1, ?, ?, 'r', 'M')", action, u); err != nil {
			t.Fatal(err)
		}
	}
	mod("timeout", chatTime(time.Now().Add(time.Hour)))
	mod("warn", "")
	if tu, _ := h.activeChatTimeout(7, 1); tu == nil {
		t.Error("a later warning lifted the timeout")
	}
	mod("lift_timeout", "")
	if tu, _ := h.activeChatTimeout(7, 1); tu != nil {
		t.Error("lift_timeout did not lift the timeout")
	}
	mod("ban", "")
	mod("lift_timeout", "")
	if banned, _ := h.activeChatBan(7, 1); !banned {
		t.Error("lift_timeout lifted a ban")
	}
	mod("unban", "")
	if banned, _ := h.activeChatBan(7, 1); banned {
		t.Error("unban did not lift the ban")
	}
}
