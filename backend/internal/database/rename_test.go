package database

import (
	"path/filepath"
	"testing"

	"feather-backend/internal/config"
)

// A renamed account whose new name already has its own row (it logged in
// under the new name) becomes one user: the old row keeps its id, takes every
// reference of the new row, its newest tokens and its higher role.
func TestRenameUserMergesTheNewNamesRow(t *testing.T) {
	db, err := Connect(&config.Config{DBType: "sqlite", DatabaseURL: filepath.Join(t.TempDir(), "rename.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	exec := func(q string, args ...any) int64 {
		t.Helper()
		res, err := db.Exec(q, args...)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		id, _ := res.LastInsertId()
		return id
	}
	count := func(q string, args ...any) int {
		t.Helper()
		var n int
		if err := db.QueryRow(q, args...).Scan(&n); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return n
	}

	oldID := exec(`INSERT INTO users (wiki_username, role, oauth_access_token) VALUES ('Old Name', 'participant', 'stale')`)
	newID := exec(`INSERT INTO users (wiki_username, role, oauth_access_token, oauth_refresh_token, central_id)
		VALUES ('New Name', 'jury', 'fresh', 'fresh-refresh', '4242')`)
	contest := exec(`INSERT INTO contests (code, name, start_date, end_date, created_by_id) VALUES ('c1', 'C', '2026-01-01', '2026-12-31', ?)`, newID)
	a1 := exec(`INSERT INTO articles (contest_id, title, submitter_id, status) VALUES (?, 'A1', ?, 'pending')`, contest, oldID)
	a2 := exec(`INSERT INTO articles (contest_id, title, submitter_id, status) VALUES (?, 'A2', ?, 'pending')`, contest, newID)
	exec(`INSERT INTO contest_juries (contest_id, user_id) VALUES (?, ?)`, contest, oldID)
	exec(`INSERT INTO contest_juries (contest_id, user_id) VALUES (?, ?)`, contest, newID) // same seat twice
	exec(`INSERT INTO reviews (article_id, reviewer_id, status) VALUES (?, ?, 'accepted')`, a2, oldID)
	exec(`INSERT INTO reviews (article_id, reviewer_id, status) VALUES (?, ?, 'rejected')`, a2, newID) // conflicts
	exec(`INSERT INTO reviews (article_id, reviewer_id, status) VALUES (?, ?, 'accepted')`, a1, newID)
	exec(`INSERT INTO community_chat_messages (contest_id, user_id, username, message) VALUES (?, ?, 'Old Name', 'hi')`, contest, oldID)
	exec(`INSERT INTO community_chat_messages (contest_id, user_id, username, message) VALUES (?, ?, 'New Name', 'hello')`, contest, newID)

	ok, err := RenameUser(db.DB, "Old Name", "New Name")
	if err != nil || !ok {
		t.Fatalf("RenameUser = %v, %v", ok, err)
	}

	if n := count(`SELECT COUNT(*) FROM users`); n != 1 {
		t.Fatalf("%d users left, want 1", n)
	}
	var name, role, token, central string
	if err := db.QueryRow(`SELECT wiki_username, role, oauth_access_token, central_id FROM users WHERE id = ?`, oldID).
		Scan(&name, &role, &token, &central); err != nil {
		t.Fatalf("kept user: %v", err)
	}
	if name != "New Name" || role != "jury" || token != "fresh" || central != "4242" {
		t.Fatalf("kept user = %q %q %q %q", name, role, token, central)
	}
	if n := count(`SELECT COUNT(*) FROM articles WHERE submitter_id = ?`, oldID); n != 2 {
		t.Fatalf("articles of the kept user = %d, want 2", n)
	}
	if n := count(`SELECT COUNT(*) FROM contests WHERE created_by_id = ?`, oldID); n != 1 {
		t.Fatal("contest creator not moved")
	}
	if n := count(`SELECT COUNT(*) FROM contest_juries WHERE user_id = ?`, oldID); n != 1 {
		t.Fatalf("jury seats = %d, want 1", n)
	}
	if n := count(`SELECT COUNT(*) FROM reviews WHERE reviewer_id = ?`, oldID); n != 2 {
		t.Fatalf("reviews = %d, want 2 (one per article)", n)
	}
	if n := count(`SELECT COUNT(*) FROM community_chat_messages WHERE user_id = ? AND username = 'New Name'`, oldID); n != 2 {
		t.Fatalf("chat rows with the new name = %d, want 2", n)
	}

	// A plain rename (no row under the new name), and a name Feather doesn't know.
	if ok, err := RenameUser(db.DB, "New Name", "Newer Name"); err != nil || !ok {
		t.Fatalf("plain rename = %v, %v", ok, err)
	}
	if ok, err := RenameUser(db.DB, "Nobody", "Someone"); err != nil || ok {
		t.Fatalf("unknown user = %v, %v", ok, err)
	}
}
