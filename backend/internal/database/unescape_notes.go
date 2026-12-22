package database

import (
	"database/sql"
	"log"
	"regexp"
	"strconv"
)

// Older builds wrote the person's text into system messages and
// notifications with %q, which Go-escaped it: quote marks became \" and
// line breaks became \n. goQuotedNote matches the prefixes those builds
// wrote, then the Go-quoted text, then whatever followed it.
var goQuotedNote = regexp.MustCompile(
	`^(.*?(?: reviewed and marked this article as \w+| completed the re-review and marked the article as \w+| requested a re-review| commented)): ("(?:[^"\\]|\\.)*")(.*)$`,
)

// unescapeGoQuotedNote returns msg with its Go-quoted note turned back
// into the text as the person wrote it, in plain quotes. ok is false
// when msg has no such note or nothing in it was escaped.
func unescapeGoQuotedNote(msg string) (string, bool) {
	m := goQuotedNote.FindStringSubmatch(msg)
	if m == nil {
		return msg, false
	}
	note, err := strconv.Unquote(m[2])
	if err != nil {
		return msg, false
	}
	fixed := m[1] + `: "` + note + `"` + m[3]
	return fixed, fixed != msg
}

// unescapeGoQuotedNotes rewrites the escaped notes already stored in
// article_messages (system messages only) and notifications. Only rows
// with a backslash can have been escaped, so only those are read.
func unescapeGoQuotedNotes(db *sql.DB) {
	targets := []struct{ table, where string }{
		{"article_messages", "is_system = 1"},
		{"notifications", "1 = 1"},
	}
	for _, t := range targets {
		// INSTR, not LIKE: MySQL and SQLite treat a backslash in a
		// LIKE pattern differently.
		rows, err := db.Query(`SELECT id, message FROM `+t.table+` WHERE `+t.where+` AND INSTR(message, ?) > 0`, `\`)
		if err != nil {
			log.Printf("[migrate] unescape notes in %s: %v", t.table, err)
			continue
		}
		type fix struct {
			id  int64
			msg string
		}
		var fixes []fix
		for rows.Next() {
			var id int64
			var msg string
			if rows.Scan(&id, &msg) != nil {
				continue
			}
			if fixed, ok := unescapeGoQuotedNote(msg); ok {
				fixes = append(fixes, fix{id, fixed})
			}
		}
		rows.Close()
		for _, f := range fixes {
			_, _ = db.Exec(`UPDATE `+t.table+` SET message = ? WHERE id = ?`, f.msg, f.id)
		}
		if len(fixes) > 0 {
			log.Printf("[migrate] unescaped %d note(s) in %s", len(fixes), t.table)
		}
	}
}
