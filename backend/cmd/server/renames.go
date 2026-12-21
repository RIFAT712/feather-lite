package main

import (
	"database/sql"
	"fmt"
	"log"
	"time"

	"feather-backend/internal/database"
	"feather-backend/internal/mwclient"
)

// mergeRenamedUsers repairs users from before Feather followed renames
// (21 Dec 2026): a person renamed on the wiki who then logged in again got a
// second Feather user. For every user without a central id it asks Meta:
//   - the account exists: its central id is stored (later logins match on it);
//   - it does not: the name was renamed, so the user is renamed to the current
//     name, merging the second user into it when one exists.
//
// Without apply it only prints the plan. It deletes user rows when merging:
// take a backup first (AGENTS.md: feather-db-backup).
func mergeRenamedUsers(db *sql.DB, apply bool) {
	rows, err := db.Query("SELECT wiki_username FROM users WHERE central_id IS NULL ORDER BY id")
	if err != nil {
		log.Fatalf("[Renames] list users: %v", err)
	}
	var names []string
	for rows.Next() {
		var n string
		if rows.Scan(&n) == nil {
			names = append(names, n)
		}
	}
	rows.Close()
	mode := "DRY RUN (add -apply to change the database)"
	if apply {
		mode = "APPLYING"
	}
	log.Printf("[Renames] %s: %d users without a central id", mode, len(names))

	var renamed, merged, ids, unknown int
	for start := 0; start < len(names); start += 50 {
		batch := names[start:min(start+50, len(names))]
		central, err := mwclient.CentralIDs(batch)
		if err != nil {
			log.Fatalf("[Renames] central ids: %v", err)
		}
		for _, name := range batch {
			if id, ok := central[name]; ok {
				// A name renamed away and then registered by someone else: the
				// Feather row may be either person. Leave it for a person.
				if to, err := mwclient.RenamedTo(name); err == nil && to != "" {
					log.Printf("[Renames] %q exists (central id %s) but was also renamed to %q once: re-registered name, left for a person to check", name, id, to)
					continue
				}
				// Another row may already hold this id (the person logged in
				// after Feather began storing ids): then it is the same account.
				var other string
				if db.QueryRow("SELECT wiki_username FROM users WHERE central_id = ?", id).Scan(&other) == nil {
					log.Printf("[Renames] %q shares central id %s with %q: same account, left for a person to check", name, id, other)
					continue
				}
				ids++
				if apply {
					if _, err := db.Exec("UPDATE users SET central_id = ? WHERE wiki_username = ? AND central_id IS NULL", id, name); err != nil {
						log.Printf("[Renames] store central id of %q: %v", name, err)
					}
				}
				continue
			}
			// No account under this name: follow the renames to the current name.
			current := name
			for hop := 0; hop < 5; hop++ {
				next, err := mwclient.RenamedTo(current)
				if err != nil {
					log.Fatalf("[Renames] rename log of %q: %v", current, err)
				}
				if next == "" {
					break
				}
				current = next
				time.Sleep(200 * time.Millisecond) // be gentle with the API
			}
			if current == name {
				unknown++
				log.Printf("[Renames] %q: no global account and no rename found (left as is)", name)
				continue
			}
			var exists int
			hasRow := db.QueryRow("SELECT 1 FROM users WHERE wiki_username = ?", current).Scan(&exists) == nil
			if hasRow {
				merged++
				log.Printf("[Renames] %q was renamed to %q, which has its own Feather user: MERGE into %q's user", name, current, name)
			} else {
				renamed++
				log.Printf("[Renames] %q was renamed to %q: rename", name, current)
			}
			if apply {
				if _, err := followRename(db, name, current); err != nil {
					log.Printf("[Renames] %q -> %q FAILED: %v", name, current, err)
				}
			}
		}
	}
	verb := "would store"
	if apply {
		verb = "stored"
	}
	log.Printf("[Renames] done: %d central ids %s, %d renames, %d merges, %d unresolved", ids, verb, renamed, merged, unknown)
}

// followRename applies a wiki rename to the Feather user called oldName,
// unless that row is a different account: when it has a central id, the
// new name's account must have the same one.
func followRename(db *sql.DB, oldName, newName string) (bool, error) {
	var central sql.NullString
	if db.QueryRow("SELECT central_id FROM users WHERE wiki_username = ?", oldName).Scan(&central) == nil && central.String != "" {
		ids, err := mwclient.CentralIDs([]string{newName})
		if err != nil {
			return false, err
		}
		if ids[newName] != central.String {
			return false, fmt.Errorf("%q has central id %s but %q has %q: not the same account", oldName, central.String, newName, ids[newName])
		}
	}
	return database.RenameUser(db, oldName, newName)
}
