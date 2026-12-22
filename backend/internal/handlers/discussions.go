package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"feather-backend/internal/auth"
	"feather-backend/internal/database"
	"feather-backend/internal/models"
	"feather-backend/internal/mwclient"
)

type PostMessageRequest struct {
	Message string `json:"message"`
}

type ReReviewRequest struct {
	Note string `json:"note"`
}

// queryIDs returns the distinct ids a single-column query yields. The rows are
// closed before it returns, so callers can write (e.g. notifications) afterwards.
func (h *Handler) queryIDs(query string, args ...any) []int64 {
	rows, err := h.db.Query(query, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	seen := map[int64]bool{}
	var ids []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil && id > 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids
}

// GetArticleMessages returns all discussion messages for an article
func (h *Handler) GetArticleMessages(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	articleID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid article ID")
		return
	}

	rows, err := h.db.Query(`
		SELECT m.id, m.article_id, m.user_id, COALESCE(u.wiki_username, 'System'), COALESCE(u.role, 'participant'),
		       m.message, m.is_system, m.created_at
		FROM article_messages m
		LEFT JOIN users u ON m.user_id = u.id
		WHERE m.article_id = ?
		ORDER BY m.id ASC
	`, articleID)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to query article messages")
		return
	}
	defer rows.Close()

	items := make([]models.ArticleMessage, 0)
	for rows.Next() {
		var m models.ArticleMessage
		var isSystemInt int
		var createdAtStr sql.NullString
		if err := rows.Scan(&m.ID, &m.ArticleID, &m.UserID, &m.Username, &m.Role, &m.Message, &isSystemInt, &createdAtStr); err == nil {
			m.IsSystem = isSystemInt == 1
			if createdAtStr.Valid {
				if t := database.ParseFlexTime(createdAtStr.String); t != nil {
					m.CreatedAt = *t
				}
			}
			items = append(items, m)
		}
	}

	jsonResponse(w, http.StatusOK, map[string]any{
		"messages": items,
	})
}

// PostArticleMessage adds a discussion message to an article
func (h *Handler) PostArticleMessage(w http.ResponseWriter, r *http.Request) {
	currentUser := auth.GetUser(r.Context())
	if currentUser == nil {
		jsonError(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	idStr := chi.URLParam(r, "id")
	articleID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid article ID")
		return
	}

	var req PostMessageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	msgText := strings.TrimSpace(req.Message)
	if msgText == "" {
		jsonError(w, http.StatusBadRequest, "Message cannot be empty")
		return
	}

	var contestID, submitterID int64
	var assignedToID sql.NullInt64
	var title, contestCode, contestName string
	err = h.db.QueryRow(`
		SELECT a.contest_id, a.submitter_id, a.assigned_to_id, a.title, c.code, c.name
		FROM articles a
		JOIN contests c ON a.contest_id = c.id
		WHERE a.id = ?
	`, articleID).Scan(&contestID, &submitterID, &assignedToID, &title, &contestCode, &contestName)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Article not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Database error")
		return
	}

	// Must be submitter, jury, contest creator, or platform owner
	isSubmitter := currentUser.UserID == submitterID
	isJury := h.isUserJuryOrOrganizer(contestID, currentUser.UserID, currentUser.Role)
	if !isSubmitter && !isJury {
		jsonError(w, http.StatusForbidden, "You do not have permission to participate in this discussion")
		return
	}

	res, err := h.db.Exec(`
		INSERT INTO article_messages (article_id, user_id, message, is_system, created_at)
		VALUES (?, ?, ?, 0, CURRENT_TIMESTAMP)
	`, articleID, currentUser.UserID, msgText)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to save message")
		return
	}
	msgID, _ := res.LastInsertId()

	snippet := msgText
	// Cut by characters, not bytes: a byte cut splits Bengali letters.
	if r := []rune(snippet); len(r) > 80 {
		snippet = string(r[:77]) + "..."
	}

	// Every comment notification opens the article's discussion at this comment.
	commentLink := fmt.Sprintf("/contests/%s?article=%d&comment=%d", contestCode, articleID, msgID)

	// Route notification
	if isJury && !isSubmitter {
		// Notify submitter
		h.createNotification(
			submitterID,
			contestID,
			&articleID,
			"article_message",
			fmt.Sprintf("New comment on '%s'", title),
			fmt.Sprintf("%s commented: %s", currentUser.WikiUsername, quoteNote(snippet)),
			commentLink,
		)
	} else if isSubmitter {
		// The submitter's comment goes to whoever judged the article. Only an
		// article nobody has judged yet goes to its assigned jury, then to all
		// of the contest's juries. Juries land in the review console on this
		// article with the discussion open at the comment.
		juryLink := fmt.Sprintf("/contests/%s/review?article=%d&comment=%d", contestCode, articleID, msgID)
		for _, jid := range h.articleJuryRecipients(articleID, contestID, assignedToID, "'accepted', 'rejected'") {
			if jid == currentUser.UserID {
				continue
			}
			h.createNotification(
				jid,
				contestID,
				&articleID,
				"article_message",
				fmt.Sprintf("Comment from submitter on '%s'", title),
				fmt.Sprintf("%s commented: %s", currentUser.WikiUsername, quoteNote(snippet)),
				juryLink,
			)
		}
	}

	jsonResponse(w, http.StatusCreated, map[string]any{
		"success":    true,
		"message_id": msgID,
	})
}

