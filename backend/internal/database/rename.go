package database

import (
	"database/sql"
	"errors"
	"fmt"
)

// RenameUser follows a Wikimedia account rename: the Feather user called
// oldName becomes newName. If newName already has its own row (the person
// logged in, or was added as a jury or submitted for, under the new name
// before Feather knew of the rename), that row is merged into the old one:
// every reference moves over, then the duplicate row is deleted. The kept row
// is the old one, so its id (and its history) stays.
//
// It returns false when Feather has no user called oldName. Callers should
// call datagen.Bump() after a true result: standings and statistics show names.
// SQL runs on SQLite and MariaDB (AGENTS.md 5.N): MariaDB refuses a subquery
// on the table being changed, so those are wrapped in derived tables.
func RenameUser(db *sql.DB, oldName, newName string) (bool, error) {
	if oldName == "" || newName == "" || oldName == newName {
		return false, nil
	}
	tx, err := db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	var keep int64
	if err := tx.QueryRow("SELECT id FROM users WHERE wiki_username = ?", oldName).Scan(&keep); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	var dup int64
	switch err := tx.QueryRow("SELECT id FROM users WHERE wiki_username = ?", newName).Scan(&dup); {
	case err == nil:
		if err := mergeUser(tx, keep, dup); err != nil {
			return false, fmt.Errorf("merge user %d into %d: %w", dup, keep, err)
		}
	case !errors.Is(err, sql.ErrNoRows):
		return false, err
	}

	for _, q := range []string{
		"UPDATE users SET wiki_username = ? WHERE id = ?",
		// Names copied into chat rows when they were written.
		"UPDATE community_chat_messages SET username = ? WHERE user_id = ?",
		"UPDATE user_chat_moderation SET username = ? WHERE user_id = ?",
	} {
		if _, err := tx.Exec(q, newName, keep); err != nil {
			return false, err
		}
	}
	return true, tx.Commit()
}

// roleRank orders platform roles; a merge keeps the higher one.
var roleRank = map[string]int{"participant": 0, "jury": 1, "admin": 2, "owner": 3}

// mergeUser moves everything of user dup to user keep and deletes dup.
// References move first and the row is deleted last: SQLite cascades the
// delete (ON DELETE CASCADE), the MariaDB schema has no foreign keys.
func mergeUser(tx *sql.Tx, keep, dup int64) error {
	steps := []struct {
		q    string
		args []any
	}{
		// Rows keyed by (something, user): drop dup's copy where keep has one.
		{`DELETE FROM contest_juries WHERE user_id = ? AND contest_id IN
			(SELECT contest_id FROM (SELECT contest_id FROM contest_juries WHERE user_id = ?) AS t)`, []any{dup, keep}},
		{`DELETE FROM contest_organizers WHERE user_id = ? AND contest_id IN
			(SELECT contest_id FROM (SELECT contest_id FROM contest_organizers WHERE user_id = ?) AS t)`, []any{dup, keep}},
		{`DELETE FROM reviews WHERE reviewer_id = ? AND article_id IN
			(SELECT article_id FROM (SELECT article_id FROM reviews WHERE reviewer_id = ?) AS t)`, []any{dup, keep}},
		{`DELETE FROM contest_jury_restrictions WHERE id IN (SELECT id FROM (
			SELECT d.id FROM contest_jury_restrictions d JOIN contest_jury_restrictions k
			  ON k.contest_id = d.contest_id AND k.submitter_user_id = d.submitter_user_id AND k.jury_user_id = ?
			WHERE d.jury_user_id = ?) AS t)`, []any{keep, dup}},
		{`DELETE FROM contest_jury_restrictions WHERE id IN (SELECT id FROM (
			SELECT d.id FROM contest_jury_restrictions d JOIN contest_jury_restrictions k
			  ON k.contest_id = d.contest_id AND k.jury_user_id = d.jury_user_id AND k.submitter_user_id = ?
			WHERE d.submitter_user_id = ?) AS t)`, []any{keep, dup}},
	}
	for _, c := range [][2]string{
		{"contests", "created_by_id"},
		{"contest_juries", "user_id"},
		{"contest_organizers", "user_id"},
		{"contest_jury_restrictions", "jury_user_id"},
		{"contest_jury_restrictions", "submitter_user_id"},
		{"articles", "submitter_id"},
		{"articles", "assigned_to_id"},
		{"articles", "locked_by_id"},
		{"reviews", "reviewer_id"},
		{"talk_page_jobs", "requested_by_id"},
		{"notifications", "user_id"},
		{"article_messages", "user_id"},
		{"community_chat_messages", "user_id"},
		{"user_chat_moderation", "user_id"},
	} {
		steps = append(steps, struct {
			q    string
			args []any
		}{fmt.Sprintf("UPDATE %s SET %s = ? WHERE %s = ?", c[0], c[1], c[1]), []any{keep, dup}})
	}
	for _, s := range steps {
		if _, err := tx.Exec(s.q, s.args...); err != nil {
			return fmt.Errorf("%s: %w", s.q, err)
		}
	}

	// Account data: the newest OAuth tokens win (the talk queue edits with
	// them), and the higher role. Read dup's before deleting it; central_id
	// is unique, so it moves only once dup is gone.
	var keepRole, dupRole string
	var dupAccess, dupRefresh, dupCentral sql.NullString
	if err := tx.QueryRow("SELECT role FROM users WHERE id = ?", keep).Scan(&keepRole); err != nil {
		return err
	}
	if err := tx.QueryRow("SELECT role, oauth_access_token, oauth_refresh_token, central_id FROM users WHERE id = ?", dup).
		Scan(&dupRole, &dupAccess, &dupRefresh, &dupCentral); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM users WHERE id = ?", dup); err != nil {
		return err
	}
	if roleRank[dupRole] > roleRank[keepRole] {
		if _, err := tx.Exec("UPDATE users SET role = ? WHERE id = ?", dupRole, keep); err != nil {
			return err
		}
	}
	if dupAccess.String != "" {
		if _, err := tx.Exec("UPDATE users SET oauth_access_token = ?, oauth_refresh_token = ? WHERE id = ?",
			dupAccess.String, dupRefresh.String, keep); err != nil {
			return err
		}
	}
	if dupCentral.String != "" {
		if _, err := tx.Exec("UPDATE users SET central_id = ? WHERE id = ? AND central_id IS NULL", dupCentral.String, keep); err != nil {
			return err
		}
	}
	return nil
}
