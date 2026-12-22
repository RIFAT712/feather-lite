package handlers

import "strings"

// quoteNote wraps text a person wrote (a review note, a comment, a
// re-review request) in plain double quotes for a system message or a
// notification.
//
// Do not use %q for this: it Go-escapes the text, so every quote mark
// becomes \" and every line break becomes \n, and people see those
// backslashes in the discussion.
func quoteNote(s string) string {
	return `"` + strings.TrimSpace(s) + `"`
}