// RequestArticleReReview requests a re-evaluation of a rejected article with submitter notes
func (h *Handler) RequestArticleReReview(w http.ResponseWriter, r *http.Request) {
	currentUser := auth.GetUser(r.Context())
	if currentUser == nil {
		jsonError(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	idStr := chi.URLParam(r, "id")
	articleID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid article ID")
		return
	}

	var req ReReviewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	note := strings.TrimSpace(req.Note)
	if note == "" {
		jsonError(w, http.StatusBadRequest, "Please provide an explanation of the revisions made")
		return
	}

	var contestID, submitterID int64
	var assignedToID sql.NullInt64
	var status, title, contestCode, contestName, contestWikiURL, submitterUsername string
	var reReviewRequested int
	var currentByteCount, currentWordCount int
	var contestEnd time.Time
	err = h.db.QueryRow(`
		SELECT a.contest_id, a.submitter_id, a.assigned_to_id, a.status, a.title, 
		       c.code, c.name, COALESCE(c.wiki_url, 'https://bn.wikipedia.org'),
		       u.wiki_username, COALESCE(a.re_review_requested, 0),
		       a.byte_count, a.word_count, c.end_date
		FROM articles a
		JOIN contests c ON a.contest_id = c.id
		JOIN users u ON a.submitter_id = u.id
		WHERE a.id = ?
	`, articleID).Scan(
		&contestID, &submitterID, &assignedToID, &status, &title,
		&contestCode, &contestName, &contestWikiURL,
		&submitterUsername, &reReviewRequested,
		&currentByteCount, &currentWordCount, &contestEnd,
	)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Article not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Database error")
		return
	}

	isAuthor := currentUser.UserID == submitterID || strings.EqualFold(currentUser.WikiUsername, submitterUsername)
	if !isAuthor && currentUser.Role != "owner" {
		jsonError(w, http.StatusForbidden, "Only the article submitter can request a re-review")
		return
	}

	if status != "rejected" {
		jsonError(w, http.StatusBadRequest, "Re-review can only be requested for rejected articles")
		return
	}

	if reReviewRequested == 1 {
		jsonError(w, http.StatusBadRequest, "A re-review request is already pending for this article")
		return
	}

	// Re-evaluate page metrics from Wikipedia (author likely updated or expanded the article)
	newByteCount := currentByteCount
	newWordCount := currentWordCount
	// Counts freeze when the contest ends (as in livecount): edits made
	// afterwards must not change an ended contest's ranking.
	if time.Now().Before(contestEnd) {
		if pageInfo, fetchErr := mwclient.FetchLatestPageMetrics(contestWikiURL, title); fetchErr == nil && pageInfo != nil && pageInfo.Exists {
			if pageInfo.ByteSize > 0 {
				newByteCount = pageInfo.ByteSize
			}
			if pageInfo.WordCount > 0 {
				newWordCount = pageInfo.WordCount
			}
		}
	}

	_, err = h.db.Exec(`
		UPDATE articles
		SET re_review_requested = 1, re_review_note = ?, re_reviewed_at = CURRENT_TIMESTAMP,
		    byte_count = ?, word_count = ?
		WHERE id = ?
	`, note, newByteCount, newWordCount, articleID)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to update re-review request")
		return
	}

	// Add system audit message into article discussion thread
	metricsDiff := ""
	if newWordCount != currentWordCount || newByteCount != currentByteCount {
		metricsDiff = fmt.Sprintf(" (Refreshed metrics: %d words, %d bytes)", newWordCount, newByteCount)
	}
	sysMsg := fmt.Sprintf("%s requested a re-review: %s%s", currentUser.WikiUsername, quoteNote(note), metricsDiff)
	_, _ = h.db.Exec(`
		INSERT INTO article_messages (article_id, user_id, message, is_system, created_at)
		VALUES (?, ?, ?, 1, CURRENT_TIMESTAMP)
	`, articleID, currentUser.UserID, sysMsg)

	// The request goes to the jury who rejected the article. Only when no
	// rejection is on record does it fall back to the assigned jury, then to
	// all of the contest's juries.
	notifMsg := fmt.Sprintf("%s requested a re-review for '%s': %s", currentUser.WikiUsername, title, note)
	for _, rid := range h.articleJuryRecipients(articleID, contestID, assignedToID, "'rejected'") {
		if rid == submitterID {
			continue
		}
		h.createNotification(
			rid,
			contestID,
			&articleID,
			"re_review_requested",
			fmt.Sprintf("Re-review requested: %s", title),
			notifMsg,
			fmt.Sprintf("/contests/%s/review?article=%d&discussion=1", contestCode, articleID),
		)
	}

	jsonResponse(w, http.StatusOK, map[string]any{
		"success":    true,
		"message":    "Re-review requested successfully",
		"word_count": newWordCount,
		"byte_count": newByteCount,
	})
}

// articleJuryRecipients returns the juries an article's discussion should reach:
// those whose review has one of the given decisions (a quoted SQL list), else
// the assigned jury, else every jury of the contest.
func (h *Handler) articleJuryRecipients(articleID, contestID int64, assignedToID sql.NullInt64, decisions string) []int64 {
	ids := h.queryIDs("SELECT reviewer_id FROM reviews WHERE article_id = ? AND status IN ("+decisions+")", articleID)
	if len(ids) == 0 && assignedToID.Valid && assignedToID.Int64 > 0 {
		ids = []int64{assignedToID.Int64}
	}
	if len(ids) == 0 {
		ids = h.queryIDs("SELECT user_id FROM contest_juries WHERE contest_id = ?", contestID)
	}
	return ids
}
