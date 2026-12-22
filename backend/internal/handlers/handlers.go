package handlers

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"feather-backend/internal/auth"
	"feather-backend/internal/balancer"
	"feather-backend/internal/config"
	"feather-backend/internal/database"
	"feather-backend/internal/datagen"
	"feather-backend/internal/models"
	"feather-backend/internal/mwclient"
	"feather-backend/internal/worker"
)

type Handler struct {
	cfg       *config.Config
	db        *database.DB
	talkQueue *worker.TalkQueueWorker
}

func New(cfg *config.Config, db *database.DB, talkQueue *worker.TalkQueueWorker) *Handler {
	aggScope = func(code string) ([]int64, error) {
		var id int64
		if err := db.QueryRow("SELECT id FROM contests WHERE code = ?", code).Scan(&id); err != nil {
			return nil, err
		}
		_, args, err := db.ContestScope(id)
		ids := make([]int64, len(args))
		for i, a := range args {
			ids[i] = a.(int64)
		}
		return ids, err
	}
	return &Handler{
		cfg:       cfg,
		db:        db,
		talkQueue: talkQueue,
	}
}

func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	jsonResponse(w, http.StatusOK, map[string]string{
		"status":  "healthy",
		"service": "feather-backend",
		"version": "2.0.0",
		"db_type": h.cfg.DBType,
	})
}

// -------------------------------------------------------------
// OAuth 2.0 Endpoints
// -------------------------------------------------------------

func sanitizeReturnTo(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	// Prevent open redirects: must start with / and not // or /\\
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") && !strings.HasPrefix(raw, "/\\") {
		return raw
	}
	return ""
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	state := hex.EncodeToString(b)

	// Save state in temporary cookie for CSRF protection
	http.SetCookie(w, &http.Cookie{
		Name:     "oauth_state",
		Value:    state,
		Path:     "/",
		MaxAge:   300,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})

	// Save returnTo destination if provided
	returnTo := sanitizeReturnTo(r.URL.Query().Get("returnTo"))
	if returnTo == "" {
		returnTo = sanitizeReturnTo(r.URL.Query().Get("redirect"))
	}
	if returnTo != "" {
		http.SetCookie(w, &http.Cookie{
			Name:     "oauth_return_to",
			Value:    returnTo,
			Path:     "/",
			MaxAge:   300,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
		})
	}

	authURL := mwclient.GetAuthorizeURL(h.cfg, state)
	http.Redirect(w, r, authURL, http.StatusTemporaryRedirect)
}

func (h *Handler) DevLogin(w http.ResponseWriter, r *http.Request) {
	// Passwordless login as any user/role: never on a real deployment.
	// It used to be reachable at https://<tool>.toolforge.org/auth/dev-login
	// and, with no parameters, issued a platform-owner session.
	if !h.cfg.DevLoginEnabled {
		http.NotFound(w, r)
		return
	}
	username := r.URL.Query().Get("username")
	if username == "" {
		username = h.cfg.OwnerUsername
	}

	requestedRole := r.URL.Query().Get("role")

	var user models.User
	err := h.db.QueryRow("SELECT id, wiki_username, role FROM users WHERE wiki_username = ?", username).Scan(
		&user.ID, &user.WikiUsername, &user.Role,
	)
	if err == sql.ErrNoRows {
		// Auto-provision dev user with rights verification
		role := "participant"
		if strings.EqualFold(username, h.cfg.OwnerUsername) || requestedRole == "owner" {
			role = "owner"
		} else if requestedRole != "" {
			role = requestedRole
		} else if hasAdmin, err := mwclient.CheckIsAdminOnAnyWiki(username); err == nil && hasAdmin {
			role = "admin"
		} else if strings.Contains(strings.ToLower(username), "admin") {
			role = "admin"
		}
		res, insErr := h.db.Exec("INSERT INTO users (wiki_username, role) VALUES (?, ?)", username, role)
		if insErr != nil {
			jsonError(w, http.StatusInternalServerError, "Failed to create dev user")
			return
		}
		user.ID, _ = res.LastInsertId()
		user.WikiUsername = username
		user.Role = role
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Database error")
		return
	} else {
		// Update role if requested, owner, or verified admin
		if strings.EqualFold(username, h.cfg.OwnerUsername) && user.Role != "owner" {
			user.Role = "owner"
			_, _ = h.db.Exec("UPDATE users SET role = 'owner' WHERE id = ?", user.ID)
		} else if requestedRole != "" && user.Role != requestedRole {
			user.Role = requestedRole
			_, _ = h.db.Exec("UPDATE users SET role = ? WHERE id = ?", requestedRole, user.ID)
		} else if user.Role != "owner" && user.Role != "admin" {
			if hasAdmin, err := mwclient.CheckIsAdminOnAnyWiki(username); err == nil && hasAdmin {
				user.Role = "admin"
				_, _ = h.db.Exec("UPDATE users SET role = 'admin' WHERE id = ?", user.ID)
			}
		}
	}

	tokenString, err := auth.GenerateToken(h.cfg, &user)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to generate token")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "feather_token",
		Value:    tokenString,
		Path:     "/",
		MaxAge:   7 * 86400,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})

	redirectTarget := h.cfg.FrontendURL
	returnTo := sanitizeReturnTo(r.URL.Query().Get("returnTo"))
	if returnTo == "" {
		returnTo = sanitizeReturnTo(r.URL.Query().Get("redirect"))
	}
	if returnTo != "" {
		if strings.HasPrefix(h.cfg.FrontendURL, "http://") || strings.HasPrefix(h.cfg.FrontendURL, "https://") {
			redirectTarget = strings.TrimRight(h.cfg.FrontendURL, "/") + returnTo
		} else {
			redirectTarget = returnTo
		}
	}

	http.Redirect(w, r, redirectTarget, http.StatusSeeOther)
}

func (h *Handler) Callback(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	state := r.URL.Query().Get("state")

	stateCookie, err := r.Cookie("oauth_state")
	if err != nil || stateCookie.Value != state {
		http.Error(w, "Invalid OAuth state parameter", http.StatusBadRequest)
		return
	}

	accessToken, refreshToken, err := mwclient.ExchangeCodeForToken(h.cfg, code)
	if err != nil {
		log.Printf("[OAuth] Token exchange failed: %v", err)
		http.Redirect(w, r, fmt.Sprintf("%s?error=token_exchange_failed", h.cfg.FrontendURL), http.StatusTemporaryRedirect)
		return
	}

	profile, err := mwclient.FetchUserProfile(accessToken)
	if err != nil {
		log.Printf("[OAuth] Profile fetch failed: %v", err)
		http.Redirect(w, r, fmt.Sprintf("%s?error=profile_fetch_failed", h.cfg.FrontendURL), http.StatusTemporaryRedirect)
		return
	}

	// Check if user has admin/sysop or higher rights on ANY Wikimedia wiki
	isAdmin := false
	if !strings.EqualFold(profile.Username, h.cfg.OwnerUsername) {
		if hasAdminRights, checkErr := mwclient.CheckIsAdminOnAnyWiki(profile.Username); checkErr == nil {
			isAdmin = hasAdminRights
			if isAdmin {
				log.Printf("[OAuth] User %s verified as MediaWiki admin/elevated user", profile.Username)
			}
		} else {
			log.Printf("[OAuth] Warning: Failed to check admin rights for %s: %v", profile.Username, checkErr)
		}
	}

	// Upsert User. The account is matched on its CentralAuth id first, which a
	// rename does not change: matching on the name alone gave a renamed
	// person a second, empty Feather user.
	var user models.User
	err = sql.ErrNoRows
	if profile.Sub != "" {
		err = h.db.QueryRow("SELECT id, wiki_username, role FROM users WHERE central_id = ?", profile.Sub).Scan(
			&user.ID, &user.WikiUsername, &user.Role,
		)
		if err == nil && user.WikiUsername != profile.Username {
			// Renamed on the wiki since the last login (and the rename was not
			// seen on the event stream). Merges any row made under the new name.
			if _, rErr := database.RenameUser(h.db.DB, user.WikiUsername, profile.Username); rErr != nil {
				log.Printf("[OAuth] Rename %q -> %q failed: %v", user.WikiUsername, profile.Username, rErr)
				http.Error(w, "Failed to update renamed user", http.StatusInternalServerError)
				return
			}
			log.Printf("[OAuth] %q was renamed to %q on the wiki; Feather user %d follows", user.WikiUsername, profile.Username, user.ID)
			datagen.Bump()
			_ = h.db.QueryRow("SELECT wiki_username, role FROM users WHERE id = ?", user.ID).Scan(&user.WikiUsername, &user.Role)
		}
	}
	if err == sql.ErrNoRows {
		var rowCentral sql.NullString
		err = h.db.QueryRow("SELECT id, wiki_username, role, central_id FROM users WHERE wiki_username = ?", profile.Username).Scan(
			&user.ID, &user.WikiUsername, &user.Role, &rowCentral,
		)
		if err == nil && profile.Sub != "" && rowCentral.String != "" && rowCentral.String != profile.Sub {
			// The row under this name belongs to another account: its owner
			// was renamed and someone else then registered the old name. Move
			// that row to its owner's current name; this person is a new user.
			current, lookupErr := mwclient.NameOfCentralID(rowCentral.String)
			if lookupErr != nil || current == "" || current == profile.Username {
				log.Printf("[OAuth] %q is held by central id %s, not %s; current name unknown (%v)", profile.Username, rowCentral.String, profile.Sub, lookupErr)
				http.Error(w, "This username belongs to another Feather account; please contact the maintainers", http.StatusConflict)
				return
			}
			if _, rErr := database.RenameUser(h.db.DB, profile.Username, current); rErr != nil {
				log.Printf("[OAuth] Moving %q to %q failed: %v", profile.Username, current, rErr)
				http.Error(w, "Failed to update renamed user", http.StatusInternalServerError)
				return
			}
			log.Printf("[OAuth] %q (central id %s) was renamed to %q; the name now belongs to central id %s", profile.Username, rowCentral.String, current, profile.Sub)
			datagen.Bump()
			user = models.User{}
			err = sql.ErrNoRows
		}
	}

	if err == sql.ErrNoRows {
		role := "participant"
		if strings.EqualFold(profile.Username, h.cfg.OwnerUsername) {
			role = "owner"
		} else if isAdmin {
			role = "admin"
		}
		res, insErr := h.db.Exec(
			"INSERT INTO users (wiki_username, role, oauth_access_token, oauth_refresh_token, central_id) VALUES (?, ?, ?, ?, ?)",
			profile.Username, role, accessToken, refreshToken, nullIfEmpty(profile.Sub),
		)
		if insErr != nil {
			log.Printf("[OAuth] User insert error: %v", insErr)
			http.Error(w, "Failed to register user", http.StatusInternalServerError)
			return
		}
		user.ID, _ = res.LastInsertId()
		user.WikiUsername = profile.Username
		user.Role = role
	} else {
		// Update access token and auto-promote/refresh role
		if strings.EqualFold(profile.Username, h.cfg.OwnerUsername) {
			user.Role = "owner"
		} else if isAdmin && user.Role != "owner" {
			user.Role = "admin"
		}
		if refreshToken != "" {
			_, _ = h.db.Exec("UPDATE users SET oauth_access_token = ?, oauth_refresh_token = ?, role = ? WHERE id = ?", accessToken, refreshToken, user.Role, user.ID)
		} else {
			_, _ = h.db.Exec("UPDATE users SET oauth_access_token = ?, role = ? WHERE id = ?", accessToken, user.Role, user.ID)
		}
		if profile.Sub != "" {
			// Users from before central ids were stored get theirs now.
			_, _ = h.db.Exec("UPDATE users SET central_id = ? WHERE id = ? AND central_id IS NULL", profile.Sub, user.ID)
		}
	}

	// Issue JWT session cookie
	jwtToken, err := auth.GenerateToken(h.cfg, &user)
	if err != nil {
		http.Error(w, "Session generation failed", http.StatusInternalServerError)
		return
	}
	auth.SetAuthCookie(w, jwtToken, strings.HasPrefix(h.cfg.OAuthCallbackURL, "https://"))

	// Determine redirect target (supports returnTo parameter via cookie)
	redirectTarget := h.cfg.FrontendURL
	if returnCookie, err := r.Cookie("oauth_return_to"); err == nil && returnCookie.Value != "" {
		if target := sanitizeReturnTo(returnCookie.Value); target != "" {
			if strings.HasPrefix(h.cfg.FrontendURL, "http://") || strings.HasPrefix(h.cfg.FrontendURL, "https://") {
				redirectTarget = strings.TrimRight(h.cfg.FrontendURL, "/") + target
			} else {
				redirectTarget = target
			}
		}
		// Clear oauth_return_to cookie
		http.SetCookie(w, &http.Cookie{
			Name:     "oauth_return_to",
			Value:    "",
			Path:     "/",
			Expires:  time.Unix(0, 0),
			MaxAge:   -1,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
		})
	}

	// Redirect to frontend
	http.Redirect(w, r, redirectTarget, http.StatusTemporaryRedirect)
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	auth.ClearAuthCookie(w)
	jsonResponse(w, http.StatusOK, map[string]string{"message": "Logged out successfully"})
}

func (h *Handler) GetMe(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUser(r.Context())
	if user == nil {
		jsonResponse(w, http.StatusOK, map[string]any{
			"is_authenticated": false,
			"role":             "anonymous",
			"is_owner":         false,
			"is_admin":         false,
		})
		return
	}

	var dbRole string
	err := h.db.QueryRow("SELECT role FROM users WHERE id = ?", user.UserID).Scan(&dbRole)
	if err == nil && dbRole != "" {
		user.Role = dbRole
	}

	role := user.Role
	isOwner := h.isPlatformOwner(user)
	if isOwner {
		role = "owner"
	}
	isAdmin := h.isPlatformAdminOrOwner(user)
	if !isOwner && !isAdmin {
		if hasAdmin, err := mwclient.CheckIsAdminOnAnyWiki(user.WikiUsername); err == nil && hasAdmin {
			isAdmin = true
			role = "admin"
			user.Role = "admin"
			_, _ = h.db.Exec("UPDATE users SET role = 'admin' WHERE id = ?", user.UserID)
		}
	} else if !isOwner && isAdmin {
		role = "admin"
	}

	jsonResponse(w, http.StatusOK, map[string]any{
		"is_authenticated": true,
		"user_id":          user.UserID,
		"wiki_username":    user.WikiUsername,
		"role":             role,
		"is_owner":         isOwner,
		"is_admin":         isAdmin,
	})
}

// checkAndPromoteUser checks Wikimedia admin/steward rights for a user and updates the DB if elevated.
func (h *Handler) checkAndPromoteUser(username string) {
	clean := strings.TrimSpace(username)
	if clean == "" || strings.EqualFold(clean, h.cfg.OwnerUsername) {
		return
	}
	if hasAdmin, err := mwclient.CheckIsAdminOnAnyWiki(clean); err == nil && hasAdmin {
		_, _ = h.db.Exec("UPDATE users SET role = 'admin' WHERE LOWER(wiki_username) = LOWER(?) AND role != 'owner'", clean)
	}
}

// SyncUnverifiedUsers checks users in the database whose role is not yet owner or admin and verifies them on Wikimedia.
func (h *Handler) SyncUnverifiedUsers() {
	rows, err := h.db.Query("SELECT id, wiki_username FROM users WHERE role NOT IN ('owner', 'admin')")
	if err != nil {
		return
	}
	defer rows.Close()

	type uItem struct {
		id   int64
		name string
	}
	var unverified []uItem
	for rows.Next() {
		var u uItem
		if err := rows.Scan(&u.id, &u.name); err == nil {
			unverified = append(unverified, u)
		}
	}
	rows.Close()

	for _, u := range unverified {
		if strings.EqualFold(u.name, h.cfg.OwnerUsername) {
			_, _ = h.db.Exec("UPDATE users SET role = 'owner' WHERE id = ?", u.id)
			continue
		}
		if hasAdmin, err := mwclient.CheckIsAdminOnAnyWiki(u.name); err == nil && hasAdmin {
			_, _ = h.db.Exec("UPDATE users SET role = 'admin' WHERE id = ? AND role != 'owner'", u.id)
			log.Printf("[ElevatedSync] Verified MediaWiki admin rights for %s -> role set to admin", u.name)
		}
	}
}

// GetElevatedUsers returns a dictionary of usernames mapped to their elevated role ("owner" | "admin").
func (h *Handler) GetElevatedUsers(w http.ResponseWriter, r *http.Request) {
	rolesMap := make(map[string]string)
	if h.cfg.OwnerUsername != "" {
		rolesMap[h.cfg.OwnerUsername] = "owner"
	}

	// 1. Fetch from database
	// Every role a UserBadge displays, so badges need no per-user lookups.
	rows, err := h.db.Query("SELECT wiki_username, role FROM users WHERE role IN ('owner', 'admin', 'steward')")
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var uname, role string
			if err := rows.Scan(&uname, &role); err == nil {
				if h.cfg.OwnerUsername != "" && strings.EqualFold(uname, h.cfg.OwnerUsername) {
					rolesMap[uname] = "owner"
				} else {
					rolesMap[uname] = role
				}
			}
		}
	}

	// 2. Overlay any verified admins from memory cache
	for uname, isAdmin := range mwclient.GetAllCachedAdmins() {
		if isAdmin {
			if _, exists := rolesMap[uname]; !exists {
				if h.cfg.OwnerUsername != "" && strings.EqualFold(uname, h.cfg.OwnerUsername) {
					rolesMap[uname] = "owner"
				} else {
					rolesMap[uname] = "admin"
				}
			}
		}
	}

	// 3. Proactively sync any unverified users in background
	go h.SyncUnverifiedUsers()

	jsonResponse(w, http.StatusOK, rolesMap)
}

// GetUserRole dynamically checks and returns a user's role ("owner" | "admin" | "participant").
// It verifies live MediaWiki rights (CentralAuth & local wiki) without requiring manual DB entries.
func (h *Handler) GetUserRole(w http.ResponseWriter, r *http.Request) {
	username := strings.TrimSpace(chi.URLParam(r, "username"))
	if username == "" {
		jsonError(w, http.StatusBadRequest, "Username is required")
		return
	}

	// 1. Platform owner check
	if strings.EqualFold(username, h.cfg.OwnerUsername) {
		jsonResponse(w, http.StatusOK, map[string]any{"username": username, "role": "owner"})
		return
	}

	// 2. In-memory rights cache check (instant O(1))
	if isAdmin, cached := mwclient.IsCachedAdmin(username); cached && isAdmin {
		jsonResponse(w, http.StatusOK, map[string]any{"username": username, "role": "admin"})
		return
	}

	// 3. Database check
	var dbRole string
	var userID int64
	err := h.db.QueryRow("SELECT id, role FROM users WHERE LOWER(wiki_username) = LOWER(?)", username).Scan(&userID, &dbRole)
	if err == nil && (dbRole == "admin" || dbRole == "steward" || dbRole == "owner") {
		jsonResponse(w, http.StatusOK, map[string]any{"username": username, "role": dbRole})
		return
	}

	// 4. Live CentralAuth / MediaWiki verification
	isAdmin, err := mwclient.CheckIsAdminOnAnyWiki(username)
	if err == nil && isAdmin {
		if userID > 0 {
			_, _ = h.db.Exec("UPDATE users SET role = 'admin' WHERE id = ? AND role != 'owner'", userID)
		}
		jsonResponse(w, http.StatusOK, map[string]any{"username": username, "role": "admin"})
		return
	}

	role := "participant"
	if dbRole != "" {
		role = dbRole
	}
	jsonResponse(w, http.StatusOK, map[string]any{"username": username, "role": role})
}

// -------------------------------------------------------------
// Contest Endpoints
// -------------------------------------------------------------

func parseFlexibleDate(dateStr string, tz string, defaultTime time.Time) time.Time {
	if strings.TrimSpace(dateStr) == "" {
		return defaultTime.UTC()
	}
	loc, err := time.LoadLocation(strings.TrimSpace(tz))
	if err != nil {
		loc = time.UTC
	}
	formats := []string{
		time.RFC3339,
		time.RFC3339Nano,
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		"2006-01-02",
	}
	for _, f := range formats {
		if t, err := time.ParseInLocation(f, dateStr, loc); err == nil {
			return t.UTC()
		}
	}
	return defaultTime.UTC()
}

func generateContestCode() string {
	const charset = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, 4)
	raw := make([]byte, 4)
	_, _ = rand.Read(raw)
	for i := 0; i < 4; i++ {
		b[i] = charset[int(raw[i])%len(charset)]
	}
	return string(b)
}

func (h *Handler) CreateContest(w http.ResponseWriter, r *http.Request) {
	// 1. Strictly enforce authentication - user MUST be logged in
	currentUser := auth.GetUser(r.Context())
	if currentUser == nil || currentUser.UserID <= 0 {
		jsonError(w, http.StatusUnauthorized, "Authentication required to create a contest")
		return
	}

	var req models.CreateContestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request JSON payload")
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		jsonError(w, http.StatusBadRequest, "Contest name is required")
		return
	}

	// 2. Validate organizers - at least 1 organizer is required
	cleanOrganizers := make([]string, 0)
	for _, org := range req.Organizers {
		if t := strings.TrimSpace(org); t != "" {
			cleanOrganizers = append(cleanOrganizers, t)
		}
	}
	if len(cleanOrganizers) == 0 && strings.TrimSpace(currentUser.WikiUsername) != "" {
		cleanOrganizers = append(cleanOrganizers, strings.TrimSpace(currentUser.WikiUsername))
	}
	if len(cleanOrganizers) == 0 {
		jsonError(w, http.StatusBadRequest, "At least one contest organizer is required")
		return
	}

	// 3. Validate juries - for standard contests, at least 1 jury member is required
	cleanJuries := make([]string, 0)
	if !req.IsUmbrella {
		for _, j := range req.Juries {
			if t := strings.TrimSpace(j); t != "" {
				cleanJuries = append(cleanJuries, t)
			}
		}
		if len(cleanJuries) == 0 {
			jsonError(w, http.StatusBadRequest, "At least one jury member is required")
			return
		}
	}

	// Always generate a random 4-character code (lowercase alphanumeric)
	var code string
	for attempt := 0; attempt < 15; attempt++ {
		candidate := generateContestCode()
		var existingID int64
		err := h.db.QueryRow("SELECT id FROM contests WHERE code = ?", candidate).Scan(&existingID)
		if err == sql.ErrNoRows {
			code = candidate
			break
		}
	}
	if code == "" {
		code = generateContestCode()
	}

	wikiDbName := strings.TrimSpace(req.WikiDbName)
	if wikiDbName == "" {
		wikiDbName = "bnwiki"
	}
	wikiURL := strings.TrimSpace(req.WikiURL)
	if wikiURL == "" {
		wikiURL = "https://bn.wikipedia.org"
	}
	if msg := invalidWikiSettings(wikiURL, req.TalkTemplateName); msg != "" {
		jsonError(w, http.StatusBadRequest, msg)
		return
	}
	for _, p := range req.ParticipatingWikis {
		if msg := invalidWikiSettings(p.URL, p.TalkTemplateName); msg != "" {
			jsonError(w, http.StatusBadRequest, msg)
			return
		}
	}
	wikiLang := strings.TrimSpace(req.WikiLang)
	if wikiLang == "" {
		wikiLang = "bn"
	}
	wikiTZ := strings.TrimSpace(req.WikiTZ)
	if wikiTZ == "" {
		wikiTZ = "UTC"
	}

	now := time.Now().UTC()
	startDate := parseFlexibleDate(req.StartDate, wikiTZ, now)
	endDate := parseFlexibleDate(req.EndDate, wikiTZ, now.Add(30*24*time.Hour))
	// Community editions created below share these dates.
	if endDate.Before(startDate) {
		jsonError(w, http.StatusBadRequest, "End date cannot be earlier than start date")
		return
	}
	typed := append(append([]string{}, cleanOrganizers...), cleanJuries...)
	for _, p := range req.ParticipatingWikis {
		typed = append(typed, p.Juries...)
	}
	if h.rejectUnknownWikiUsers(w, typed) {
		return
	}

	tx, err := h.db.Begin()
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to start database transaction")
		return
	}
	defer tx.Rollback()

	createdByID := &currentUser.UserID

	isUmbrellaInt := 0
	if req.IsUmbrella {
		isUmbrellaInt = 1
	}

	insertContestQuery := `
		INSERT INTO contests (
			code, name, description, wiki_dbname, wiki_url, wiki_lang, wiki_tz, onwiki_page_url,
			start_date, end_date, status, is_draft,
			rule_must_be_creator, rule_no_redirect, rule_no_disambig, rule_mainspace_only, rule_created_in_window,
			custom_creation_start_date, custom_creation_end_date,
			min_bytes, min_words, min_refs, max_submissions_per_user, rank_by_words,
			add_talk_template, talk_template_name, distribute_jury_queue, is_umbrella, parent_contest_id, created_by_id
		) VALUES (
			?, ?, ?, ?, ?, ?, ?, ?,
			?, ?, ?, ?,
			?, ?, ?, ?, ?,
			?, ?,
			?, ?, ?, ?, ?,
			?, ?, ?, ?, NULL, ?
		)
	`
	status := "pending_approval"
	if h.isPlatformOwner(currentUser) {
		status = "active"
	}
	isDraft := 0
	mustBeCreator := 0
	if req.RuleMustBeCreator {
		mustBeCreator = 1
	}
	noRedirect := 0
	if req.RuleNoRedirect {
		noRedirect = 1
	}
	noDisambig := 0
	if req.RuleNoDisambig {
		noDisambig = 1
	}
	mainspaceOnly := 0
	if req.RuleMainspaceOnly {
		mainspaceOnly = 1
	}
	createdInWindow := 0
	if req.RuleCreatedInWindow {
		createdInWindow = 1
	}
	distributeJuryQueue := 0
	if req.DistributeJuryQueue {
		distributeJuryQueue = 1
	}
	var customCreationStart, customCreationEnd *time.Time
	if !req.RuleCreatedInWindow {
		if strings.TrimSpace(req.CustomCreationStartDate) != "" {
			t := parseFlexibleDate(req.CustomCreationStartDate, wikiTZ, startDate)
			customCreationStart = &t
		}
		if strings.TrimSpace(req.CustomCreationEndDate) != "" {
			t := parseFlexibleDate(req.CustomCreationEndDate, wikiTZ, endDate)
			customCreationEnd = &t
		}
	}
	rankByWords := 0
	if req.RankByWords {
		rankByWords = 1
	}
	addTalkTemplate := 0
	if req.AddTalkTemplate {
		addTalkTemplate = 1
	}

	res, err := tx.Exec(
		insertContestQuery,
		code, req.Name, req.Description, wikiDbName, wikiURL, wikiLang, wikiTZ, strings.TrimSpace(req.OnwikiPageURL),
		startDate, endDate, status, isDraft,
		mustBeCreator, noRedirect, noDisambig, mainspaceOnly, createdInWindow,
		customCreationStart, customCreationEnd,
		req.MinBytes, req.MinWords, req.MinRefs, req.MaxSubmissionsPerUser, rankByWords,
		addTalkTemplate, req.TalkTemplateName, distributeJuryQueue, isUmbrellaInt, createdByID,
	)
	if err != nil {
		log.Printf("[CreateContest] Error inserting contest: %v", err)
		jsonError(w, http.StatusInternalServerError, "Failed to create contest in database")
		return
	}

	contestID, err := res.LastInsertId()
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to retrieve contest ID")
		return
	}

	// Build jury list - only include juries explicitly specified in cleanJuries
	roleErr := error(nil)
	if !req.IsUmbrella {
		roleErr = syncContestRoleUsers(tx, "contest_juries", contestID, cleanJuries, "jury", false)
	}
	// Persist designated organizers without adding them to contest_juries
	if roleErr == nil {
		roleErr = syncContestRoleUsers(tx, "contest_organizers", contestID, cleanOrganizers, "participant", false)
	}
	if roleErr != nil {
		log.Printf("[CreateContest] Saving juries/organizers failed: %v", roleErr)
		jsonError(w, http.StatusInternalServerError, "Failed to save the contest's juries and organizers")
		return
	}

	// If this is a Multi-Community Campaign, attach any selected existing contests
	if req.IsUmbrella {
		for _, cCode := range req.ExistingContestCodes {
			cCode = strings.TrimSpace(cCode)
			if cCode != "" {
				if targetID, ok := h.canLinkToCampaign(currentUser, "code = ?", cCode, contestID); ok {
					_, _ = tx.Exec("UPDATE contests SET parent_contest_id = ? WHERE id = ? AND is_umbrella = 0", contestID, targetID)
				}
			}
		}
		for _, cID := range req.ExistingContestIDs {
			if cID > 0 {
				if targetID, ok := h.canLinkToCampaign(currentUser, "id = ?", cID, contestID); ok {
					_, _ = tx.Exec("UPDATE contests SET parent_contest_id = ? WHERE id = ? AND is_umbrella = 0", contestID, targetID)
				}
			}
		}
	}

	// If this is a Multi-Community Campaign, spawn initial sub-contests for each participating community
	if req.IsUmbrella && len(req.ParticipatingWikis) > 0 {
		for _, p := range req.ParticipatingWikis {
			pDbName := strings.TrimSpace(p.DbName)
			if pDbName == "" {
				continue
			}
			pURL := strings.TrimSpace(p.URL)
			if pURL == "" {
				pURL = fmt.Sprintf("https://%s.org", pDbName)
			}
			pLang := strings.TrimSpace(p.Lang)
			if pLang == "" {
				pLang = "en"
			}
			pTZ := strings.TrimSpace(p.Timezone)
			if pTZ == "" {
				pTZ = wikiTZ
			}
			pName := strings.TrimSpace(p.Name)
			if pName == "" {
				pName = fmt.Sprintf("%s (%s)", req.Name, pDbName)
			} else if !strings.Contains(strings.ToLower(pName), strings.ToLower(req.Name)) {
				pName = fmt.Sprintf("%s - %s", req.Name, pName)
			}

			subCode := generateContestCode()
			pMinWords := p.MinWords
			if pMinWords == 0 && req.MinWords > 0 {
				pMinWords = req.MinWords
			}
			pMinBytes := p.MinBytes
			if pMinBytes == 0 && req.MinBytes > 0 {
				pMinBytes = req.MinBytes
			}
			pMinRefs := p.MinRefs
			if pMinRefs == 0 && req.MinRefs > 0 {
				pMinRefs = req.MinRefs
			}
			pMustBeCreator := mustBeCreator
			if p.RuleMustBeCreator {
				pMustBeCreator = 1
			}
			pAddTalk := 0
			pTalkTemplate := strings.TrimSpace(p.TalkTemplateName)
			if pTalkTemplate != "" {
				pAddTalk = 1
			} else if addTalkTemplate == 1 && req.TalkTemplateName != "" {
				pAddTalk = 1
				pTalkTemplate = req.TalkTemplateName
			}

			subRes, subErr := tx.Exec(`
				INSERT INTO contests (
					code, name, description, wiki_dbname, wiki_url, wiki_lang, wiki_tz,
					start_date, end_date, status, is_draft,
					rule_must_be_creator, rule_no_redirect, rule_no_disambig, rule_mainspace_only, rule_created_in_window,
					custom_creation_start_date, custom_creation_end_date,
					min_bytes, min_words, min_refs, max_submissions_per_user, rank_by_words,
					add_talk_template, talk_template_name, is_umbrella, parent_contest_id, created_by_id
				) VALUES (
					?, ?, ?, ?, ?, ?, ?,
					?, ?, ?, ?,
					?, ?, ?, ?, ?,
					?, ?,
					?, ?, ?, ?, ?,
					?, ?, 0, ?, ?
				)
			`,
				subCode, pName, req.Description, pDbName, pURL, pLang, pTZ,
				startDate, endDate, status, isDraft,
				pMustBeCreator, noRedirect, noDisambig, mainspaceOnly, createdInWindow,
				customCreationStart, customCreationEnd,
				pMinBytes, pMinWords, pMinRefs, req.MaxSubmissionsPerUser, rankByWords,
				pAddTalk, pTalkTemplate, contestID, createdByID,
			)
			if subErr != nil {
				log.Printf("[CreateContest] Error inserting sub-contest %s: %v", pDbName, subErr)
				continue
			}
			subID, _ := subRes.LastInsertId()

			// Local juries for this sub-contest - only include explicitly specified juries
			if err := syncContestRoleUsers(tx, "contest_juries", subID, p.Juries, "jury", false); err != nil {
				log.Printf("[CreateContest] Saving juries of edition %s failed: %v", pDbName, err)
				jsonError(w, http.StatusInternalServerError, "Failed to save the community editions' juries")
				return
			}
		}
	}

	if err := tx.Commit(); err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to commit contest transaction")
		return
	}

	jsonResponse(w, http.StatusCreated, map[string]any{
		"message": "Contest created successfully",
		"code":    code,
		"status":  status,
		"contest": map[string]any{
			"id":         contestID,
			"code":       code,
			"name":       req.Name,
			"status":     status,
			"wiki_url":   wikiURL,
			"wiki_tz":    wikiTZ,
			"start_date": startDate,
			"end_date":   endDate,
		},
	})
}

func (h *Handler) ListContests(w http.ResponseWriter, r *http.Request) {
	currentUser := auth.GetUser(r.Context())
	isOwner := h.isPlatformOwner(currentUser)
	var currentUserID int64
	if currentUser != nil {
		currentUserID = currentUser.UserID
	}

	query := `
		SELECT c.id, c.code, c.name, c.description, c.wiki_dbname, c.wiki_url, c.wiki_lang, COALESCE(c.wiki_tz, 'UTC') as wiki_tz, COALESCE(c.onwiki_page_url, '') as onwiki_page_url,
		       c.start_date, c.end_date, c.status, c.is_draft,
		       COALESCE(c.is_umbrella, 0) as is_umbrella,
		       c.parent_contest_id,
		       (SELECT COUNT(*) FROM contests sub WHERE sub.parent_contest_id = c.id AND sub.status != 'deleted') as sub_contest_count,
		       -- Per-contest subqueries that use the contest_id indexes. (A join on
		       -- "contest_id = c.id OR contest_id IN (...)" multiplied by the jury
		       -- rows scanned every article for every contest: 2.1 s on ToolsDB
		       -- for 55k articles, vs 0.16 s like this, same results.) A campaign's
		       -- own articles and its editions' articles are disjoint, so the sum
		       -- equals the old COUNT(DISTINCT).
		       (SELECT COUNT(*) FROM articles a WHERE a.contest_id = c.id)
		         + CASE WHEN c.is_umbrella = 1 THEN (SELECT COUNT(*) FROM articles a JOIN contests s ON s.id = a.contest_id
		                                             WHERE s.parent_contest_id = c.id AND s.status != 'deleted') ELSE 0 END as total_articles,
		       (SELECT COUNT(*) FROM articles a WHERE a.contest_id = c.id AND a.status = 'accepted')
		         + CASE WHEN c.is_umbrella = 1 THEN (SELECT COUNT(*) FROM articles a JOIN contests s ON s.id = a.contest_id
		                                             WHERE s.parent_contest_id = c.id AND s.status != 'deleted' AND a.status = 'accepted') ELSE 0 END as accepted_articles,
		       (SELECT COUNT(*) FROM articles a WHERE a.contest_id = c.id AND a.status = 'pending')
		         + CASE WHEN c.is_umbrella = 1 THEN (SELECT COUNT(*) FROM articles a JOIN contests s ON s.id = a.contest_id
		                                             WHERE s.parent_contest_id = c.id AND s.status != 'deleted' AND a.status = 'pending') ELSE 0 END as pending_articles,
		       (SELECT COUNT(DISTINCT cj.user_id) FROM contest_juries cj WHERE cj.contest_id = c.id) as total_juries,
		       COALESCE((SELECT GROUP_CONCAT(DISTINCT u.wiki_username) FROM contest_juries cj JOIN users u ON u.id = cj.user_id
		                 WHERE cj.contest_id = c.id), '') as jury_names,
		       c.created_by_id,
		       COALESCE(creator.wiki_username, '') as created_by_username,
		       c.min_words, c.min_bytes, c.min_refs, c.max_submissions_per_user,
		       c.rule_must_be_creator, c.rule_created_in_window
		FROM contests c
		LEFT JOIN users creator ON c.created_by_id = creator.id
		WHERE c.is_draft = 0 AND c.parent_contest_id IS NULL AND c.status != 'deleted'
		  AND (c.status NOT IN ('pending_approval', 'rejected') OR (c.created_by_id = ? AND ? > 0) OR ? = 1)
		ORDER BY c.id DESC
	`
	ownerFlag := 0
	if isOwner {
		ownerFlag = 1
	}
	rows, err := h.db.Query(query, currentUserID, currentUserID, ownerFlag)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to fetch contests")
		return
	}
	defer rows.Close()

	var contests []models.Contest
	for rows.Next() {
		var c models.Contest
		var juryNames string
		var isUmbrellaInt int
		err := rows.Scan(
			&c.ID, &c.Code, &c.Name, &c.Description, &c.WikiDbName, &c.WikiURL, &c.WikiLang, &c.WikiTZ, &c.OnwikiPageURL,
			&c.StartDate, &c.EndDate, &c.Status, &c.IsDraft,
			&isUmbrellaInt, &c.ParentContestID, &c.SubContestCount,
			&c.TotalArticles, &c.AcceptedArticles, &c.PendingArticles, &c.TotalJuries, &juryNames,
			&c.CreatedByID, &c.CreatedByUsername,
			&c.MinWords, &c.MinBytes, &c.MinRefs, &c.MaxSubmissionsPerUser,
			&c.RuleMustBeCreator, &c.RuleCreatedInWindow,
		)
		if err != nil {
			jsonError(w, http.StatusInternalServerError, "Failed to parse contest row")
			return
		}
		c.IsUmbrella = isUmbrellaInt == 1
		if juryNames != "" {
			c.Juries = strings.Split(juryNames, ",")
		}
		contests = append(contests, c)
	}

	if contests == nil {
		contests = []models.Contest{}
	}
	jsonResponse(w, http.StatusOK, contests)
}

func (h *Handler) GetContest(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")

	query := `
		SELECT c.id, c.code, c.name, c.description, c.wiki_dbname, c.wiki_url, c.wiki_lang, c.wiki_tz,
		       COALESCE(c.onwiki_page_url, '') as onwiki_page_url,
		       c.start_date, c.end_date, c.status, c.is_draft, c.rule_must_be_creator, c.rule_no_redirect,
		       c.rule_no_disambig, c.rule_mainspace_only, c.rule_created_in_window,
		       c.custom_creation_start_date, c.custom_creation_end_date, c.min_bytes,
		       c.min_words, c.min_refs, c.max_submissions_per_user, c.rank_by_words, c.add_talk_template,
		       c.talk_template_name, COALESCE(c.distribute_jury_queue, 0), COALESCE(c.is_umbrella, 0), c.parent_contest_id, c.created_at,
		       c.created_by_id, COALESCE(creator.wiki_username, '') as created_by_username
		FROM contests c
		LEFT JOIN users creator ON c.created_by_id = creator.id
		WHERE c.code = ?
	`
	var c models.Contest
	var isUmbrellaInt, distributeJuryQueueInt int
	err := h.db.QueryRow(query, code).Scan(
		&c.ID, &c.Code, &c.Name, &c.Description, &c.WikiDbName, &c.WikiURL, &c.WikiLang, &c.WikiTZ,
		&c.OnwikiPageURL,
		&c.StartDate, &c.EndDate, &c.Status, &c.IsDraft, &c.RuleMustBeCreator, &c.RuleNoRedirect,
		&c.RuleNoDisambig, &c.RuleMainspaceOnly, &c.RuleCreatedInWindow,
		&c.CustomCreationStartDate, &c.CustomCreationEndDate, &c.MinBytes,
		&c.MinWords, &c.MinRefs, &c.MaxSubmissionsPerUser, &c.RankByWords, &c.AddTalkTemplate,
		&c.TalkTemplateName, &distributeJuryQueueInt, &isUmbrellaInt, &c.ParentContestID, &c.CreatedAt,
		&c.CreatedByID, &c.CreatedByUsername,
	)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Contest not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Database query error")
		return
	}

	if c.Status == "deleted" {
		currentUser := auth.GetUser(r.Context())
		isAdminOrOwner := h.isPlatformAdminOrOwner(currentUser)
		isCreator := currentUser != nil && c.CreatedByID != nil && *c.CreatedByID == currentUser.UserID
		if !isAdminOrOwner && !isCreator {
			jsonError(w, http.StatusNotFound, "Contest not found")
			return
		}
	}

	c.IsUmbrella = isUmbrellaInt == 1
	c.DistributeJuryQueue = distributeJuryQueueInt == 1

	if c.IsUmbrella {
		// Campaign: aggregate metrics across all sub-contests & load sub-contests
		subRows, err := h.db.Query(`
			SELECT s.id, s.code, s.name, s.wiki_dbname, s.wiki_url, s.wiki_lang, s.wiki_tz,
			       s.start_date, s.end_date, s.status, s.min_words, s.min_bytes,
			       COUNT(DISTINCT a.id) as total_articles,
			       COUNT(DISTINCT CASE WHEN a.status = 'accepted' THEN a.id END) as accepted_articles,
			       COUNT(DISTINCT CASE WHEN a.status = 'pending' THEN a.id END) as pending_articles,
			       COUNT(DISTINCT cj.user_id) as total_juries,
			       COUNT(DISTINCT a.submitter_id) as total_submitters
			FROM contests s
			LEFT JOIN articles a ON s.id = a.contest_id
			LEFT JOIN contest_juries cj ON s.id = cj.contest_id
			WHERE s.parent_contest_id = ? AND s.status != 'deleted'
			GROUP BY s.id
			ORDER BY s.name ASC
		`, c.ID)
		if err == nil {
			defer subRows.Close()
			c.SubContests = []models.SubContestSummary{}
			c.TotalArticles = 0
			c.AcceptedArticles = 0
			c.PendingArticles = 0
			for subRows.Next() {
				var sc models.SubContestSummary
				if sErr := subRows.Scan(
					&sc.ID, &sc.Code, &sc.Name, &sc.WikiDbName, &sc.WikiURL, &sc.WikiLang, &sc.WikiTZ,
					&sc.StartDate, &sc.EndDate, &sc.Status, &sc.MinWords, &sc.MinBytes,
					&sc.TotalArticles, &sc.AcceptedArticles, &sc.PendingArticles,
					&sc.TotalJuries, &sc.TotalSubmitters,
				); sErr == nil {
					c.SubContests = append(c.SubContests, sc)
					c.TotalArticles += sc.TotalArticles
					c.AcceptedArticles += sc.AcceptedArticles
					c.PendingArticles += sc.PendingArticles
				}
			}
			c.SubContestCount = len(c.SubContests)
		}
	} else {
		// Local sub-contest or single contest
		_ = h.db.QueryRow(`
			SELECT COUNT(*), 
			       COUNT(CASE WHEN status = 'accepted' THEN 1 END),
			       COUNT(CASE WHEN status = 'pending' THEN 1 END)
			FROM articles WHERE contest_id = ? AND status != 'validation_failed'
		`, c.ID).Scan(&c.TotalArticles, &c.AcceptedArticles, &c.PendingArticles)

		if currentUser := auth.GetUser(r.Context()); currentUser != nil && currentUser.UserID > 0 {
			_ = h.db.QueryRow(`
				SELECT COUNT(DISTINCT r.article_id)
				FROM reviews r
				JOIN articles a ON a.id = r.article_id
				WHERE r.reviewer_id = ? AND a.contest_id = ? AND a.status != 'validation_failed'
			`, currentUser.UserID, c.ID).Scan(&c.MyReviewedCount)
		}

		if c.ParentContestID != nil {
			// Fetch parent campaign details
			_ = h.db.QueryRow("SELECT code, name FROM contests WHERE id = ?", *c.ParentContestID).Scan(&c.ParentContestCode, &c.ParentContestName)
			// Fetch sibling sub-contests for "Switch Community" menu
			sibRows, err := h.db.Query(`
				SELECT s.id, s.code, s.name, s.wiki_dbname, s.wiki_url, s.wiki_lang, s.wiki_tz, s.status,
				       s.min_words, s.min_bytes, 0, 0, 0, 0, 0
				FROM contests s
				WHERE s.parent_contest_id = ? AND s.id != ? AND s.status != 'deleted'
				ORDER BY s.name ASC
			`, *c.ParentContestID, c.ID)
			if err == nil {
				defer sibRows.Close()
				c.SubContests = []models.SubContestSummary{}
				for sibRows.Next() {
					var sc models.SubContestSummary
					if sErr := sibRows.Scan(
						&sc.ID, &sc.Code, &sc.Name, &sc.WikiDbName, &sc.WikiURL, &sc.WikiLang, &sc.WikiTZ, &sc.Status,
						&sc.MinWords, &sc.MinBytes,
						&sc.TotalArticles, &sc.AcceptedArticles, &sc.PendingArticles,
						&sc.TotalJuries, &sc.TotalSubmitters,
					); sErr == nil {
						c.SubContests = append(c.SubContests, sc)
					}
				}
				c.SubContestCount = len(c.SubContests)
			}
		}
	}

	juryRows, jErr := h.db.Query(`
		SELECT u.wiki_username
		FROM contest_juries cj
		JOIN users u ON cj.user_id = u.id
		WHERE cj.contest_id = ?
		ORDER BY u.wiki_username ASC
	`, c.ID)
	if jErr == nil {
		defer juryRows.Close()
		for juryRows.Next() {
			var uName string
			if err := juryRows.Scan(&uName); err == nil && uName != "" {
				c.Juries = append(c.Juries, uName)
			}
		}
	}
	c.TotalJuries = len(c.Juries)

	orgRows, oErr := h.db.Query(`
		SELECT u.wiki_username
		FROM contest_organizers co
		JOIN users u ON co.user_id = u.id
		WHERE co.contest_id = ?
		ORDER BY u.wiki_username ASC
	`, c.ID)
	if oErr == nil {
		defer orgRows.Close()
		for orgRows.Next() {
			var uName string
			if err := orgRows.Scan(&uName); err == nil && uName != "" {
				c.Organizers = append(c.Organizers, uName)
			}
		}
	}

	if u := auth.GetUser(r.Context()); u != nil && u.UserID > 0 {
		c.ViewerIsOrganizer = h.isUserOrganizer(c.ID, u.UserID, u.Role)
	}
	jsonResponse(w, http.StatusOK, c)
}

func (h *Handler) UpdateContest(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")

	var contestID int64
	var currentCreatedByID sql.NullInt64
	var currentDbName, currentURL, currentLang, currentTZ string
	var currentIsUmbrella int
	var currentStart, currentEnd time.Time
	err := h.db.QueryRow(`
		SELECT id, created_by_id, wiki_dbname, wiki_url, wiki_lang, wiki_tz, COALESCE(is_umbrella, 0), start_date, end_date 
		FROM contests WHERE code = ?
	`, code).Scan(&contestID, &currentCreatedByID, &currentDbName, &currentURL, &currentLang, &currentTZ, &currentIsUmbrella, &currentStart, &currentEnd)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Contest not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Database query error")
		return
	}

	// Enforce authentication & organizer authorization
	currentUser := auth.GetUser(r.Context())
	if currentUser == nil {
		jsonError(w, http.StatusUnauthorized, "Authentication required to update contest settings")
		return
	}
	if !h.isUserOrganizer(contestID, currentUser.UserID, currentUser.Role) {
		jsonError(w, http.StatusForbidden, "Only contest organizers or platform administrators can modify settings")
		return
	}

	var req models.UpdateContestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request JSON payload")
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		jsonError(w, http.StatusBadRequest, "Contest name cannot be empty")
		return
	}

	tz := strings.TrimSpace(req.WikiTZ)
	if tz == "" {
		tz = currentTZ
	}

	startDate := parseFlexibleDate(req.StartDate, tz, currentStart)
	endDate := parseFlexibleDate(req.EndDate, tz, currentEnd)
	if endDate.Before(startDate) {
		jsonError(w, http.StatusBadRequest, "End date cannot be earlier than start date")
		return
	}

	status := strings.ToLower(strings.TrimSpace(req.Status))
	// Approval is decided only by ApproveContest/RejectContest: saving the
	// settings of a contest that is awaiting approval (or was rejected) keeps
	// that status, even for an admin, and an unknown status keeps the current
	// one. Both used to be coerced to "active".
	var currentStatus string
	if err := h.db.QueryRow("SELECT status FROM contests WHERE id = ?", contestID).Scan(&currentStatus); err != nil {
		jsonError(w, http.StatusInternalServerError, "Database query error")
		return
	}
	if currentStatus == "deleted" {
		// Saving settings must never undo a soft delete; only restore does.
		jsonError(w, http.StatusConflict, "This contest is deleted. Restore it before changing its settings.")
		return
	}
	if currentStatus == "pending_approval" || currentStatus == "rejected" ||
		(status != "active" && status != "ended" && status != "draft") {
		status = currentStatus
	}
	if h.rejectUnknownWikiUsers(w, append(append([]string{}, req.Juries...), req.Organizers...)) {
		return
	}

	tx, err := h.db.Begin()
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Transaction failed")
		return
	}
	defer tx.Rollback()

	mustBeCreator := 0
	if req.RuleMustBeCreator {
		mustBeCreator = 1
	}
	noRedirect := 0
	if req.RuleNoRedirect {
		noRedirect = 1
	}
	noDisambig := 0
	if req.RuleNoDisambig {
		noDisambig = 1
	}
	mainspaceOnly := 0
	if req.RuleMainspaceOnly {
		mainspaceOnly = 1
	}
	createdInWindow := 0
	if req.RuleCreatedInWindow {
		createdInWindow = 1
	}
	rankByWords := 0
	if req.RankByWords {
		rankByWords = 1
	}
	addTalkTemplate := 0
	if req.AddTalkTemplate {
		addTalkTemplate = 1
	}
	distributeJuryQueue := 0
	if req.DistributeJuryQueue {
		distributeJuryQueue = 1
	}

	isDraft := 0
	if status == "draft" {
		isDraft = 1
	}

	wikiDbName := strings.TrimSpace(req.WikiDbName)
	if wikiDbName == "" {
		wikiDbName = currentDbName
	}
	wikiURL := strings.TrimSpace(req.WikiURL)
	if wikiURL == "" && req.WikiDbName == "" {
		wikiURL = currentURL
	}
	if msg := invalidWikiSettings(wikiURL, req.TalkTemplateName); msg != "" {
		jsonError(w, http.StatusBadRequest, msg)
		return
	}
	wikiLang := strings.TrimSpace(req.WikiLang)
	if wikiLang == "" {
		wikiLang = currentLang
	}

	isUmbrellaBool := currentIsUmbrella == 1
	if req.IsUmbrella != nil {
		isUmbrellaBool = *req.IsUmbrella
	}
	isUmbrellaInt := 0
	if isUmbrellaBool {
		isUmbrellaInt = 1
	}

	var customCreationStart, customCreationEnd *time.Time
	if !isUmbrellaBool && !req.RuleCreatedInWindow {
		if strings.TrimSpace(req.CustomCreationStartDate) != "" {
			parsed := parseFlexibleDate(req.CustomCreationStartDate, tz, startDate)
			customCreationStart = &parsed
		}
		if strings.TrimSpace(req.CustomCreationEndDate) != "" {
			parsed := parseFlexibleDate(req.CustomCreationEndDate, tz, endDate)
			customCreationEnd = &parsed
		}
	}

	_, err = tx.Exec(`
		UPDATE contests SET
			name = ?,
			description = ?,
			wiki_dbname = ?,
			wiki_url = ?,
			wiki_lang = ?,
			is_umbrella = ?,
			start_date = ?,
			end_date = ?,
			status = ?,
			is_draft = ?,
			wiki_tz = ?,
			onwiki_page_url = ?,
			rule_must_be_creator = ?,
			rule_no_redirect = ?,
			rule_no_disambig = ?,
			rule_mainspace_only = ?,
			rule_created_in_window = ?,
			custom_creation_start_date = ?,
			custom_creation_end_date = ?,
			min_bytes = ?,
			min_words = ?,
			min_refs = ?,
			max_submissions_per_user = ?,
			rank_by_words = ?,
			add_talk_template = ?,
			talk_template_name = ?,
			distribute_jury_queue = ?
		WHERE id = ?
	`,
		req.Name, strings.TrimSpace(req.Description), wikiDbName, wikiURL, wikiLang, isUmbrellaInt,
		startDate, endDate, status, isDraft, tz, strings.TrimSpace(req.OnwikiPageURL),
		mustBeCreator, noRedirect, noDisambig, mainspaceOnly, createdInWindow,
		customCreationStart, customCreationEnd,
		req.MinBytes, req.MinWords, req.MinRefs, req.MaxSubmissionsPerUser, rankByWords,
		addTalkTemplate, strings.TrimSpace(req.TalkTemplateName), distributeJuryQueue,
		contestID,
	)
	if err != nil {
		log.Printf("[UpdateContest] Update error: %v", err)
		jsonError(w, http.StatusInternalServerError, "Failed to update contest")
		return
	}

	// Sync child competitions when mode is umbrella or switched back to standard
	if isUmbrellaBool {
		if req.ExistingContestCodes != nil {
			// Soft-deleted editions are not in the settings list; keep them
			// linked so a restore brings them back into the campaign.
			_, _ = tx.Exec("UPDATE contests SET parent_contest_id = NULL WHERE parent_contest_id = ? AND status != 'deleted'", contestID)
			seenCodes := make(map[string]bool)
			for _, rawCode := range req.ExistingContestCodes {
				cCode := strings.TrimSpace(rawCode)
				if cCode == "" || cCode == code || seenCodes[cCode] {
					continue
				}
				seenCodes[cCode] = true
				targetID, ok := h.canLinkToCampaign(currentUser, "code = ?", cCode, contestID)
				if !ok {
					continue
				}
				_, _ = tx.Exec(
					"UPDATE contests SET parent_contest_id = ? WHERE id = ? AND is_umbrella = 0 AND id != ? AND status != 'deleted'",
					contestID, targetID, contestID,
				)
			}
		}
	} else if currentIsUmbrella == 1 {
		_, _ = tx.Exec("UPDATE contests SET parent_contest_id = NULL WHERE parent_contest_id = ?", contestID)
	}

	// Update juries if specified
	var roleErr error
	if req.Juries != nil {
		roleErr = syncContestRoleUsers(tx, "contest_juries", contestID, req.Juries, "jury", true)
	}
	// Update organizers if specified (organizers are not automatically added to contest_juries)
	if req.Organizers != nil && roleErr == nil {
		roleErr = syncContestRoleUsers(tx, "contest_organizers", contestID, req.Organizers, "participant", true)
	}
	if roleErr != nil {
		log.Printf("[UpdateContest] Saving juries/organizers of %s failed: %v", code, roleErr)
		jsonError(w, http.StatusInternalServerError, "Failed to save the contest's juries and organizers; nothing was changed")
		return
	}

	if err := tx.Commit(); err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to commit changes")
		return
	}

	jsonResponse(w, http.StatusOK, map[string]any{
		"message": "Contest configuration updated successfully",
		"code":    code,
		"name":    req.Name,
		"status":  status,
	})
}

func (h *Handler) CreateSubContest(w http.ResponseWriter, r *http.Request) {
	currentUser := auth.GetUser(r.Context())
	if currentUser == nil {
		jsonError(w, http.StatusUnauthorized, "Authentication required to add community sub-contests")
		return
	}
	if !h.isPlatformAdminOrOwner(currentUser) {
		jsonError(w, http.StatusForbidden, "Access denied: Only platform administrators or owners can add community sub-contests")
		return
	}

	parentCode := chi.URLParam(r, "code")
	var parentID int64
	var parentName, parentTZ string
	var parentStart, parentEnd time.Time
	var isUmbrella int
	var parentStatus string
	err := h.db.QueryRow(`
		SELECT id, name, wiki_tz, start_date, end_date, is_umbrella, status
		FROM contests WHERE code = ?
	`, parentCode).Scan(&parentID, &parentName, &parentTZ, &parentStart, &parentEnd, &isUmbrella, &parentStatus)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Parent campaign not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Database error")
		return
	}
	if isUmbrella != 1 {
		jsonError(w, http.StatusBadRequest, "Contest is not a multi-community campaign")
		return
	}

	var req models.CreateSubContestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request JSON payload")
		return
	}

	wikiDbName := strings.TrimSpace(req.WikiDbName)
	if wikiDbName == "" {
		jsonError(w, http.StatusBadRequest, "Wiki database name is required")
		return
	}
	wikiURL := strings.TrimSpace(req.WikiURL)
	if wikiURL == "" {
		wikiURL = fmt.Sprintf("https://%s.org", wikiDbName)
	}
	if msg := invalidWikiSettings(wikiURL, req.TalkTemplateName); msg != "" {
		jsonError(w, http.StatusBadRequest, msg)
		return
	}
	wikiLang := strings.TrimSpace(req.WikiLang)
	if wikiLang == "" {
		wikiLang = "en"
	}
	wikiTZ := strings.TrimSpace(req.WikiTZ)
	if wikiTZ == "" {
		wikiTZ = parentTZ
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = fmt.Sprintf("%s (%s)", parentName, wikiDbName)
	} else if !strings.Contains(strings.ToLower(name), strings.ToLower(parentName)) {
		name = fmt.Sprintf("%s - %s", parentName, name)
	}

	subCode := generateContestCode()
	mustBeCreator := 0
	if req.RuleMustBeCreator {
		mustBeCreator = 1
	}
	addTalkTemplate := 0
	talkTemplate := strings.TrimSpace(req.TalkTemplateName)
	if talkTemplate != "" {
		addTalkTemplate = 1
	}

	var createdByID *int64
	if currentUser != nil && currentUser.UserID > 0 {
		createdByID = &currentUser.UserID
	}

	// An edition of a campaign that awaits approval awaits it too
	// (ApproveContest cascades to the editions).
	subStatus := "active"
	if parentStatus == "pending_approval" {
		subStatus = "pending_approval"
	}
	if h.rejectUnknownWikiUsers(w, req.Juries) {
		return
	}

	tx, err := h.db.Begin()
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to begin transaction")
		return
	}
	defer tx.Rollback()

	res, err := tx.Exec(`
		INSERT INTO contests (
			code, name, description, wiki_dbname, wiki_url, wiki_lang, wiki_tz,
			start_date, end_date, status, is_draft,
			rule_must_be_creator, rule_no_redirect, rule_no_disambig, rule_mainspace_only, rule_created_in_window,
			min_bytes, min_words, min_refs, max_submissions_per_user, rank_by_words,
			add_talk_template, talk_template_name, is_umbrella, parent_contest_id, created_by_id
		) VALUES (
			?, ?, '', ?, ?, ?, ?,
			?, ?, ?, 0,
			?, 1, 1, 1, 1,
			?, ?, ?, 0, 0,
			?, ?, 0, ?, ?
		)
	`,
		subCode, name, wikiDbName, wikiURL, wikiLang, wikiTZ,
		parentStart, parentEnd, subStatus,
		mustBeCreator,
		req.MinBytes, req.MinWords, req.MinRefs,
		addTalkTemplate, talkTemplate, parentID, createdByID,
	)
	if err != nil {
		log.Printf("[CreateSubContest] Insert error: %v", err)
		jsonError(w, http.StatusInternalServerError, "Failed to create sub-contest")
		return
	}
	subID, _ := res.LastInsertId()

	if err := syncContestRoleUsers(tx, "contest_juries", subID, req.Juries, "jury", false); err != nil {
		log.Printf("[CreateSubContest] Saving juries failed: %v", err)
		jsonError(w, http.StatusInternalServerError, "Failed to save the edition's juries")
		return
	}

	if err := tx.Commit(); err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to commit transaction")
		return
	}

	jsonResponse(w, http.StatusCreated, map[string]any{
		"message": "Sub-contest created successfully",
		"code":    subCode,
		"id":      subID,
		"name":    name,
	})
}

func (h *Handler) GetAvailableContests(w http.ResponseWriter, r *http.Request) {
	currentUser := auth.GetUser(r.Context())
	if currentUser == nil {
		jsonError(w, http.StatusUnauthorized, "Authentication required to search campaigns")
		return
	}
	if !h.isPlatformAdminOrOwner(currentUser) {
		jsonError(w, http.StatusForbidden, "Access denied: Only platform administrators or owners can view campaigns for linking")
		return
	}

	parentCode := chi.URLParam(r, "code")
	var parentID int64
	var isUmbrella int
	err := h.db.QueryRow("SELECT id, is_umbrella FROM contests WHERE code = ?", parentCode).Scan(&parentID, &isUmbrella)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Parent campaign not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Database error")
		return
	}
	if isUmbrella != 1 {
		jsonError(w, http.StatusBadRequest, "Contest is not a multi-community campaign")
		return
	}

	search := strings.TrimSpace(r.URL.Query().Get("q"))
	var query string
	var args []any

	if search != "" {
		likePattern := "%" + search + "%"
		query = `
			SELECT c.id, c.code, c.name, c.wiki_dbname, c.wiki_url, c.wiki_lang, c.start_date, c.end_date, c.status,
			       COUNT(a.id) as total_articles
			FROM contests c
			LEFT JOIN articles a ON a.contest_id = c.id
			WHERE c.is_umbrella = 0
			  AND (c.parent_contest_id IS NULL OR c.parent_contest_id = 0)
			  AND c.status = 'active'
			  AND c.is_draft = 0
			  AND c.id != ?
			  AND (LOWER(c.name) LIKE LOWER(?) OR LOWER(c.code) LIKE LOWER(?) OR LOWER(c.wiki_dbname) LIKE LOWER(?))
			GROUP BY c.id
			ORDER BY c.id DESC LIMIT 30
		`
		args = []any{parentID, likePattern, likePattern, likePattern}
	} else {
		query = `
			SELECT c.id, c.code, c.name, c.wiki_dbname, c.wiki_url, c.wiki_lang, c.start_date, c.end_date, c.status,
			       COUNT(a.id) as total_articles
			FROM contests c
			LEFT JOIN articles a ON a.contest_id = c.id
			WHERE c.is_umbrella = 0
			  AND (c.parent_contest_id IS NULL OR c.parent_contest_id = 0)
			  AND c.status = 'active'
			  AND c.is_draft = 0
			  AND c.id != ?
			GROUP BY c.id
			ORDER BY c.id DESC LIMIT 30
		`
		args = []any{parentID}
	}

	rows, err := h.db.Query(query, args...)
	if err != nil {
		log.Printf("[GetAvailableContests] Query error: %v", err)
		jsonError(w, http.StatusInternalServerError, "Failed to query available contests")
		return
	}
	defer rows.Close()

	list := make([]models.AvailableContestSummary, 0)
	for rows.Next() {
		var item models.AvailableContestSummary
		var start, end time.Time
		if err := rows.Scan(
			&item.ID, &item.Code, &item.Name, &item.WikiDbName, &item.WikiURL, &item.WikiLang,
			&start, &end, &item.Status, &item.TotalArticles,
		); err != nil {
			continue
		}
		item.StartDate = start.Format(time.RFC3339)
		item.EndDate = end.Format(time.RFC3339)
		list = append(list, item)
	}

	jsonResponse(w, http.StatusOK, list)
}

func (h *Handler) ListGlobalAvailableContests(w http.ResponseWriter, r *http.Request) {
	search := strings.TrimSpace(r.URL.Query().Get("q"))
	wikiFilter := strings.TrimSpace(r.URL.Query().Get("wiki"))
	var query string
	var args []any

	baseWhere := `
		WHERE c.is_umbrella = 0
		  AND (c.parent_contest_id IS NULL OR c.parent_contest_id = 0)
		  AND c.status = 'active'
		  AND c.is_draft = 0
	`

	if wikiFilter != "" && wikiFilter != "all" {
		baseWhere += " AND c.wiki_dbname = ? "
		args = append(args, wikiFilter)
	}

	if search != "" {
		likePattern := "%" + search + "%"
		baseWhere += " AND (LOWER(c.name) LIKE LOWER(?) OR LOWER(c.code) LIKE LOWER(?) OR LOWER(c.wiki_dbname) LIKE LOWER(?)) "
		args = append(args, likePattern, likePattern, likePattern)
	}

	query = `
		SELECT c.id, c.code, c.name, c.wiki_dbname, c.wiki_url, c.wiki_lang, c.start_date, c.end_date, c.status,
		       COUNT(a.id) as total_articles
		FROM contests c
		LEFT JOIN articles a ON a.contest_id = c.id
	` + baseWhere + `
		GROUP BY c.id
		ORDER BY c.id DESC LIMIT 100
	`

	rows, err := h.db.Query(query, args...)
	if err != nil {
		log.Printf("[ListGlobalAvailableContests] Query error: %v", err)
		jsonError(w, http.StatusInternalServerError, "Failed to query available contests")
		return
	}
	defer rows.Close()

	list := make([]models.AvailableContestSummary, 0)
	for rows.Next() {
		var item models.AvailableContestSummary
		var start, end time.Time
		if err := rows.Scan(
			&item.ID, &item.Code, &item.Name, &item.WikiDbName, &item.WikiURL, &item.WikiLang,
			&start, &end, &item.Status, &item.TotalArticles,
		); err != nil {
			continue
		}
		item.StartDate = start.Format(time.RFC3339)
		item.EndDate = end.Format(time.RFC3339)
		list = append(list, item)
	}

	jsonResponse(w, http.StatusOK, list)
}

func (h *Handler) AttachContest(w http.ResponseWriter, r *http.Request) {
	currentUser := auth.GetUser(r.Context())
	if currentUser == nil {
		jsonError(w, http.StatusUnauthorized, "Authentication required to attach community editions")
		return
	}
	if !h.isPlatformAdminOrOwner(currentUser) {
		jsonError(w, http.StatusForbidden, "Access denied: Only platform administrators or owners can link community editions")
		return
	}

	parentCode := chi.URLParam(r, "code")
	var parentID int64
	var parentName string
	var isUmbrella int
	err := h.db.QueryRow("SELECT id, name, is_umbrella FROM contests WHERE code = ?", parentCode).Scan(&parentID, &parentName, &isUmbrella)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Parent campaign not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Database error")
		return
	}
	if isUmbrella != 1 {
		jsonError(w, http.StatusBadRequest, "Target contest is not a multi-community campaign")
		return
	}

	var req models.AttachContestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request JSON payload")
		return
	}

	var targetID int64
	var targetCode, targetName, targetWiki string
	var targetIsUmbrella int
	var currentParentID sql.NullInt64

	if req.ContestID > 0 {
		err = h.db.QueryRow(`
			SELECT id, code, name, wiki_dbname, is_umbrella, parent_contest_id 
			FROM contests WHERE id = ?
		`, req.ContestID).Scan(&targetID, &targetCode, &targetName, &targetWiki, &targetIsUmbrella, &currentParentID)
	} else if req.ContestCode != "" {
		err = h.db.QueryRow(`
			SELECT id, code, name, wiki_dbname, is_umbrella, parent_contest_id 
			FROM contests WHERE code = ?
		`, strings.TrimSpace(req.ContestCode)).Scan(&targetID, &targetCode, &targetName, &targetWiki, &targetIsUmbrella, &currentParentID)
	} else {
		jsonError(w, http.StatusBadRequest, "contest_id or contest_code is required")
		return
	}

	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Contest to attach not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Database error")
		return
	}

	if targetID == parentID {
		jsonError(w, http.StatusBadRequest, "Cannot attach a campaign to itself")
		return
	}
	if targetIsUmbrella == 1 {
		jsonError(w, http.StatusBadRequest, "Cannot attach another multi-community campaign")
		return
	}
	if currentParentID.Valid && currentParentID.Int64 == parentID {
		jsonError(w, http.StatusBadRequest, "Contest is already attached to this campaign")
		return
	}

	_, err = h.db.Exec("UPDATE contests SET parent_contest_id = ? WHERE id = ?", parentID, targetID)
	if err != nil {
		log.Printf("[AttachContest] Update error: %v", err)
		jsonError(w, http.StatusInternalServerError, "Failed to attach contest")
		return
	}

	jsonResponse(w, http.StatusOK, map[string]any{
		"message": "Contest successfully attached as community edition",
		"id": targetID,
		"code": targetCode,
		"name": targetName,
		"wiki_dbname": targetWiki,
		"parent_contest_id": parentID,
		"parent_contest_name": parentName,
	})
}

func (h *Handler) DetachContest(w http.ResponseWriter, r *http.Request) {
	currentUser := auth.GetUser(r.Context())
	if currentUser == nil {
		jsonError(w, http.StatusUnauthorized, "Authentication required to unlink community editions")
		return
	}
	if !h.isPlatformAdminOrOwner(currentUser) {
		jsonError(w, http.StatusForbidden, "Access denied: Only platform administrators or owners can unlink community editions")
		return
	}

	parentCode := chi.URLParam(r, "code")
	var parentID int64
	var isUmbrella int
	err := h.db.QueryRow("SELECT id, is_umbrella FROM contests WHERE code = ?", parentCode).Scan(&parentID, &isUmbrella)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Parent campaign not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Database error")
		return
	}

	var req models.DetachContestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request JSON payload")
		return
	}

	var targetID int64
	if req.ContestID > 0 {
		targetID = req.ContestID
	} else if req.ContestCode != "" {
		_ = h.db.QueryRow("SELECT id FROM contests WHERE code = ?", strings.TrimSpace(req.ContestCode)).Scan(&targetID)
	}

	if targetID == 0 {
		jsonError(w, http.StatusBadRequest, "Valid contest_id or contest_code required")
		return
	}

	res, err := h.db.Exec("UPDATE contests SET parent_contest_id = NULL WHERE id = ? AND parent_contest_id = ?", targetID, parentID)
	if err != nil {
		log.Printf("[DetachContest] Update error: %v", err)
		jsonError(w, http.StatusInternalServerError, "Failed to detach contest")
		return
	}
	rowsAffected, _ := res.RowsAffected()
	if rowsAffected == 0 {
		jsonError(w, http.StatusNotFound, "Contest was not attached to this campaign")
		return
	}

	jsonResponse(w, http.StatusOK, map[string]any{
		"message": "Contest successfully detached from campaign",
		"id": targetID,
	})
}

func (h *Handler) GetContestArticles(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")

	var contestID int64
	err := h.db.QueryRow("SELECT id FROM contests WHERE code = ?", code).Scan(&contestID)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Contest not found")
		return
	}

	var beforeID int64
	if b := r.URL.Query().Get("before_id"); b != "" {
		beforeID, _ = strconv.ParseInt(b, 10, 64)
	}

	limit := 50
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsedLimit, err := strconv.Atoi(l); err == nil && parsedLimit > 0 && parsedLimit <= 2000 {
			limit = parsedLimit
		}
	}

	status := r.URL.Query().Get("status")
	var assignedToID int64
	if a := r.URL.Query().Get("assigned_to_id"); a != "" {
		assignedToID, _ = strconv.ParseInt(a, 10, 64)
	}
	assignedToUsername := strings.TrimSpace(r.URL.Query().Get("assigned_to"))
	submitter := strings.TrimSpace(r.URL.Query().Get("submitter"))
	searchQ := strings.TrimSpace(r.URL.Query().Get("q"))

	res, err := h.db.GetArticlesKeysetWithJudge(contestID, beforeID, status, assignedToID, assignedToUsername, submitter, limit, searchQ)
	if err != nil {
		log.Printf("[GetContestArticles] Error querying articles for contest %d (%s): %v", contestID, code, err)
		jsonError(w, http.StatusInternalServerError, "Failed to query articles")
		return
	}

	jsonResponse(w, http.StatusOK, res)
}

func (h *Handler) GetContestArticleCursors(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")

	var contestID int64
	err := h.db.QueryRow("SELECT id FROM contests WHERE code = ?", code).Scan(&contestID)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Contest not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Database query error")
		return
	}

	var beforeID int64
	if b := r.URL.Query().Get("before_id"); b != "" {
		beforeID, _ = strconv.ParseInt(b, 10, 64)
	}

	limit := 500
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsedLimit, err := strconv.Atoi(l); err == nil && parsedLimit > 0 && parsedLimit <= 2000 {
			limit = parsedLimit
		}
	}

	status := r.URL.Query().Get("status")
	cursors, err := h.db.GetArticleCursors(contestID, beforeID, status, limit)
	if err != nil {
		log.Printf("[GetContestArticleCursors] Error querying cursors for contest %d (%s): %v", contestID, code, err)
		jsonError(w, http.StatusInternalServerError, "Failed to query article cursors")
		return
	}
	if cursors == nil {
		cursors = []int64{}
	}

	jsonResponse(w, http.StatusOK, map[string]any{"cursors": cursors})
}

func (h *Handler) GetUserCreatedArticles(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	username := strings.TrimSpace(r.URL.Query().Get("username"))
	if username == "" {
		if currentUser := auth.GetUser(r.Context()); currentUser != nil {
			username = currentUser.WikiUsername
		}
	}
	if username == "" {
		jsonError(w, http.StatusBadRequest, "Username is required")
		return
	}

	var contest models.Contest
	var customStart, customEnd sql.NullTime
	var createdInWindowInt int
	err := h.db.QueryRow(`
		SELECT id, wiki_url, start_date, end_date, COALESCE(rule_created_in_window, 1), custom_creation_start_date, custom_creation_end_date
		FROM contests WHERE code = ?
	`, code).Scan(&contest.ID, &contest.WikiURL, &contest.StartDate, &contest.EndDate, &createdInWindowInt, &customStart, &customEnd)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Contest not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Database query error")
		return
	}

	startTS := contest.StartDate.Format(time.RFC3339)
	endTS := contest.EndDate.Format(time.RFC3339)
	if createdInWindowInt == 0 && customStart.Valid && customEnd.Valid {
		startTS = customStart.Time.Format(time.RFC3339)
		endTS = customEnd.Time.Format(time.RFC3339)
	}

	creations, err := mwclient.FetchUserCreatedArticles(contest.WikiURL, username, startTS, endTS)
	if err != nil {
		log.Printf("[UserCreatedArticles] Error fetching creations for %s: %v", username, err)
		creations = []mwclient.UserCreation{}
	}

	var cleanCreations []mwclient.UserCreation
	for _, c := range creations {
		if !mwclient.IsDisambigTitle(c.Title) {
			cleanCreations = append(cleanCreations, c)
		}
	}
	if cleanCreations == nil {
		cleanCreations = []mwclient.UserCreation{}
	}

	rows, err := h.db.Query(`
		SELECT a.title FROM articles a
		JOIN users u ON a.submitter_id = u.id
		WHERE a.contest_id = ? AND u.wiki_username = ? AND a.status != 'validation_failed'
	`, contest.ID, username)
	alreadySubmitted := make([]string, 0)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var t string
			if err := rows.Scan(&t); err == nil {
				alreadySubmitted = append(alreadySubmitted, t)
			}
		}
	}

	jsonResponse(w, http.StatusOK, map[string]any{
		"username":          username,
		"articles":          cleanCreations,
		"already_submitted": alreadySubmitted,
	})
}

// -------------------------------------------------------------
// Real MediaWiki Article Submission & Verification
// -------------------------------------------------------------

type BulkSubmitRequest struct {
	Titles   []string `json:"titles"`
	Username string   `json:"username"`
}

// normalizeWikiUsername returns the canonical form of a MediaWiki user
// name: spaces instead of underscores, first letter upper-cased. Without
// it, "otheruser" typed in the on-behalf box became a second user row.
func normalizeWikiUsername(name string) string {
	name = strings.Join(strings.Fields(strings.ReplaceAll(name, "_", " ")), " ")
	for i, r := range name {
		return string(unicode.ToUpper(r)) + name[i+utf8.RuneLen(r):]
	}
	return name
}

// lookupCentralIDs is mwclient.CentralIDs; tests replace it.
var lookupCentralIDs = mwclient.CentralIDs

// unknownWikiUsers returns the typed names that have no Feather user yet and
// no Wikimedia account: a typo ("Duhita Ragini Kalitaঞ", 2 Dec 2026) used to
// become an empty user, and as a jury or organizer gave the role to nobody.
// Names already in Feather are not looked up. Call it before a transaction
// opens: it asks Meta.
func (h *Handler) unknownWikiUsers(names []string) []string {
	var check []string
	seen := map[string]bool{}
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		var id int64
		if h.db.QueryRow("SELECT id FROM users WHERE LOWER(wiki_username) = LOWER(?)", n).Scan(&id) == sql.ErrNoRows {
			check = append(check, n)
		}
	}
	var unknown []string
	for start := 0; start < len(check); start += 50 {
		batch := check[start:min(start+50, len(check))]
		ids, err := lookupCentralIDs(batch)
		if err != nil {
			// ponytail: fail open, so a Meta outage never blocks organizers; a typo then slips through as before.
			log.Printf("[Users] account lookup failed, names not checked: %v", err)
			return unknown
		}
		for _, n := range batch {
			if _, ok := ids[normalizeWikiUsername(n)]; !ok {
				unknown = append(unknown, n)
			}
		}
	}
	return unknown
}

// rejectUnknownWikiUsers answers 400 naming the first unknown account.
func (h *Handler) rejectUnknownWikiUsers(w http.ResponseWriter, names []string) bool {
	if unknown := h.unknownWikiUsers(names); len(unknown) > 0 {
		jsonError(w, http.StatusBadRequest, fmt.Sprintf("No Wikimedia account is named %q. Check the spelling.", unknown[0]))
		return true
	}
	return false
}

// execer is satisfied by *sql.DB, *sql.Tx and *database.DB.
type execer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

// upsertReview records reviewerID's decision on articleID, replacing an
// earlier one. Written as UPDATE-then-INSERT so the same SQL runs on SQLite
// and MariaDB (instead of SQLite's ON CONFLICT ... DO UPDATE). On MariaDB
// the DSN sets clientFoundRows, so RowsAffected counts matched rows.
func upsertReview(ex execer, articleID, reviewerID any, status, comment string) error {
	res, err := ex.Exec(`
		UPDATE reviews SET status = ?, comment = ?, timestamp = CURRENT_TIMESTAMP
		WHERE article_id = ? AND reviewer_id = ?
	`, status, comment, articleID, reviewerID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	_, err = ex.Exec(`
		INSERT INTO reviews (article_id, reviewer_id, status, comment, timestamp)
		VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)
	`, articleID, reviewerID, status, comment)
	if isDuplicateKey(err) {
		// A concurrent request (double click) inserted it first: update instead.
		_, err = ex.Exec(`UPDATE reviews SET status = ?, comment = ?, timestamp = CURRENT_TIMESTAMP
			WHERE article_id = ? AND reviewer_id = ?`, status, comment, articleID, reviewerID)
	}
	return err
}

// isDuplicateKey reports a unique-key violation on SQLite or MariaDB.
func isDuplicateKey(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") || strings.Contains(msg, "Error 1062") || strings.Contains(msg, "Duplicate entry")
}

// canonicalTitle is the page title as MediaWiki normalized it, or the
// submitted title when the page info has none.
func canonicalTitle(pageInfo *mwclient.PageInfo, submitted string) string {
	if pageInfo != nil && strings.TrimSpace(pageInfo.Title) != "" {
		return pageInfo.Title
	}
	return submitted
}

func (h *Handler) SubmitArticles(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")

	var contest models.Contest
	var distributeJuryQueueInt int
	var ruleNoDisambigInt int
	err := h.db.QueryRow(`
		SELECT id, name, status, wiki_url, min_bytes, min_words, min_refs, max_submissions_per_user,
		       rule_must_be_creator, rule_no_redirect, COALESCE(rule_no_disambig, 1), rule_created_in_window,
		       custom_creation_start_date, custom_creation_end_date, start_date, end_date,
		       COALESCE(distribute_jury_queue, 0),
		       COALESCE(add_talk_template, 0), COALESCE(talk_template_name, ''),
		       COALESCE(is_umbrella, 0)
		FROM contests WHERE code = ?
	`, code).Scan(
		&contest.ID, &contest.Name, &contest.Status, &contest.WikiURL, &contest.MinBytes,
		&contest.MinWords, &contest.MinRefs, &contest.MaxSubmissionsPerUser,
		&contest.RuleMustBeCreator, &contest.RuleNoRedirect, &ruleNoDisambigInt, &contest.RuleCreatedInWindow,
		&contest.CustomCreationStartDate, &contest.CustomCreationEndDate,
		&contest.StartDate, &contest.EndDate, &distributeJuryQueueInt,
		// These two were missing from the query, so AddTalkTemplate was
		// always false here and no submission ever queued a talk page
		// edit: only the organizer's "enqueue missing" button did.
		&contest.AddTalkTemplate, &contest.TalkTemplateName,
		&contest.IsUmbrella,
	)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Contest not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Database query error")
		return
	}
	contest.DistributeJuryQueue = distributeJuryQueueInt == 1
	contest.RuleNoDisambig = ruleNoDisambigInt == 1

	if contest.Status == "pending_approval" {
		jsonError(w, http.StatusForbidden, "Contest is currently pending administrator approval")
		return
	}
	if contest.Status == "rejected" {
		jsonError(w, http.StatusForbidden, "Contest has been rejected by administrator")
		return
	}

	var req BulkSubmitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if len(req.Titles) == 0 {
		jsonError(w, http.StatusBadRequest, "No article titles provided")
		return
	}

	// Submissions require a logged-in Wikimedia user. Previously an
	// unauthenticated request fell through to the username in the body,
	// so anyone could submit articles as anyone.
	currentUser := auth.GetUser(r.Context())
	if currentUser == nil {
		jsonError(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	// Submitting on behalf of another user is an organizer-only action
	// (contest organizers, plus platform owner/admin). It used to be
	// allowed for any user whose global role was "jury" in any contest,
	// and silently re-attributed the articles to the caller for
	// everyone else.
	submitter := currentUser.WikiUsername
	if target := strings.TrimSpace(req.Username); target != "" && !strings.EqualFold(target, currentUser.WikiUsername) {
		if !h.isUserOrganizer(contest.ID, currentUser.UserID, currentUser.Role) {
			jsonError(w, http.StatusForbidden, "Only contest organizers can submit articles on behalf of another user")
			return
		}
		submitter = normalizeWikiUsername(target)
	}

	// The submit page hides the form outside the contest window, but the
	// API accepted submissions to deleted and finished contests. Organizers
	// may still add entries (e.g. to fix a missed submission).
	if contest.Status == "deleted" {
		jsonError(w, http.StatusNotFound, "Contest not found")
		return
	}
	// A campaign has no wiki of its own: entries belong to an edition.
	if contest.IsUmbrella {
		jsonError(w, http.StatusBadRequest, "This is a multi-community campaign. Submit articles to one of its community editions instead.")
		return
	}
	if now := time.Now(); (now.Before(contest.StartDate) || now.After(contest.EndDate)) &&
		!h.isUserOrganizer(contest.ID, currentUser.UserID, currentUser.Role) {
		jsonError(w, http.StatusForbidden, "This contest is not accepting submissions right now")
		return
	}

	var submitterID int64
	var currentRole string
	_ = h.db.QueryRow("SELECT id, role FROM users WHERE wiki_username = ?", submitter).Scan(&submitterID, &currentRole)
	if submitterID == 0 && h.rejectUnknownWikiUsers(w, []string{submitter}) {
		return
	}
	if submitterID == 0 {
		role := "participant"
		if strings.EqualFold(submitter, h.cfg.OwnerUsername) {
			role = "owner"
		} else if hasAdmin, err := mwclient.CheckIsAdminOnAnyWiki(submitter); err == nil && hasAdmin {
			role = "admin"
		}
		res, err := h.db.Exec("INSERT INTO users(wiki_username, role) VALUES(?, ?)", submitter, role)
		if err == nil {
			submitterID, _ = res.LastInsertId()
		}
	} else if currentRole != "owner" && currentRole != "admin" {
		go h.checkAndPromoteUser(submitter)
	}

	submittedCount := 0
	type SubmitResult struct {
		Title  string `json:"title"`
		Status string `json:"status"`
		Error  string `json:"error,omitempty"`
	}
	// 1. Collect valid titles
	var validTitles []string
	for _, rawTitle := range req.Titles {
		clean := strings.TrimSpace(rawTitle)
		if clean != "" {
			validTitles = append(validTitles, clean)
		}
	}

	if len(validTitles) == 0 {
		jsonError(w, http.StatusBadRequest, "No valid titles provided")
		return
	}

	// 2. Battle-tested MediaWiki 50-title batch query
	pagesMap, batchErr := mwclient.FetchPagesBatch(contest.WikiURL, validTitles)
	if batchErr != nil {
		log.Printf("[MediaWiki] Batch query failed: %v", batchErr)
	}

	var results []SubmitResult
	var newPendingArticles []balancer.ArticleItem

	for _, cleanTitle := range validTitles {
		pageInfo := pagesMap[cleanTitle]
		// In case MediaWiki normalized title casing or spacing
		if pageInfo == nil {
			for _, p := range pagesMap {
				if strings.EqualFold(p.Title, cleanTitle) {
					pageInfo = p
					break
				}
			}
		}

		// Validation rules are independent checks, applied in order; the
		// first failing one is reported. (They used to be a single
		// if/else-if chain in which the custom creation-date branch
		// swallowed every contest without the "created in window" rule,
		// so min words/bytes/refs and the per-user limit were never
		// checked there.)
		validationErr := func() string {
			if batchErr != nil && pageInfo == nil {
				return "Failed to communicate with MediaWiki Action API"
			}
			if pageInfo == nil || !pageInfo.Exists {
				return "Page does not exist on " + contest.WikiURL
			}
			// Only articles: a talk, user or other page (e.g. "বাৰ্তা:…", the
			// talk page entered instead of its article on aswiki, 17 Dec 2026)
			// is not an entry. Read from the wiki, because article titles may
			// contain colons too ("ছোটা ভীম: কুং ফু ধামাকা").
			// ponytail: main namespace only; a Commons/Wikisource contest would
			// need its content namespaces here and a talk title from siteinfo.
			if pageInfo.Namespace != 0 {
				return "Not an article: only pages in the main namespace can be submitted"
			}
			if contest.RuleNoRedirect && pageInfo.IsRedirect {
				return "Page is a redirect"
			}
			if contest.RuleNoDisambig && pageInfo.IsDisambig {
				return "Page is a disambiguation page"
			}
			if contest.RuleMustBeCreator && !strings.EqualFold(pageInfo.Creator, submitter) {
				return fmt.Sprintf("Author mismatch: creator is '%s', submitted by '%s'", pageInfo.Creator, submitter)
			}
			created := pageInfo.CreationDate
			if contest.RuleCreatedInWindow {
				if !created.IsZero() && (created.Before(contest.StartDate) || created.After(contest.EndDate)) {
					return fmt.Sprintf("Article created outside contest timeframe: created on %s (window: %s to %s)",
						created.Format("2006-01-02"), contest.StartDate.Format("2006-01-02"), contest.EndDate.Format("2006-01-02"))
				}
			} else if !created.IsZero() {
				if contest.CustomCreationStartDate != nil && created.Before(*contest.CustomCreationStartDate) {
					return fmt.Sprintf("Article created before required start date: created on %s (minimum creation date: %s)",
						created.Format("2006-01-02"), contest.CustomCreationStartDate.Format("2006-01-02"))
				}
				if contest.CustomCreationEndDate != nil && created.After(*contest.CustomCreationEndDate) {
					return fmt.Sprintf("Article created after required end date: created on %s (maximum creation date: %s)",
						created.Format("2006-01-02"), contest.CustomCreationEndDate.Format("2006-01-02"))
				}
			}
			if contest.MinWords > 0 && pageInfo.WordCount < contest.MinWords {
				return fmt.Sprintf("Word count too low: %d words (min: %d required)", pageInfo.WordCount, contest.MinWords)
			}
			if contest.MinBytes > 0 && pageInfo.ByteSize < contest.MinBytes {
				return fmt.Sprintf("Byte size too low: %d bytes (min: %d required)", pageInfo.ByteSize, contest.MinBytes)
			}
			if contest.MinRefs > 0 && pageInfo.RefCount < contest.MinRefs {
				return fmt.Sprintf("Too few references: %d found (min: %d required)", pageInfo.RefCount, contest.MinRefs)
			}
			// The same article can be entered in a contest only once.
			var dup int
			_ = h.db.QueryRow("SELECT COUNT(*) FROM articles WHERE contest_id = ? AND (title = ? OR title = ?)",
				contest.ID, cleanTitle, canonicalTitle(pageInfo, cleanTitle)).Scan(&dup)
			if dup > 0 {
				return "Article has already been submitted to this contest"
			}
			if contest.MaxSubmissionsPerUser > 0 {
				var userSubCount int
				_ = h.db.QueryRow("SELECT COUNT(*) FROM articles WHERE contest_id = ? AND submitter_id = ?", contest.ID, submitterID).Scan(&userSubCount)
				if userSubCount >= contest.MaxSubmissionsPerUser {
					return fmt.Sprintf("Submission limit reached: maximum %d articles per participant allowed", contest.MaxSubmissionsPerUser)
				}
			}
			return ""
		}()
		status := "pending"
		if validationErr != "" {
			status = "validation_failed"
		}

		if status == "validation_failed" {
			log.Printf("[Submit] %s rejected %q for %s in contest %s: %s", currentUser.WikiUsername, cleanTitle, submitter, code, validationErr)
			// Do NOT insert into articles table. Failed validation articles are not contest submissions.
			results = append(results, SubmitResult{
				Title:  cleanTitle,
				Status: status,
				Error:  validationErr,
			})
			continue
		}

		byteSize := 0
		wordCount := 0
		creator := ""
		if pageInfo != nil {
			byteSize = pageInfo.ByteSize
			wordCount = pageInfo.WordCount
			creator = pageInfo.Creator
		}

		// Store MediaWiki's canonical title ("foo_bar" -> "Foo bar"), so the
		// duplicate check, talk page edit and live word counts all use it.
		storedTitle := canonicalTitle(pageInfo, cleanTitle)
		res, err := h.db.Exec(`
			INSERT INTO articles (contest_id, title, submitter_id, status, validation_error, byte_count, word_count, wiki_creator)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		`, contest.ID, storedTitle, submitterID, status, validationErr, byteSize, wordCount, creator)

		if err == nil {
			submittedCount++
			articleID, _ := res.LastInsertId()
			if status == "pending" {
				newPendingArticles = append(newPendingArticles, balancer.ArticleItem{
					ArticleID:   articleID,
					SubmitterID: submitterID,
				})
			}
			if (status == "pending" || status == "accepted") && contest.AddTalkTemplate && strings.TrimSpace(contest.TalkTemplateName) != "" && h.talkQueue != nil {
				// The talk page edit is made by whoever submitted: the
				// participant themself, or the organizer acting on their
				// behalf (whose session is the one known to be live).
				h.talkQueue.Enqueue(models.TalkPageJob{
					ContestID:     contest.ID,
					ArticleID:     articleID,
					Title:         storedTitle,
					RequestedByID: currentUser.UserID,
				})
			}
		} else if isDuplicateKey(err) {
			// A concurrent submission of the same title won (uq_articles_contest_title).
			status, validationErr = "validation_failed", "Article has already been submitted to this contest"
		} else {
			// Nothing was stored: never report the title as submitted.
			log.Printf("[Submit] %s could not store %q for %s in contest %s: %v", currentUser.WikiUsername, cleanTitle, submitter, code, err)
			status, validationErr = "validation_failed", "Could not save the article, please try again"
		}

		results = append(results, SubmitResult{
			Title:  cleanTitle,
			Status: status,
			Error:  validationErr,
		})
	}

	// If contest has distributed queue enabled, partition pending articles across juries
	if contest.DistributeJuryQueue && len(newPendingArticles) > 0 {
		h.balanceArticles(contest.ID, newPendingArticles)
	}

	jsonResponse(w, http.StatusOK, map[string]any{
		"submitted": submittedCount,
		"results":   results,
		"message":   fmt.Sprintf("Processed %d articles (%d accepted to queue)", len(results), submittedCount),
	})
}

// isPlatformOwner verifies if a user has platform owner privileges.
func (h *Handler) isPlatformOwner(user *auth.Claims) bool {
	if user == nil {
		return false
	}
	if user.Role == "owner" {
		return true
	}
	if h.cfg.OwnerUsername != "" && strings.EqualFold(user.WikiUsername, h.cfg.OwnerUsername) {
		return true
	}
	// Fallback DB check in case role in claims was before promotion
	var dbRole string
	err := h.db.QueryRow("SELECT role FROM users WHERE id = ?", user.UserID).Scan(&dbRole)
	if err == nil && dbRole == "owner" {
		return true
	}
	return false
}

// isPlatformAdminOrOwner verifies if a user has platform administrator or owner privileges.
func (h *Handler) isPlatformAdminOrOwner(user *auth.Claims) bool {
	if user == nil {
		return false
	}
	if h.isPlatformOwner(user) {
		return true
	}
	if user.Role == "admin" || user.Role == "steward" {
		return true
	}
	var dbRole string
	err := h.db.QueryRow("SELECT role FROM users WHERE id = ?", user.UserID).Scan(&dbRole)
	if err == nil && (dbRole == "admin" || dbRole == "steward" || dbRole == "owner") {
		return true
	}
	// Fallback check against MediaWiki rights
	if hasAdmin, err := mwclient.CheckIsAdminOnAnyWiki(user.WikiUsername); err == nil && hasAdmin {
		_, _ = h.db.Exec("UPDATE users SET role = 'admin' WHERE id = ? AND role != 'owner'", user.UserID)
		return true
	}
	return false
}

// syncContestRoleUsers links usernames into contest_juries or contest_organizers inside an open transaction.
// Any error is returned so the caller rolls back: committing after a failed
// insert would silently drop that person from the role.
func syncContestRoleUsers(tx *sql.Tx, table string, contestID int64, usernames []string, defaultRole string, replaceExisting bool) error {
	if table != "contest_juries" && table != "contest_organizers" {
		return fmt.Errorf("syncContestRoleUsers: unknown table %q", table)
	}
	if replaceExisting {
		if _, err := tx.Exec("DELETE FROM "+table+" WHERE contest_id = ?", contestID); err != nil {
			return err
		}
	}
	desired := make(map[string]bool)
	for _, raw := range usernames {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			desired[trimmed] = true
		}
	}
	for uName := range desired {
		var uID int64
		err := tx.QueryRow("SELECT id FROM users WHERE LOWER(wiki_username) = LOWER(?)", uName).Scan(&uID)
		if err == sql.ErrNoRows {
			res, insErr := tx.Exec("INSERT INTO users (wiki_username, role) VALUES (?, ?)", uName, defaultRole)
			if insErr != nil {
				return fmt.Errorf("adding %s user %s: %w", table, uName, insErr)
			}
			uID, _ = res.LastInsertId()
		} else if err != nil {
			return fmt.Errorf("looking up user %s: %w", uName, err)
		}
		if uID > 0 {
			// Portable "insert if missing" (SQLite INSERT OR IGNORE / MySQL INSERT IGNORE).
			var exists int
			if err := tx.QueryRow("SELECT COUNT(*) FROM "+table+" WHERE contest_id = ? AND user_id = ?", contestID, uID).Scan(&exists); err != nil {
				return err
			}
			if exists == 0 {
				if _, err := tx.Exec("INSERT INTO "+table+" (contest_id, user_id) VALUES (?, ?)", contestID, uID); err != nil {
					return fmt.Errorf("linking %s user %s: %w", table, uName, err)
				}
			}
		}
	}
	return nil
}

// isUserJuryOrOrganizer verifies if a user has jury, contest creator, organizer, or platform owner/admin rights for a contest (including via parent umbrella campaign).
func (h *Handler) isUserJuryOrOrganizer(contestID int64, userID int64, role string) bool {
	if role == "owner" || role == "admin" {
		return true
	}
	var count int
	_ = h.db.QueryRow(`
		SELECT COUNT(1) FROM (
			SELECT 1 FROM contests WHERE id = ? AND created_by_id = ?
			UNION
			SELECT 1 FROM contests parent
			JOIN contests sub ON sub.parent_contest_id = parent.id
			WHERE sub.id = ? AND parent.created_by_id = ?
			UNION
			SELECT 1 FROM contest_organizers WHERE contest_id = ? AND user_id = ?
			UNION
			SELECT 1 FROM contest_organizers co
			JOIN contests sub ON sub.parent_contest_id = co.contest_id
			WHERE sub.id = ? AND co.user_id = ?
			UNION
			SELECT 1 FROM contest_juries WHERE contest_id = ? AND user_id = ?
			UNION
			SELECT 1 FROM contest_juries cj
			JOIN contests sub ON sub.parent_contest_id = cj.contest_id
			WHERE sub.id = ? AND cj.user_id = ?
		) AS t
	`, contestID, userID, contestID, userID, contestID, userID, contestID, userID, contestID, userID, contestID, userID).Scan(&count)
	return count > 0
}

// canLinkToCampaign reports whether user may make the contest matched by
// where/arg a community edition of campaignID, and returns its id. Being
// a campaign's organizer grants organizer rights over every linked
// contest, so linking someone else's contest used to hand its full
// control (settings, reviews, deletion) to whoever created a campaign.
// Allowed for platform owners/admins and for organizers of the target
// contest, and only while it belongs to no other campaign.
func (h *Handler) canLinkToCampaign(user *auth.Claims, where string, arg any, campaignID int64) (int64, bool) {
	if user == nil {
		return 0, false
	}
	var targetID int64
	var parentID sql.NullInt64
	if err := h.db.QueryRow("SELECT id, parent_contest_id FROM contests WHERE "+where, arg).Scan(&targetID, &parentID); err != nil {
		return 0, false
	}
	if targetID == campaignID || (parentID.Valid && parentID.Int64 != campaignID) {
		return 0, false
	}
	if user.Role == "owner" || user.Role == "admin" {
		return targetID, true
	}
	return targetID, h.isUserOrganizer(targetID, user.UserID, user.Role)
}

// isUserOrganizer verifies if a user has contest creator, organizer, or platform owner/admin rights for a contest (including via parent umbrella campaign).
// Plain contest juries are intentionally excluded so only organizers/creators/admins can modify contest settings.
func (h *Handler) isUserOrganizer(contestID int64, userID int64, role string) bool {
	if role == "owner" || role == "admin" {
		return true
	}
	var count int
	_ = h.db.QueryRow(`
		SELECT COUNT(1) FROM (
			SELECT 1 FROM contests WHERE id = ? AND created_by_id = ?
			UNION
			SELECT 1 FROM contests parent
			JOIN contests sub ON sub.parent_contest_id = parent.id
			WHERE sub.id = ? AND parent.created_by_id = ?
			UNION
			SELECT 1 FROM contest_organizers WHERE contest_id = ? AND user_id = ?
			UNION
			SELECT 1 FROM contest_organizers co
			JOIN contests sub ON sub.parent_contest_id = co.contest_id
			WHERE sub.id = ? AND co.user_id = ?
		) AS t
	`, contestID, userID, contestID, userID, contestID, userID, contestID, userID).Scan(&count)
	return count > 0
}

// balanceArticles distributes pending articles using the scarcity-first water-filling algorithm
func (h *Handler) balanceArticles(contestID int64, items []balancer.ArticleItem) {
	rows, err := h.db.Query(`
		SELECT u.id 
		FROM contest_juries cj
		JOIN users u ON cj.user_id = u.id
		WHERE cj.contest_id = ?
	`, contestID)
	if err != nil {
		return
	}
	defer rows.Close()

	var juryIDs []int64
	loads := make(map[int64]int)
	for rows.Next() {
		var jid int64
		if err := rows.Scan(&jid); err == nil {
			juryIDs = append(juryIDs, jid)
			loads[jid] = 0
		}
	}

	if len(juryIDs) == 0 {
		return
	}

	loadRows, err := h.db.Query(`
		SELECT assigned_to_id, COUNT(*)
		FROM articles
		WHERE contest_id = ? AND status = 'pending' AND assigned_to_id IS NOT NULL
		GROUP BY assigned_to_id
	`, contestID)
	if err == nil {
		for loadRows.Next() {
			var jid int64
			var cnt int
			if err := loadRows.Scan(&jid, &cnt); err == nil {
				loads[jid] = cnt
			}
		}
		loadRows.Close()
	}

	// The items being (re)distributed must not also count as load of
	// the jury that currently holds them: on a full redistribution every
	// pending article was counted twice, so the busiest jury looked even
	// busier and the idle one received everything.
	for _, it := range items {
		if it.CurrentOwnerID > 0 && loads[it.CurrentOwnerID] > 0 {
			loads[it.CurrentOwnerID]--
		}
	}

	eligibleBySubmitter := make(map[int64][]int64)
	for _, it := range items {
		if _, exists := eligibleBySubmitter[it.SubmitterID]; !exists {
			var eligible []int64
			for _, jid := range juryIDs {
				if jid != it.SubmitterID {
					eligible = append(eligible, jid)
				}
			}
			eligibleBySubmitter[it.SubmitterID] = eligible
		}
	}

	plan := balancer.PlanScarcityFirst(items, loads, eligibleBySubmitter)
	for articleID, assignedJuryID := range plan {
		_, _ = h.db.Exec("UPDATE articles SET assigned_to_id = ? WHERE id = ?", assignedJuryID, articleID)
	}
}

// -------------------------------------------------------------
// Real Rendered Article Preview from MediaWiki action=parse
// -------------------------------------------------------------

func (h *Handler) GetArticlePreview(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	idStr := chi.URLParam(r, "id")
	articleID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid article ID")
		return
	}

	var wikiURL, title string
	var wordCount, byteCount int
	err = h.db.QueryRow(`
		SELECT c.wiki_url, a.title, a.word_count, a.byte_count
		FROM articles a
		JOIN contests c ON a.contest_id = c.id
		LEFT JOIN contests parent ON c.parent_contest_id = parent.id
		WHERE (c.code = ? OR parent.code = ?) AND a.id = ?
	`, code, code, articleID).Scan(&wikiURL, &title, &wordCount, &byteCount)

	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Article not found")
		return
	}

	// Fetch real rendered HTML and raw wikitext from MediaWiki action=parse
	htmlContent, wikitextContent, err := mwclient.FetchRenderedContent(wikiURL, title)
	if err != nil {
		htmlContent = fmt.Sprintf("<div class='p-4 text-destructive'>Failed to load preview from %s: %v</div>", wikiURL, err)
	}

	jsonResponse(w, http.StatusOK, map[string]any{
		"id":         articleID,
		"title":      title,
		"word_count": wordCount,
		"byte_count": byteCount,
		"html":       htmlContent,
		"wikitext":   wikitextContent,
		"wiki_url":   fmt.Sprintf("%s/wiki/%s", wikiURL, title),
	})
}

// -------------------------------------------------------------
// Review Actions
// -------------------------------------------------------------

type ReviewDecisionRequest struct {
	Status   string `json:"status"` // "accepted", "rejected", "skipped", "pending" (undo)
	Decision string `json:"decision"`
	Comment  string `json:"comment"`
}

func (h *Handler) ReviewArticle(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	articleID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid article ID")
		return
	}

	var req ReviewDecisionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.Status == "" && req.Decision != "" {
		req.Status = req.Decision
	}
	req.Status = strings.ToLower(strings.TrimSpace(req.Status))
	if req.Status != "accepted" && req.Status != "rejected" && req.Status != "skipped" && req.Status != "pending" {
		jsonError(w, http.StatusBadRequest, "Status must be 'accepted', 'rejected', 'skipped', or 'pending'")
		return
	}

	// 1. Enforce authentication
	currentUser := auth.GetUser(r.Context())
	if currentUser == nil {
		jsonError(w, http.StatusUnauthorized, "Authentication required to review articles")
		return
	}

	// 2. Fetch article's contest ID, submitter ID, wiki_creator, and active lock details
	var contestID int64
	var submitterID int64
	var wikiCreator sql.NullString
	var lockedByID sql.NullInt64
	var lockedUntil sql.NullTime
	var lockedByUsername sql.NullString
	var reReviewRequested int
	err = h.db.QueryRow(`
		SELECT a.contest_id, a.submitter_id, a.wiki_creator, a.locked_by_id, a.locked_until, u.wiki_username,
		       COALESCE(a.re_review_requested, 0)
		FROM articles a
		LEFT JOIN users u ON a.locked_by_id = u.id
		WHERE a.id = ?
	`, articleID).Scan(&contestID, &submitterID, &wikiCreator, &lockedByID, &lockedUntil, &lockedByUsername, &reReviewRequested)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Article not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Database query error")
		return
	}

	// 3. Conflict of Interest (COI) check: Jury cannot review their own article (submitted or created on-wiki)
	if isOwnArticle(currentUser, submitterID, wikiCreator) {
		jsonError(w, http.StatusForbidden, "Conflict of interest: You cannot review your own article")
		return
	}

	// Lock check: prevent concurrent review if actively locked by another judge
	if lockedByID.Valid && lockedUntil.Valid && lockedUntil.Time.After(time.Now()) && lockedByID.Int64 != currentUser.UserID {
		jsonError(w, http.StatusConflict, fmt.Sprintf("Article is currently being judged by %s", lockedByUsername.String))
		return
	}

	// 4. Role Authorization: must be assigned jury, contest creator, or platform owner
	if !h.isUserJuryOrOrganizer(contestID, currentUser.UserID, currentUser.Role) {
		jsonError(w, http.StatusForbidden, "You do not have jury permissions for this contest")
		return
	}

	reviewer := currentUser.WikiUsername
	reviewerID := currentUser.UserID
	if reviewerID == 0 {
		_ = h.db.QueryRow("SELECT id FROM users WHERE wiki_username = ?", reviewer).Scan(&reviewerID)
		if reviewerID == 0 {
			res, _ := h.db.Exec("INSERT INTO users(wiki_username, role) VALUES(?, 'jury')", reviewer)
			reviewerID, _ = res.LastInsertId()
		}
	}

	// Handle Undo / rollback to pending
	if req.Status == "pending" {
		status, err := h.undoReviewDecision(articleID, reviewerID, false)
		if errors.Is(err, errNothingToUndo) {
			jsonError(w, http.StatusConflict, "You have no decision on this article to undo")
			return
		} else if err != nil {
			jsonError(w, http.StatusInternalServerError, "Failed to undo the decision")
			return
		}
		jsonResponse(w, http.StatusOK, map[string]string{
			"message":  "Decision undone successfully",
			"status":   status,
			"reviewer": reviewer,
		})
		return
	}

	// Hold the lock while deciding, so two juries cannot decide at once.
	if locked, err := tryLockArticle(h.db, articleID, reviewerID); err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to lock the article")
		return
	} else if !locked {
		jsonError(w, http.StatusConflict, "Article is being judged by another jury, or its contest is closed")
		return
	}

	err = upsertReview(h.db, articleID, reviewerID, req.Status, req.Comment)
	if err != nil {
		// Don't leave the article locked for 5 minutes after a failure.
		_, _ = h.db.Exec("UPDATE articles SET locked_until = NULL, locked_by_id = NULL WHERE id = ? AND locked_by_id = ?", articleID, reviewerID)
		jsonError(w, http.StatusInternalServerError, "Failed to record review")
		return
	}

	if req.Status == "accepted" || req.Status == "rejected" {
		_, _ = h.db.Exec("UPDATE articles SET status = ?, locked_until = NULL, locked_by_id = NULL, re_review_requested = 0, re_reviewed_at = CURRENT_TIMESTAMP WHERE id = ?", req.Status, articleID)

		var articleTitle, contestCode, contestName string
		_ = h.db.QueryRow(`
			SELECT a.title, c.code, c.name
			FROM articles a
			JOIN contests c ON a.contest_id = c.id
			WHERE a.id = ?
		`, articleID).Scan(&articleTitle, &contestCode, &contestName)

		if reReviewRequested == 1 {
			var reReviewSysMsg string
			if strings.TrimSpace(req.Comment) != "" {
				reReviewSysMsg = fmt.Sprintf("%s completed the re-review and marked the article as %s: %s", reviewer, strings.Title(req.Status), quoteNote(req.Comment))
			} else {
				reReviewSysMsg = fmt.Sprintf("%s completed the re-review and marked the article as %s.", reviewer, strings.Title(req.Status))
			}
			_, _ = h.db.Exec(`
				INSERT INTO article_messages (article_id, user_id, message, is_system, created_at)
				VALUES (?, ?, ?, 1, CURRENT_TIMESTAMP)
			`, articleID, reviewerID, reReviewSysMsg)

			h.createNotification(
				submitterID,
				contestID,
				&articleID,
				"re_review_resolved",
				fmt.Sprintf("Re-review completed: %s", articleTitle),
				fmt.Sprintf("Your article '%s' was re-evaluated and marked as %s by %s.", articleTitle, req.Status, reviewer),
				fmt.Sprintf("/contests/%s?article=%d", contestCode, articleID),
			)
		}

		if req.Status == "rejected" {
			var notifMsg string
			if strings.TrimSpace(req.Comment) != "" {
				notifMsg = fmt.Sprintf("Your article '%s' was rejected in %s: %s", articleTitle, contestName, req.Comment)
			} else {
				notifMsg = fmt.Sprintf("Your article '%s' was reviewed and rejected in %s.", articleTitle, contestName)
			}
			h.createNotification(
				submitterID,
				contestID,
				&articleID,
				"article_rejected",
				fmt.Sprintf("Article rejected: %s", articleTitle),
				notifMsg,
				fmt.Sprintf("/contests/%s?article=%d", contestCode, articleID),
			)
			var sysComment string
			if strings.TrimSpace(req.Comment) != "" {
				sysComment = fmt.Sprintf("%s reviewed and marked this article as Rejected: %s", reviewer, quoteNote(req.Comment))
			} else {
				sysComment = fmt.Sprintf("%s reviewed and marked this article as Rejected.", reviewer)
			}
			_, _ = h.db.Exec(`
				INSERT INTO article_messages (article_id, user_id, message, is_system, created_at)
				VALUES (?, ?, ?, 1, CURRENT_TIMESTAMP)
			`, articleID, reviewerID, sysComment)
		} else if req.Status == "accepted" {
			h.createNotification(
				submitterID,
				contestID,
				&articleID,
				"article_accepted",
				fmt.Sprintf("Article accepted: %s", articleTitle),
				fmt.Sprintf("Congratulations! Your article '%s' was approved by %s in %s.", articleTitle, reviewer, contestName),
				fmt.Sprintf("/contests/%s?article=%d", contestCode, articleID),
			)
			sysComment := fmt.Sprintf("%s reviewed and marked this article as Accepted.", reviewer)
			if strings.TrimSpace(req.Comment) != "" {
				sysComment = fmt.Sprintf("%s reviewed and marked this article as Accepted: %s", reviewer, quoteNote(req.Comment))
			}
			_, _ = h.db.Exec(`
				INSERT INTO article_messages (article_id, user_id, message, is_system, created_at)
				VALUES (?, ?, ?, 1, CURRENT_TIMESTAMP)
			`, articleID, reviewerID, sysComment)
		}
	} else {
		_, _ = h.db.Exec("UPDATE articles SET locked_until = NULL, locked_by_id = NULL WHERE id = ?", articleID)
	}

	// If article is accepted, ensure talk page template is queued if contest automation is enabled
	if req.Status == "accepted" && h.talkQueue != nil {
		var addTalkTemplate int
		var talkTemplateName string
		var articleTitle string
		_ = h.db.QueryRow(`
			SELECT c.add_talk_template, COALESCE(c.talk_template_name, ''), a.title
			FROM contests c
			JOIN articles a ON a.contest_id = c.id
			WHERE a.id = ?
		`, articleID).Scan(&addTalkTemplate, &talkTemplateName, &articleTitle)
		if addTalkTemplate == 1 && strings.TrimSpace(talkTemplateName) != "" {
			h.talkQueue.Enqueue(models.TalkPageJob{
				ContestID:     contestID,
				ArticleID:     articleID,
				Title:         articleTitle,
				RequestedByID: reviewerID, // the jury caused this job (AGENTS.md 5.M)
			})
		}
	}

	jsonResponse(w, http.StatusOK, map[string]string{
		"message":  "Review recorded successfully",
		"status":   req.Status,
		"reviewer": reviewer,
	})
}

func (h *Handler) AcquireArticleLock(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	articleID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid article ID")
		return
	}

	currentUser := auth.GetUser(r.Context())
	if currentUser == nil {
		jsonError(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	var contestID int64
	var submitterID int64
	var wikiCreator sql.NullString
	var lockedByID sql.NullInt64
	var lockedUntil sql.NullTime
	var lockedByUsername sql.NullString
	err = h.db.QueryRow(`
		SELECT a.contest_id, a.submitter_id, a.wiki_creator, a.locked_by_id, a.locked_until, u.wiki_username
		FROM articles a
		LEFT JOIN users u ON a.locked_by_id = u.id
		WHERE a.id = ?
	`, articleID).Scan(&contestID, &submitterID, &wikiCreator, &lockedByID, &lockedUntil, &lockedByUsername)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Article not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Database error")
		return
	}

	if !h.isUserJuryOrOrganizer(contestID, currentUser.UserID, currentUser.Role) {
		jsonError(w, http.StatusForbidden, "You do not have jury permissions for this contest")
		return
	}

	// Conflict of Interest (COI) check: Jury cannot review or lock their own article
	if isOwnArticle(currentUser, submitterID, wikiCreator) {
		jsonError(w, http.StatusForbidden, "Conflict of interest: You cannot review or lock your own article")
		return
	}

	// Check if already actively locked by someone else
	if lockedByID.Valid && lockedUntil.Valid && lockedUntil.Time.After(time.Now()) && lockedByID.Int64 != currentUser.UserID {
		jsonResponse(w, http.StatusConflict, map[string]any{
			"error":        fmt.Sprintf("Article is currently being judged by %s", lockedByUsername.String),
			"locked_by":    lockedByUsername.String,
			"locked_until": lockedUntil.Time,
		})
		return
	}

	// Acquire or refresh 5-minute lock (atomic: a concurrent jury loses)
	expiry := time.Now().Add(5 * time.Minute).UTC().Truncate(time.Second)
	locked, err := tryLockArticle(h.db, articleID, currentUser.UserID)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to acquire lock")
		return
	}
	if !locked {
		jsonError(w, http.StatusConflict, "Article is being judged by another jury, or its contest is closed")
		return
	}

	jsonResponse(w, http.StatusOK, map[string]any{
		"success":      true,
		"locked_by":    currentUser.WikiUsername,
		"locked_until": expiry,
	})
}

func (h *Handler) ReleaseArticleLock(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	articleID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid article ID")
		return
	}

	currentUser := auth.GetUser(r.Context())
	if currentUser == nil {
		jsonError(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	if currentUser.Role == "owner" {
		_, _ = h.db.Exec("UPDATE articles SET locked_until = NULL, locked_by_id = NULL WHERE id = ?", articleID)
	} else {
		_, _ = h.db.Exec("UPDATE articles SET locked_until = NULL, locked_by_id = NULL WHERE id = ? AND locked_by_id = ?", articleID, currentUser.UserID)
	}

	jsonResponse(w, http.StatusOK, map[string]any{
		"success": true,
		"message": "Lock released",
	})
}

func (h *Handler) UndoReview(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	articleID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid article ID")
		return
	}

	currentUser := auth.GetUser(r.Context())
	if currentUser == nil {
		jsonError(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	var contestID, submitterID int64
	var title string
	var wikiCreator sql.NullString
	err = h.db.QueryRow("SELECT contest_id, title, submitter_id, wiki_creator FROM articles WHERE id = ?", articleID).Scan(&contestID, &title, &submitterID, &wikiCreator)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Article not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Database error")
		return
	}

	if !h.isUserJuryOrOrganizer(contestID, currentUser.UserID, currentUser.Role) {
		jsonError(w, http.StatusForbidden, "You do not have jury permissions for this contest")
		return
	}
	if isOwnArticle(currentUser, submitterID, wikiCreator) {
		jsonError(w, http.StatusForbidden, "Conflict of interest: You cannot review your own article")
		return
	}

	status, err := h.undoReviewDecision(articleID, currentUser.UserID, currentUser.Role == "owner")
	if errors.Is(err, errNothingToUndo) {
		jsonError(w, http.StatusConflict, "You have no decision on this article to undo")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to undo the decision")
		return
	}

	jsonResponse(w, http.StatusOK, map[string]any{
		"success": true,
		"message": "Decision undone successfully",
		"status":  status,
		"article": title,
	})
}

func (h *Handler) DeleteArticle(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	articleID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid article ID")
		return
	}

	currentUser := auth.GetUser(r.Context())
	if currentUser == nil {
		jsonError(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	var contestID int64
	var title string
	err = h.db.QueryRow("SELECT contest_id, title FROM articles WHERE id = ?", articleID).Scan(&contestID, &title)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Article not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Database error")
		return
	}

	if !h.isUserOrganizer(contestID, currentUser.UserID, currentUser.Role) {
		jsonError(w, http.StatusForbidden, "You do not have permission to delete articles from this contest")
		return
	}

	if err := h.deleteArticleRows(articleID); err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to delete article")
		return
	}

	jsonResponse(w, http.StatusOK, map[string]any{
		"success": true,
		"message": fmt.Sprintf("Article '%s' deleted successfully", title),
	})
}

type BulkReviewRequest struct {
	ArticleIDs []int64 `json:"article_ids"`
	Status     string  `json:"status"` // "accepted" or "rejected"
	Decision   string  `json:"decision"`
	Comment    string  `json:"comment"`
}

func (h *Handler) BulkReview(w http.ResponseWriter, r *http.Request) {
	currentUser := auth.GetUser(r.Context())
	if currentUser == nil {
		jsonError(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	var req BulkReviewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.Status == "" && req.Decision != "" {
		req.Status = req.Decision
	}
	req.Status = strings.ToLower(strings.TrimSpace(req.Status))
	if req.Status != "accepted" && req.Status != "rejected" {
		jsonError(w, http.StatusBadRequest, "Bulk review status must be 'accepted' or 'rejected'")
		return
	}

	if len(req.ArticleIDs) == 0 {
		jsonError(w, http.StatusBadRequest, "No article IDs provided")
		return
	}

	tx, err := h.db.Begin()
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to start transaction")
		return
	}
	defer tx.Rollback()

	reviewedCount := 0
	var afterCommit []func()
	succeeded := make([]int64, 0)
	failed := make([]map[string]any, 0)

	for _, articleID := range req.ArticleIDs {
		var contestID int64
		var submitterID int64
		var wikiCreator sql.NullString
		var lockedByID sql.NullInt64
		var lockedUntil sql.NullTime
		var lockedByUsername sql.NullString
		err := tx.QueryRow(`
			SELECT a.contest_id, a.submitter_id, a.wiki_creator, a.locked_by_id, a.locked_until, u.wiki_username
			FROM articles a
			LEFT JOIN users u ON a.locked_by_id = u.id
			WHERE a.id = ?
		`, articleID).Scan(&contestID, &submitterID, &wikiCreator, &lockedByID, &lockedUntil, &lockedByUsername)
		if err != nil {
			failed = append(failed, map[string]any{"article_id": articleID, "detail": "Article not found"})
			continue
		}

		// Authorization check
		if !h.isUserJuryOrOrganizer(contestID, currentUser.UserID, currentUser.Role) {
			failed = append(failed, map[string]any{"article_id": articleID, "detail": "Permission denied"})
			continue
		}

		// COI Check: Jury cannot review their own article
		if isOwnArticle(currentUser, submitterID, wikiCreator) {
			failed = append(failed, map[string]any{"article_id": articleID, "detail": "Conflict of interest: cannot review own article"})
			continue
		}

		// Active lock check: don't bulk-review if another judge is actively judging
		if lockedByID.Valid && lockedUntil.Valid && lockedUntil.Time.After(time.Now()) && lockedByID.Int64 != currentUser.UserID {
			failed = append(failed, map[string]any{"article_id": articleID, "detail": fmt.Sprintf("Article is currently being judged by %s", lockedByUsername.String)})
			continue
		}
		if locked, err := tryLockArticle(tx, articleID, currentUser.UserID); err != nil {
			log.Printf("[BulkReview] Locking article %d failed: %v", articleID, err)
			failed = append(failed, map[string]any{"article_id": articleID, "detail": "Database error while locking the article"})
			continue
		} else if !locked {
			failed = append(failed, map[string]any{"article_id": articleID, "detail": "Article is being judged by another jury, or its contest is closed"})
			continue
		}
		releaseLock := func() {
			_, _ = tx.Exec("UPDATE articles SET locked_until = NULL, locked_by_id = NULL WHERE id = ? AND locked_by_id = ?", articleID, currentUser.UserID)
		}

		err = upsertReview(tx, articleID, currentUser.UserID, req.Status, req.Comment)
		if err != nil {
			releaseLock()
			failed = append(failed, map[string]any{"article_id": articleID, "detail": err.Error()})
			continue
		}

		_, err = tx.Exec("UPDATE articles SET status = ?, locked_until = NULL, locked_by_id = NULL, re_review_requested = 0, re_reviewed_at = CURRENT_TIMESTAMP WHERE id = ?", req.Status, articleID)
		if err != nil {
			releaseLock()
			failed = append(failed, map[string]any{"article_id": articleID, "detail": err.Error()})
			continue
		}

		// Automated notification on bulk evaluation. Sent after the
		// commit: createNotification writes through another pooled
		// connection, which on SQLite has to wait for this transaction's
		// write lock (busy_timeout) and then fails, so notifications
		// written here were lost and each one stalled the request.
		var artTitle, cCode, cName string
		_ = tx.QueryRow("SELECT a.title, c.code, c.name FROM articles a JOIN contests c ON a.contest_id = c.id WHERE a.id = ?", articleID).Scan(&artTitle, &cCode, &cName)
		aid, sid, cid := articleID, submitterID, contestID
		link := fmt.Sprintf("/contests/%s?article=%d", cCode, articleID)
		if req.Status == "rejected" {
			afterCommit = append(afterCommit, func() {
				h.createNotification(sid, cid, &aid, "article_rejected",
					fmt.Sprintf("Article rejected: %s", artTitle),
					fmt.Sprintf("Your article '%s' was rejected in %s.", artTitle, cName), link)
			})
		} else if req.Status == "accepted" {
			afterCommit = append(afterCommit, func() {
				h.createNotification(sid, cid, &aid, "article_accepted",
					fmt.Sprintf("Article accepted: %s", artTitle),
					fmt.Sprintf("Congratulations! Your article '%s' was approved in %s.", artTitle, cName), link)
			})
		}

		reviewedCount++
		succeeded = append(succeeded, articleID)
	}

	if err := tx.Commit(); err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to commit reviews")
		return
	}
	for _, notify := range afterCommit {
		notify()
	}

	jsonResponse(w, http.StatusOK, map[string]any{
		"success":        true,
		"reviewed_count": reviewedCount,
		"status":         req.Status,
		"succeeded":      succeeded,
		"failed":         failed,
	})
}

type BulkDeleteRequest struct {
	ArticleIDs []int64 `json:"article_ids"`
}

func (h *Handler) BulkDeleteArticles(w http.ResponseWriter, r *http.Request) {
	currentUser := auth.GetUser(r.Context())
	if currentUser == nil {
		jsonError(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	var req BulkDeleteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	succeeded := make([]int64, 0)
	failed := make([]map[string]any, 0)

	for _, id := range req.ArticleIDs {
		var contestID int64
		err := h.db.QueryRow("SELECT contest_id FROM articles WHERE id = ?", id).Scan(&contestID)
		if err != nil {
			failed = append(failed, map[string]any{"article_id": id, "detail": "Article not found"})
			continue
		}
		if !h.isUserOrganizer(contestID, currentUser.UserID, currentUser.Role) {
			failed = append(failed, map[string]any{"article_id": id, "detail": "Permission denied"})
			continue
		}
		if err := h.deleteArticleRows(id); err != nil {
			failed = append(failed, map[string]any{"article_id": id, "detail": err.Error()})
		} else {
			succeeded = append(succeeded, id)
		}
	}

	jsonResponse(w, http.StatusOK, map[string]any{
		"success":   true,
		"succeeded": succeeded,
		"failed":    failed,
	})
}

// -------------------------------------------------------------
// Jury Hub Statistics & Queue Redistribution
// -------------------------------------------------------------

type JuryMemberProgress struct {
	Username        string  `json:"username"`
	Assigned        int     `json:"assigned"`
	Judged          int     `json:"judged"`
	Remaining       int     `json:"remaining"`
	Accepted        int     `json:"accepted"`
	Rejected        int     `json:"rejected"`
	Skipped         int     `json:"skipped"`
	AcceptanceRate  float64 `json:"acceptance_rate"`
	ProgressPercent int     `json:"progress_percent"`
}

type JuryStatsResponse struct {
	TotalArticles    int                  `json:"total_articles"`
	AcceptedArticles int                  `json:"accepted_articles"`
	RejectedArticles int                  `json:"rejected_articles"`
	PendingArticles  int                  `json:"pending_articles"`
	ReviewedArticles int                  `json:"reviewed_articles"`
	ProgressPercent  int                  `json:"progress_percent"`
	Juries           []JuryMemberProgress `json:"juries"`
}

func (h *Handler) GetJuryStats(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	var contestID int64
	var isUmbrella int
	err := h.db.QueryRow("SELECT id, COALESCE(is_umbrella, 0) FROM contests WHERE code = ?", code).Scan(&contestID, &isUmbrella)
	if err != nil {
		jsonError(w, http.StatusNotFound, "Contest not found")
		return
	}

	if isUmbrella == 1 {
		jsonError(w, http.StatusBadRequest, "Multi-communal umbrella campaigns do not have centralized jury statistics. Please view individual community editions.")
		return
	}

	// Publicly accessible for contest transparency (matches Wikimedia Fountain & Feather design)

	var resp JuryStatsResponse
	_ = h.db.QueryRow(`
		SELECT 
			COUNT(id),
			COUNT(CASE WHEN status = 'accepted' THEN 1 END),
			COUNT(CASE WHEN status = 'rejected' THEN 1 END),
			COUNT(CASE WHEN status = 'pending' THEN 1 END)
		FROM articles WHERE contest_id = ?
	`, contestID).Scan(&resp.TotalArticles, &resp.AcceptedArticles, &resp.RejectedArticles, &resp.PendingArticles)

	resp.ReviewedArticles = resp.AcceptedArticles + resp.RejectedArticles
	if resp.TotalArticles > 0 {
		resp.ProgressPercent = int(math.Round(float64(resp.ReviewedArticles) / float64(resp.TotalArticles) * 100))
	}

	// 1. Batch query assigned counts for all juries in contest
	type assignStat struct {
		assigned int
		pending  int
	}
	assignMap := make(map[int64]assignStat)
	if assignRows, err := h.db.Query(`
		SELECT assigned_to_id,
		       COUNT(id) as total_assigned,
		       COUNT(CASE WHEN status = 'pending' THEN 1 END) as pending_assigned
		FROM articles
		WHERE contest_id = ? AND assigned_to_id IS NOT NULL
		GROUP BY assigned_to_id
	`, contestID); err == nil {
		defer assignRows.Close()
		for assignRows.Next() {
			var uid int64
			var st assignStat
			if err := assignRows.Scan(&uid, &st.assigned, &st.pending); err == nil {
				assignMap[uid] = st
			}
		}
	}

	// 2. Batch query reviews conducted by all reviewers in contest
	type reviewStat struct {
		judged   int
		accepted int
		rejected int
		skipped  int
	}
	revMap := make(map[int64]reviewStat)
	if revRows, err := h.db.Query(`
		SELECT r.reviewer_id,
		       -- A skip is not a judgment: it must not count as judged or in
		       -- the acceptance-rate denominator.
		       COUNT(CASE WHEN r.status IN ('accepted', 'rejected') THEN 1 END),
		       COUNT(CASE WHEN r.status = 'accepted' THEN 1 END),
		       COUNT(CASE WHEN r.status = 'rejected' THEN 1 END),
		       COUNT(CASE WHEN r.status = 'skipped' THEN 1 END)
		FROM reviews r
		JOIN articles a ON r.article_id = a.id
		WHERE a.contest_id = ?
		GROUP BY r.reviewer_id
	`, contestID); err == nil {
		defer revRows.Close()
		for revRows.Next() {
			var uid int64
			var rst reviewStat
			if err := revRows.Scan(&uid, &rst.judged, &rst.accepted, &rst.rejected, &rst.skipped); err == nil {
				revMap[uid] = rst
			}
		}
	}

	juryQuery := `
		SELECT DISTINCT u.id, u.wiki_username
		FROM users u
		LEFT JOIN contest_juries cj ON u.id = cj.user_id AND cj.contest_id = ?
		WHERE cj.contest_id IS NOT NULL 
		   OR u.id IN (SELECT DISTINCT assigned_to_id FROM articles WHERE contest_id = ? AND assigned_to_id IS NOT NULL AND status = 'pending')
		   OR u.id IN (SELECT DISTINCT r.reviewer_id FROM reviews r JOIN articles a ON r.article_id = a.id WHERE a.contest_id = ?)
	`
	jRows, err := h.db.Query(juryQuery, contestID, contestID, contestID)
	if err == nil {
		defer jRows.Close()
		for jRows.Next() {
			var jid int64
			var username string
			if err := jRows.Scan(&jid, &username); err != nil {
				continue
			}

			var jp JuryMemberProgress
			jp.Username = username

			ast := assignMap[jid]
			jp.Remaining = ast.pending
			jp.Assigned = ast.assigned

			rst := revMap[jid]
			jp.Judged = rst.judged
			jp.Accepted = rst.accepted
			jp.Rejected = rst.rejected
			jp.Skipped = rst.skipped

			if jp.Judged > 0 {
				jp.AcceptanceRate = math.Round((float64(jp.Accepted)/float64(jp.Judged))*1000) / 10
			}

			totalWork := jp.Judged + jp.Remaining
			if totalWork > 0 {
				jp.ProgressPercent = int(math.Round(float64(jp.Judged) / float64(totalWork) * 100))
			}

			resp.Juries = append(resp.Juries, jp)
		}
	}

	if resp.Juries == nil {
		resp.Juries = []JuryMemberProgress{}
	}

	jsonResponse(w, http.StatusOK, resp)
}

// GetContestStats returns grouped status counts and daily submission/judgment curves
// for public contest dashboards and statistics charts.
func (h *Handler) GetContestStats(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	var contestID int64
	var isUmbrella int
	var startDate, endDate, wikiTZ string
	var minWords int
	err := h.db.QueryRow("SELECT id, COALESCE(is_umbrella, 0), COALESCE(start_date, ''), COALESCE(end_date, ''), COALESCE(wiki_tz, 'UTC'), COALESCE(min_words, 0) FROM contests WHERE code = ?", code).Scan(&contestID, &isUmbrella, &startDate, &endDate, &wikiTZ, &minWords)
	if err != nil {
		jsonError(w, http.StatusNotFound, "Contest not found")
		return
	}
	scope, scopeArgs, err := h.db.ContestScope(contestID)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to load contest")
		return
	}
	// Days are the contest's local days, not UTC days. Rows are grouped by
	// UTC minute (offsets like +05:30 are not whole hours) and then shifted.
	loc, locErr := time.LoadLocation(wikiTZ)
	if locErr != nil {
		loc = time.UTC
	}

	statusCounts := map[string]int{
		"total":             0,
		"accepted":          0,
		"rejected":          0,
		"pending":           0,
		"validation_failed": 0,
	}

	var statusRows *sql.Rows
	if isUmbrella == 1 {
		statusRows, err = h.db.Query(`
			SELECT status, COUNT(id) FROM articles
			WHERE contest_id IN (` + scope + `)
			GROUP BY status
		`, scopeArgs...)
	} else {
		statusRows, err = h.db.Query(`
			SELECT status, COUNT(id) FROM articles
			WHERE contest_id = ?
			GROUP BY status
		`, contestID)
	}
	if err == nil {
		defer statusRows.Close()
		total := 0
		for statusRows.Next() {
			var st string
			var cnt int
			if err := statusRows.Scan(&st, &cnt); err == nil {
				statusCounts[st] = cnt
				total += cnt
			}
		}
		statusCounts["total"] = total
	}

	// 1. Word Statistics Breakdown
	var words models.ContestWordStats
	var wordRow *sql.Row
	if isUmbrella == 1 {
		wordRow = h.db.QueryRow(`
			SELECT 
				COALESCE(SUM(word_count), 0),
				COALESCE(SUM(CASE WHEN status = 'accepted' THEN word_count ELSE 0 END), 0),
				COALESCE(SUM(CASE WHEN status = 'pending' THEN word_count ELSE 0 END), 0),
				COALESCE(SUM(CASE WHEN status = 'rejected' THEN word_count ELSE 0 END), 0),
				COALESCE(AVG(word_count), 0.0)
			FROM articles
			WHERE (contest_id IN (` + scope + `))
			  AND status != 'validation_failed'
		`, scopeArgs...)
	} else {
		wordRow = h.db.QueryRow(`
			SELECT 
				COALESCE(SUM(word_count), 0),
				COALESCE(SUM(CASE WHEN status = 'accepted' THEN word_count ELSE 0 END), 0),
				COALESCE(SUM(CASE WHEN status = 'pending' THEN word_count ELSE 0 END), 0),
				COALESCE(SUM(CASE WHEN status = 'rejected' THEN word_count ELSE 0 END), 0),
				COALESCE(AVG(word_count), 0.0)
			FROM articles
			WHERE contest_id = ? AND status != 'validation_failed'
		`, contestID)
	}
	_ = wordRow.Scan(&words.TotalWords, &words.AcceptedWords, &words.PendingWords, &words.RejectedWords, &words.AvgWords)

	// 2. Submissions and Words by Day
	var heatmap [7][24]int
	submissionsByDay := make(map[string]int)
	wordsByDay := make(map[string]int)
	var subRows *sql.Rows
	if isUmbrella == 1 {
		subRows, err = h.db.Query(`
			SELECT SUBSTR(submitted_at, 1, 16) as sday, COUNT(id), COALESCE(SUM(word_count), 0)
			FROM articles
			WHERE (contest_id IN (` + scope + `))
			  AND submitted_at IS NOT NULL
			GROUP BY SUBSTR(submitted_at, 1, 16)
		`, scopeArgs...)
	} else {
		subRows, err = h.db.Query(`
			SELECT SUBSTR(submitted_at, 1, 16) as sday, COUNT(id), COALESCE(SUM(word_count), 0)
			FROM articles
			WHERE contest_id = ? AND submitted_at IS NOT NULL
			GROUP BY SUBSTR(submitted_at, 1, 16)
		`, contestID)
	}
	if err == nil {
		defer subRows.Close()
		for subRows.Next() {
			var day sql.NullString
			var cnt, wCnt int
			if err := subRows.Scan(&day, &cnt, &wCnt); err == nil && day.Valid && day.String != "" {
				d := localDay(day.String, loc)
				submissionsByDay[d] += cnt
				wordsByDay[d] += wCnt
				if wd, hr, ok := localWeekdayHour(day.String, loc); ok {
					heatmap[wd][hr] += cnt
				}
			}
		}
	}

	// 3. Reviews by Day
	judgedByDay := make(map[string]int)
	var jRows *sql.Rows
	if isUmbrella == 1 {
		jRows, err = h.db.Query(`
			SELECT SUBSTR(r.timestamp, 1, 16) as rday, COUNT(r.id)
			FROM reviews r
			JOIN articles a ON r.article_id = a.id
			WHERE (a.contest_id IN (` + scope + `))
			  AND r.status != 'skipped'
			  AND r.timestamp IS NOT NULL
			GROUP BY SUBSTR(r.timestamp, 1, 16)
		`, scopeArgs...)
	} else {
		jRows, err = h.db.Query(`
			SELECT SUBSTR(r.timestamp, 1, 16) as rday, COUNT(r.id)
			FROM reviews r
			JOIN articles a ON r.article_id = a.id
			WHERE a.contest_id = ?
			  AND r.status != 'skipped'
			  AND r.timestamp IS NOT NULL
			GROUP BY SUBSTR(r.timestamp, 1, 16)
		`, contestID)
	}
	if err == nil {
		defer jRows.Close()
		for jRows.Next() {
			var day sql.NullString
			var cnt int
			if err := jRows.Scan(&day, &cnt); err == nil && day.Valid && day.String != "" {
				d := localDay(day.String, loc)
				judgedByDay[d] += cnt
			}
		}
	}

	dateSet := make(map[string]struct{})
	for d := range submissionsByDay {
		dateSet[d] = struct{}{}
	}
	for d := range judgedByDay {
		dateSet[d] = struct{}{}
	}
	var allDates []string
	for d := range dateSet {
		allDates = append(allDates, d)
	}
	sort.Strings(allDates)

	daily := make([]models.ContestDailyStat, 0)
	var busiestDay string
	var busiestDayCount int
	activeSubmissionDays := 0

	// Walk the sorted dates, not the map, so a tie picks the earliest day.
	for _, d := range allDates {
		cnt := submissionsByDay[d]
		if cnt > 0 {
			activeSubmissionDays++
		}
		if cnt > busiestDayCount {
			busiestDayCount = cnt
			busiestDay = d
		}
	}

	if len(allDates) > 0 {
		minDateStr := allDates[0]
		maxDateStr := allDates[len(allDates)-1]

		startDay, endDay := localDay(startDate, loc), localDay(endDate, loc)
		if len(startDay) == 10 && startDay < minDateStr {
			minDateStr = startDay
		}
		todayStr := time.Now().In(loc).Format("2006-01-02")
		if len(endDay) == 10 && endDay > maxDateStr && endDay <= todayStr {
			maxDateStr = endDay
		}

		tMin, errMin := time.Parse("2006-01-02", minDateStr)
		tMax, errMax := time.Parse("2006-01-02", maxDateStr)
		if errMin == nil && errMax == nil && !tMax.Before(tMin) {
			daysSpan := int(tMax.Sub(tMin).Hours()/24) + 1
			if daysSpan > 366 {
				daysSpan = 366
			}
			curr := tMin
			cumCount := 0
			cumWords := 0
			for i := 0; i < daysSpan; i++ {
				ds := curr.Format("2006-01-02")
				cnt := submissionsByDay[ds]
				wCnt := wordsByDay[ds]
				cumCount += cnt
				cumWords += wCnt
				daily = append(daily, models.ContestDailyStat{
					Date:            ds,
					Count:           cnt,
					Words:           wCnt,
					Judged:          judgedByDay[ds],
					CumulativeCount: cumCount,
					CumulativeWords: cumWords,
				})
				curr = curr.AddDate(0, 0, 1)
			}
		}
	}

	// 4. This Week Submissions (Last 7 Days)
	sevenDaysAgoStr := time.Now().UTC().AddDate(0, 0, -7).Format("2006-01-02 15:04:05")
	var thisWeekSubmissions int
	if isUmbrella == 1 {
		_ = h.db.QueryRow(`
			SELECT COUNT(id) FROM articles 
			WHERE (contest_id IN (` + scope + `))
			  AND submitted_at >= ?
		`, append(scopeArgs, sevenDaysAgoStr)...).Scan(&thisWeekSubmissions)
	} else {
		_ = h.db.QueryRow(`
			SELECT COUNT(id) FROM articles 
			WHERE contest_id = ? AND submitted_at >= ?
		`, contestID, sevenDaysAgoStr).Scan(&thisWeekSubmissions)
	}

	// 5. Participants Counts
	var totalParticipants, acceptedParticipants int
	if isUmbrella == 1 {
		_ = h.db.QueryRow(`
			SELECT 
				COUNT(DISTINCT submitter_id),
				COUNT(DISTINCT CASE WHEN status = 'accepted' THEN submitter_id END)
			FROM articles 
			WHERE contest_id IN (` + scope + `)
		`, scopeArgs...).Scan(&totalParticipants, &acceptedParticipants)
	} else {
		_ = h.db.QueryRow(`
			SELECT 
				COUNT(DISTINCT submitter_id),
				COUNT(DISTINCT CASE WHEN status = 'accepted' THEN submitter_id END)
			FROM articles 
			WHERE contest_id = ?
		`, contestID).Scan(&totalParticipants, &acceptedParticipants)
	}

	// 6. Top 10 Participants by Contribution
	topParticipants := make([]models.ContestParticipantStat, 0)
	var topRows *sql.Rows
	if isUmbrella == 1 {
		topRows, err = h.db.Query(`
			SELECT 
				COALESCE(u.wiki_username, 'Unknown') as username,
				COUNT(a.id) as total,
				COUNT(CASE WHEN a.status = 'accepted' THEN 1 END) as accepted,
				COUNT(CASE WHEN a.status = 'pending' THEN 1 END) as pending,
				COUNT(CASE WHEN a.status = 'rejected' THEN 1 END) as rejected,
				COALESCE(SUM(a.word_count), 0) as words
			FROM articles a
			JOIN users u ON a.submitter_id = u.id
			WHERE (a.contest_id IN (` + scope + `))
			  AND a.status != 'validation_failed'
			GROUP BY a.submitter_id
			ORDER BY accepted DESC, words DESC, total DESC
			LIMIT 10
		`, scopeArgs...)
	} else {
		topRows, err = h.db.Query(`
			SELECT 
				COALESCE(u.wiki_username, 'Unknown') as username,
				COUNT(a.id) as total,
				COUNT(CASE WHEN a.status = 'accepted' THEN 1 END) as accepted,
				COUNT(CASE WHEN a.status = 'pending' THEN 1 END) as pending,
				COUNT(CASE WHEN a.status = 'rejected' THEN 1 END) as rejected,
				COALESCE(SUM(a.word_count), 0) as words
			FROM articles a
			JOIN users u ON a.submitter_id = u.id
			WHERE a.contest_id = ? AND a.status != 'validation_failed'
			GROUP BY a.submitter_id
			ORDER BY accepted DESC, words DESC, total DESC
			LIMIT 10
		`, contestID)
	}
	if err == nil {
		defer topRows.Close()
		for topRows.Next() {
			var p models.ContestParticipantStat
			if err := topRows.Scan(&p.Username, &p.Total, &p.Accepted, &p.Pending, &p.Rejected, &p.Words); err == nil {
				topParticipants = append(topParticipants, p)
			}
		}
	}

	// 7. Top 5 Largest Articles
	largestArticles := make([]models.ContestLargestArticle, 0)
	var lgRows *sql.Rows
	if isUmbrella == 1 {
		lgRows, err = h.db.Query(`
			SELECT a.id, a.title, a.word_count, a.byte_count, COALESCE(u.wiki_username, 'Unknown'), a.status
			FROM articles a
			JOIN users u ON a.submitter_id = u.id
			WHERE (a.contest_id IN (` + scope + `))
			  AND a.status != 'validation_failed'
			ORDER BY a.word_count DESC
			LIMIT 5
		`, scopeArgs...)
	} else {
		lgRows, err = h.db.Query(`
			SELECT a.id, a.title, a.word_count, a.byte_count, COALESCE(u.wiki_username, 'Unknown'), a.status
			FROM articles a
			JOIN users u ON a.submitter_id = u.id
			WHERE a.contest_id = ? AND a.status != 'validation_failed'
			ORDER BY a.word_count DESC
			LIMIT 5
		`, contestID)
	}
	if err == nil {
		defer lgRows.Close()
		for lgRows.Next() {
			var la models.ContestLargestArticle
			if err := lgRows.Scan(&la.ID, &la.Title, &la.WordCount, &la.ByteCount, &la.Submitter, &la.Status); err == nil {
				largestArticles = append(largestArticles, la)
			}
		}
	}

	// 8. Jury Performance Breakdown Table
	juryPerformance := make([]models.ContestJuryPerformance, 0)
	var jPerfRows *sql.Rows
	if isUmbrella == 1 {
		jPerfRows, err = h.db.Query(`
			SELECT 
				COALESCE(u.wiki_username, 'Unknown') as username,
				COUNT(r.id) as total_reviews,
				COUNT(CASE WHEN r.status = 'accepted' THEN 1 END) as accepted_count,
				COUNT(CASE WHEN r.status = 'rejected' THEN 1 END) as rejected_count,
				COUNT(DISTINCT SUBSTR(r.timestamp, 1, 10)) as active_days,
				COALESCE(MAX(r.timestamp), '') as last_reviewed_at
			FROM reviews r
			JOIN users u ON r.reviewer_id = u.id
			JOIN articles a ON r.article_id = a.id
			WHERE (a.contest_id IN (` + scope + `))
			  AND r.status != 'skipped'
			GROUP BY r.reviewer_id
			ORDER BY total_reviews DESC
		`, scopeArgs...)
	} else {
		jPerfRows, err = h.db.Query(`
			SELECT 
				COALESCE(u.wiki_username, 'Unknown') as username,
				COUNT(r.id) as total_reviews,
				COUNT(CASE WHEN r.status = 'accepted' THEN 1 END) as accepted_count,
				COUNT(CASE WHEN r.status = 'rejected' THEN 1 END) as rejected_count,
				COUNT(DISTINCT SUBSTR(r.timestamp, 1, 10)) as active_days,
				COALESCE(MAX(r.timestamp), '') as last_reviewed_at
			FROM reviews r
			JOIN users u ON r.reviewer_id = u.id
			JOIN articles a ON r.article_id = a.id
			WHERE a.contest_id = ? AND r.status != 'skipped'
			GROUP BY r.reviewer_id
			ORDER BY total_reviews DESC
		`, contestID)
	}
	totalReviews := 0
	if err == nil {
		defer jPerfRows.Close()
		for jPerfRows.Next() {
			var jp models.ContestJuryPerformance
			if err := jPerfRows.Scan(&jp.Username, &jp.TotalReviews, &jp.AcceptedCount, &jp.RejectedCount, &jp.ActiveDays, &jp.LastReviewedAt); err == nil {
				if jp.TotalReviews > 0 {
					jp.AcceptanceRate = (float64(jp.AcceptedCount) / float64(jp.TotalReviews)) * 100.0
				}
				totalReviews += jp.TotalReviews
				juryPerformance = append(juryPerformance, jp)
			}
		}
	}

	// 9. Total assigned juries & Organizers
	var totalJuries int
	if isUmbrella == 1 {
		_ = h.db.QueryRow(`
			SELECT COUNT(DISTINCT user_id) FROM contest_juries
			WHERE contest_id IN (` + scope + `)
		`, scopeArgs...).Scan(&totalJuries)
	} else {
		_ = h.db.QueryRow(`SELECT COUNT(DISTINCT user_id) FROM contest_juries WHERE contest_id = ?`, contestID).Scan(&totalJuries)
	}

	var organizersCount int
	if isUmbrella == 1 {
		_ = h.db.QueryRow(`
			SELECT COUNT(DISTINCT user_id) FROM contest_organizers
			WHERE contest_id IN (` + scope + `)
		`, scopeArgs...).Scan(&organizersCount)
	} else {
		_ = h.db.QueryRow(`SELECT COUNT(DISTINCT user_id) FROM contest_organizers WHERE contest_id = ?`, contestID).Scan(&organizersCount)
	}

	decidedCount := (statusCounts["accepted"] + statusCounts["rejected"])
	judgeableCount := decidedCount + statusCounts["pending"]
	progressPercent := 0
	if judgeableCount > 0 {
		progressPercent = int(math.Round((float64(decidedCount) / float64(judgeableCount)) * 100.0))
	}

	dailyAvgSubmissions := 0.0
	totalContestDays := len(daily)
	if totalContestDays > 0 {
		dailyAvgSubmissions = float64(statusCounts["total"]) / float64(totalContestDays)
	}

	retentionPercent := 100.0 // Default 100% active

	summary := models.ContestStatsSummary{
		TotalSubmissions:     statusCounts["total"],
		ThisWeekSubmissions:  thisWeekSubmissions,
		TotalParticipants:    totalParticipants,
		AcceptedParticipants: acceptedParticipants,
		ActiveJuries:         len(juryPerformance),
		TotalJuries:          totalJuries,
		TotalReviews:         totalReviews,
		OrganizersCount:      organizersCount,
		ProgressPercent:      progressPercent,
		DecidedCount:         decidedCount,
		RetentionPercent:     retentionPercent,
		BusiestDay:           busiestDay,
		BusiestDayCount:      busiestDayCount,
		DailyAvgSubmissions:  dailyAvgSubmissions,
		ActiveSubmissionDays: activeSubmissionDays,
		TotalContestDays:     totalContestDays,
	}

	var latestArticleID, latestReviewID int64
	if isUmbrella == 1 {
		_ = h.db.QueryRow(`
			SELECT COALESCE(MAX(id), 0) FROM articles 
			WHERE contest_id IN (` + scope + `)
		`, scopeArgs...).Scan(&latestArticleID)
		_ = h.db.QueryRow(`
			SELECT COALESCE(MAX(r.id), 0) FROM reviews r
			JOIN articles a ON r.article_id = a.id
			WHERE a.contest_id IN (` + scope + `)
		`, scopeArgs...).Scan(&latestReviewID)
	} else {
		_ = h.db.QueryRow(`SELECT COALESCE(MAX(id), 0) FROM articles WHERE contest_id = ?`, contestID).Scan(&latestArticleID)
		_ = h.db.QueryRow(`
			SELECT COALESCE(MAX(r.id), 0) FROM reviews r
			JOIN articles a ON r.article_id = a.id
			WHERE a.contest_id = ?
		`, contestID).Scan(&latestReviewID)
	}

	signature := fmt.Sprintf("%d:%d:%d", statusCounts["total"], latestArticleID, latestReviewID)

	// Word-count histogram: one row per distinct count, bucketed here.
	wordCounts := map[int]int{}
	if wcRows, err := h.db.Query(`SELECT COALESCE(word_count, 0), COUNT(*) FROM articles
		WHERE contest_id IN (`+scope+`) AND status != 'validation_failed'
		GROUP BY COALESCE(word_count, 0)`, scopeArgs...); err == nil {
		for wcRows.Next() {
			var wc, cnt int
			if wcRows.Scan(&wc, &cnt) == nil {
				wordCounts[wc] += cnt
			}
		}
		wcRows.Close()
	}

	resp := models.ContestStatsResponse{
		WordHistogram:     wordHistogram(wordCounts),
		SubmissionHeatmap: heatmap,
		TimeZone:          loc.String(),
		MinWords:          minWords,
		StatusCounts:      statusCounts,
		Words:           words,
		Summary:         summary,
		Daily:           daily,
		TopParticipants: topParticipants,
		LargestArticles: largestArticles,
		JuryPerformance: juryPerformance,
		Signature:       signature,
	}
	jsonResponse(w, http.StatusOK, resp)
}

func (h *Handler) RedistributeQueues(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	var contestID int64
	var isUmbrella int
	err := h.db.QueryRow("SELECT id, COALESCE(is_umbrella, 0) FROM contests WHERE code = ?", code).Scan(&contestID, &isUmbrella)
	if err != nil {
		jsonError(w, http.StatusNotFound, "Contest not found")
		return
	}

	if isUmbrella == 1 {
		jsonError(w, http.StatusBadRequest, "Multi-communal umbrella campaigns do not support queue redistribution.")
		return
	}

	// Enforce authentication & jury/organizer authorization
	currentUser := auth.GetUser(r.Context())
	if currentUser == nil {
		jsonError(w, http.StatusUnauthorized, "Authentication required to redistribute queues")
		return
	}
	if !h.isUserOrganizer(contestID, currentUser.UserID, currentUser.Role) {
		jsonError(w, http.StatusForbidden, "You do not have permissions to rebalance queues for this contest")
		return
	}

	rows, err := h.db.Query("SELECT id, submitter_id, COALESCE(assigned_to_id, 0) FROM articles WHERE contest_id = ? AND status = 'pending'", contestID)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to query pending articles")
		return
	}
	var items []balancer.ArticleItem
	for rows.Next() {
		var it balancer.ArticleItem
		// CurrentOwnerID lets the balancer keep articles with their
		// current jury when that jury is within its fair share.
		if err := rows.Scan(&it.ArticleID, &it.SubmitterID, &it.CurrentOwnerID); err == nil {
			items = append(items, it)
		}
	}
	rows.Close() // before balanceArticles writes (SQLite)

	var distributeJuryQueue int
	_ = h.db.QueryRow("SELECT COALESCE(distribute_jury_queue, 0) FROM contests WHERE id = ?", contestID).Scan(&distributeJuryQueue)

	if distributeJuryQueue == 1 {
		h.balanceArticles(contestID, items)
		jsonResponse(w, http.StatusOK, map[string]any{
			"message": "Queues redistributed equally among jury members",
			"moved":   len(items),
		})
	} else {
		// Only unjudged articles: the assignment of judged ones is the
		// history that jury stats count ("Assigned/Judged").
		if _, err := h.db.Exec("UPDATE articles SET assigned_to_id = NULL WHERE contest_id = ? AND status = 'pending'", contestID); err != nil {
			jsonError(w, http.StatusInternalServerError, "Failed to share the queues")
			return
		}
		jsonResponse(w, http.StatusOK, map[string]any{
			"message": "Queues shared successfully across all juries",
			"moved":   len(items),
		})
	}
}

func (h *Handler) GetStandings(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")

	var contestID int64
	var isUmbrella int
	var rankByWords, minWords, minBytes int
	err := h.db.QueryRow(`
		SELECT id, COALESCE(is_umbrella, 0), COALESCE(rank_by_words, 0), COALESCE(min_words, 0), COALESCE(min_bytes, 0)
		FROM contests WHERE code = ?
	`, code).Scan(&contestID, &isUmbrella, &rankByWords, &minWords, &minBytes)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Contest not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Database query error")
		return
	}

	wikiFilter := strings.TrimSpace(r.URL.Query().Get("wiki"))

	// A campaign filtered to one community ranks by that community edition's
	// own rule (e.g. bnwiki by words), not by the campaign's.
	if isUmbrella == 1 && wikiFilter != "" {
		var eRank, eWords, eBytes int
		if err := h.db.QueryRow(`
			SELECT COALESCE(rank_by_words, 0), COALESCE(min_words, 0), COALESCE(min_bytes, 0)
			FROM contests WHERE parent_contest_id = ? AND wiki_dbname = ? AND status != 'deleted'
			ORDER BY id LIMIT 1
		`, contestID, wikiFilter).Scan(&eRank, &eWords, &eBytes); err == nil {
			rankByWords, minWords, minBytes = eRank, eWords, eBytes
		}
	}

	orderClause := "ORDER BY accepted_count DESC, total_words DESC, total_bytes DESC"
	if rankByWords == 1 {
		orderClause = "ORDER BY total_words DESC, accepted_count DESC, total_bytes DESC"
	} else if minBytes > 0 && minWords == 0 {
		orderClause = "ORDER BY accepted_count DESC, total_bytes DESC, total_words DESC"
	}

	scope, scopeArgs, err := h.db.ContestScope(contestID)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to calculate standings")
		return
	}
	query := `
		SELECT u.wiki_username,
		       COALESCE(u.role, 'participant') as user_role,
		       COUNT(CASE WHEN a.status = 'accepted' THEN 1 END) as accepted_count,
		       COUNT(CASE WHEN a.status = 'pending' THEN 1 END) as pending_count,
		       COUNT(CASE WHEN a.status = 'rejected' THEN 1 END) as rejected_count,
		       COALESCE(SUM(CASE WHEN a.status = 'accepted' THEN a.word_count ELSE 0 END), 0) as total_words,
		       COALESCE(SUM(CASE WHEN a.status = 'accepted' THEN a.byte_count ELSE 0 END), 0) as total_bytes,
		       COUNT(a.id) as submitted_count,
		       COALESCE(SUM(a.word_count), 0) as submitted_words,
		       COALESCE(SUM(a.byte_count), 0) as submitted_bytes,
		       COALESCE(GROUP_CONCAT(DISTINCT c.wiki_dbname), '') as wikis_contributed
		FROM articles a
		JOIN contests c ON a.contest_id = c.id
		JOIN users u ON a.submitter_id = u.id
		WHERE a.contest_id IN (` + scope + `) AND a.status != 'validation_failed'
	`
	args := scopeArgs
	if wikiFilter != "" {
		query += " AND c.wiki_dbname = ?"
		args = append(args, wikiFilter)
	}
	// u.id is the final tiebreaker, so equal scores keep a stable order
	// (and the same rank as on the contest user profile page).
	query += `
		GROUP BY u.id
	` + "\n\t\t" + orderClause + ", u.id ASC\n"
	rows, err := h.db.Query(query, args...)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to calculate standings")
		return
	}
	defer rows.Close()

	var standings []models.StandingEntry
	rank := 1
	for rows.Next() {
		var s models.StandingEntry
		var wikisStr, dbRole string
		s.Rank = rank
		err := rows.Scan(
			&s.Username, &dbRole, &s.AcceptedCount, &s.PendingCount, &s.RejectedCount,
			&s.TotalWords, &s.TotalBytes, &s.SubmittedCount, &s.SubmittedWords, &s.SubmittedBytes,
			&wikisStr,
		)
		if err != nil {
			continue
		}
		if strings.EqualFold(s.Username, h.cfg.OwnerUsername) {
			s.Role = "owner"
		} else if dbRole == "admin" || dbRole == "steward" {
			s.Role = "admin"
		} else if isAdmin, cached := mwclient.IsCachedAdmin(s.Username); cached && isAdmin {
			s.Role = "admin"
		} else {
			s.Role = "participant"
		}
		if wikisStr != "" {
			s.WikisContributed = strings.Split(wikisStr, ",")
		}
		standings = append(standings, s)
		rank++
	}

	if standings == nil {
		standings = []models.StandingEntry{}
	}
	jsonResponse(w, http.StatusOK, standings)
}

// -------------------------------------------------------------
// User Profiles (Global & Contest-Based)
// -------------------------------------------------------------

func (h *Handler) GetUserGlobalProfile(w http.ResponseWriter, r *http.Request) {
	username := chi.URLParam(r, "username")

	var userID int64
	var role string
	var dbUsername string
	err := h.db.QueryRow(`
		SELECT id, wiki_username, role 
		FROM users 
		WHERE LOWER(wiki_username) = LOWER(?)
	`, username).Scan(&userID, &dbUsername, &role)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "User not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to query user")
		return
	}

	if strings.EqualFold(dbUsername, h.cfg.OwnerUsername) {
		role = "owner"
	} else if role != "owner" && role != "admin" {
		if hasAdmin, err := mwclient.CheckIsAdminOnAnyWiki(dbUsername); err == nil && hasAdmin {
			role = "admin"
			_, _ = h.db.Exec("UPDATE users SET role = 'admin' WHERE id = ?", userID)
		}
	}

	// 1. Participated Contests & Articles
	partQuery := `
		SELECT c.code, c.name, c.start_date, c.end_date, c.wiki_url, c.wiki_dbname,
		       a.id, a.title, a.status, COALESCE(a.validation_error, ''), a.word_count, a.byte_count,
		       COALESCE(a.wiki_creator, ''), a.wiki_creation_date, a.submitted_at
		FROM articles a
		JOIN contests c ON a.contest_id = c.id
		WHERE a.submitter_id = ? AND a.status != 'validation_failed'
		ORDER BY c.id DESC, a.submitted_at DESC
	`
	rows, err := h.db.Query(partQuery, userID)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to query user participations")
		return
	}
	defer rows.Close()

	contestMap := make(map[string]*models.GlobalProfileParticipatedContest)
	var contestOrder []string

	for rows.Next() {
		var code, name, wikiURL, wikiDbName string
		var startDate, endDate *time.Time
		var art models.GlobalProfileContestArticle
		if err := rows.Scan(
			&code, &name, &startDate, &endDate, &wikiURL, &wikiDbName,
			&art.ID, &art.Title, &art.Status, &art.ValidationError,
			&art.WordCount, &art.ByteCount, &art.WikiCreator,
			&art.WikiCreationDate, &art.SubmittedAt,
		); err != nil {
			continue
		}

		if _, exists := contestMap[code]; !exists {
			contestMap[code] = &models.GlobalProfileParticipatedContest{
				Code:       code,
				Name:       name,
				StartDate:  startDate,
				EndDate:    endDate,
				WikiURL:    wikiURL,
				WikiDbName: wikiDbName,
				Articles:   []models.GlobalProfileContestArticle{},
			}
			contestOrder = append(contestOrder, code)
		}
		contestMap[code].Articles = append(contestMap[code].Articles, art)
	}

	participated := make([]models.GlobalProfileParticipatedContest, 0, len(contestOrder))
	for _, code := range contestOrder {
		participated = append(participated, *contestMap[code])
	}

	// 2. Judged & Organized Contests & Reviews
	judgedQuery := `
		SELECT c.id, c.code, c.name, c.start_date, c.end_date, c.wiki_url,
		       CASE 
		         WHEN c.created_by_id = ? THEN 'owner'
		         WHEN c.id IN (SELECT contest_id FROM contest_organizers WHERE user_id = ?) THEN 'organizer'
		         ELSE 'jury'
		       END as role_in_contest
		FROM contests c
		WHERE c.created_by_id = ?
		   OR c.id IN (SELECT contest_id FROM contest_organizers WHERE user_id = ?)
		   OR c.id IN (SELECT contest_id FROM contest_juries WHERE user_id = ?)
		   OR c.id IN (SELECT a.contest_id FROM articles a JOIN reviews r ON a.id = r.article_id WHERE r.reviewer_id = ?)
		ORDER BY c.id DESC
	`
	jRows, err := h.db.Query(judgedQuery, userID, userID, userID, userID, userID, userID)
	if err != nil {
		log.Printf("[GetUserGlobalProfile] judged query error: %v", err)
		jsonError(w, http.StatusInternalServerError, "Failed to query judged contests")
		return
	}
	defer jRows.Close()

	judged := make([]models.GlobalProfileJudgedContest, 0)
	for jRows.Next() {
		var cID int64
		var entry models.GlobalProfileJudgedContest
		if err := jRows.Scan(&cID, &entry.Code, &entry.Name, &entry.StartDate, &entry.EndDate, &entry.WikiURL, &entry.RoleInContest); err != nil {
			continue
		}

		// Fetch reviews given by this user in this contest
		rRows, err := h.db.Query(`
			SELECT a.title, COALESCE(su.wiki_username, ''), r.status, COALESCE(r.comment, ''), r.timestamp
			FROM reviews r
			JOIN articles a ON r.article_id = a.id
			LEFT JOIN users su ON a.submitter_id = su.id
			WHERE a.contest_id = ? AND r.reviewer_id = ?
			ORDER BY r.timestamp DESC
		`, cID, userID)
		if err == nil {
			stats := map[string]int{"total": 0, "accepted": 0, "rejected": 0, "skipped": 0}
			reviews := make([]models.GlobalProfileReview, 0)
			for rRows.Next() {
				var rev models.GlobalProfileReview
				if err := rRows.Scan(&rev.ArticleTitle, &rev.Submitter, &rev.Decision, &rev.Comment, &rev.ReviewedAt); err == nil {
					reviews = append(reviews, rev)
					stats["total"]++
					if _, ok := stats[rev.Decision]; ok {
						stats[rev.Decision]++
					}
				}
			}
			rRows.Close()
			entry.Reviews = reviews
			entry.Stats = stats
		} else {
			entry.Reviews = []models.GlobalProfileReview{}
			entry.Stats = map[string]int{"total": 0, "accepted": 0, "rejected": 0, "skipped": 0}
		}

		judged = append(judged, entry)
	}

	profile := models.GlobalUserProfile{
		Username:             dbUsername,
		Role:                 role,
		ParticipatedContests: participated,
		JudgedContests:       judged,
	}

	jsonResponse(w, http.StatusOK, profile)
}

func (h *Handler) GetContestUserProfile(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	username := chi.URLParam(r, "username")

	var contestID int64
	var contestName, wikiURL string
	var rankByWords, minWords, minBytes int
	err := h.db.QueryRow(`
		SELECT id, name, wiki_url, COALESCE(rank_by_words, 0), COALESCE(min_words, 0), COALESCE(min_bytes, 0)
		FROM contests 
		WHERE code = ?
	`, code).Scan(&contestID, &contestName, &wikiURL, &rankByWords, &minWords, &minBytes)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Contest not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to query contest")
		return
	}

	var userID int64
	var role string
	var dbUsername string
	err = h.db.QueryRow(`
		SELECT id, wiki_username, role 
		FROM users 
		WHERE LOWER(wiki_username) = LOWER(?)
	`, username).Scan(&userID, &dbUsername, &role)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "User not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to query user")
		return
	}

	if strings.EqualFold(dbUsername, h.cfg.OwnerUsername) {
		role = "owner"
	} else if role != "owner" && role != "admin" {
		if hasAdmin, err := mwclient.CheckIsAdminOnAnyWiki(dbUsername); err == nil && hasAdmin {
			role = "admin"
			_, _ = h.db.Exec("UPDATE users SET role = 'admin' WHERE id = ?", userID)
		}
	}

	limit := 100
	if lStr := r.URL.Query().Get("limit"); lStr != "" {
		if parsed, err := strconv.Atoi(lStr); err == nil && parsed > 0 && parsed <= 500 {
			limit = parsed
		} else if lStr == "all" {
			limit = 50000
		}
	}
	beforeID := int64(0)
	if bStr := r.URL.Query().Get("before_id"); bStr != "" {
		if parsed, err := strconv.ParseInt(bStr, 10, 64); err == nil && parsed > 0 {
			beforeID = parsed
		}
	}

	// A campaign's profile covers its live editions too (AGENTS.md 5.N); for
	// a plain contest the parent_contest_id branch matches nothing.
	scope, scopeArgs, err := h.db.ContestScope(contestID)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to query submissions")
		return
	}
	inContest := "a.contest_id IN (" + scope + ")"

	// 1. Fetch user submissions in this contest (keyset limited for fast sub-millisecond SSR payload)
	subQuery := `
		SELECT a.id, a.title, a.status, COALESCE(a.validation_error, ''),
		       a.word_count, a.byte_count, a.submitted_at,
		       COALESCE(a.re_review_requested, 0), COALESCE(a.re_review_note, ''), a.re_reviewed_at
		FROM articles a
		WHERE ` + inContest + ` AND a.submitter_id = ? AND a.status != 'validation_failed'
	`
	subArgs := append(scopeArgs, userID)
	if beforeID > 0 {
		subQuery += " AND a.id < ?"
		subArgs = append(subArgs, beforeID)
	}
	subQuery += " ORDER BY a.id DESC LIMIT ?"
	subArgs = append(subArgs, limit)

	rows, err := h.db.Query(subQuery, subArgs...)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to query submissions")
		return
	}
	defer rows.Close()

	submissions := make([]models.ContestUserSubmission, 0)
	subIndexMap := make(map[int64]int)
	for rows.Next() {
		var sub models.ContestUserSubmission
		var reReviewReqInt int
		var reReviewNoteStr sql.NullString
		var reReviewedAt sql.NullTime
		if err := rows.Scan(
			&sub.ID, &sub.Title, &sub.Status, &sub.ValidationError,
			&sub.WordCount, &sub.ByteCount, &sub.SubmittedAt,
			&reReviewReqInt, &reReviewNoteStr, &reReviewedAt,
		); err != nil {
			continue
		}
		sub.ReReviewRequested = reReviewReqInt == 1
		if reReviewNoteStr.Valid {
			sub.ReReviewNote = reReviewNoteStr.String
		}
		if reReviewedAt.Valid {
			sub.ReReviewedAt = &reReviewedAt.Time
		}
		sub.Reviews = make([]models.ContestUserSubmissionReview, 0)
		subIndexMap[sub.ID] = len(submissions)
		submissions = append(submissions, sub)
	}

	// Fetch all reviews for this user's submissions in ONE indexed batch query instead of N+1 loop
	if len(submissions) > 0 {
		reviewsQuery := `
			SELECT r.article_id, COALESCE(ju.wiki_username, 'Jury'), r.status, COALESCE(r.comment, ''), r.timestamp
			FROM reviews r
			JOIN articles a ON r.article_id = a.id
			LEFT JOIN users ju ON r.reviewer_id = ju.id
			WHERE ` + inContest + ` AND a.submitter_id = ?
			ORDER BY r.timestamp DESC
		`
		rRows, err := h.db.Query(reviewsQuery, append(scopeArgs, userID)...)
		if err == nil {
			for rRows.Next() {
				var articleID int64
				var rev models.ContestUserSubmissionReview
				if err := rRows.Scan(&articleID, &rev.Jury, &rev.Decision, &rev.Comment, &rev.ReviewedAt); err == nil {
					if idx, ok := subIndexMap[articleID]; ok {
						submissions[idx].Reviews = append(submissions[idx].Reviews, rev)
					}
				}
			}
			rRows.Close()
		}
	}

	// 2. Fetch reviews conducted by this user in this contest
	revQuery := `
		SELECT a.title, COALESCE(su.wiki_username, ''), r.status, COALESCE(r.comment, ''), r.timestamp
		FROM reviews r
		JOIN articles a ON r.article_id = a.id
		LEFT JOIN users su ON a.submitter_id = su.id
		WHERE ` + inContest + ` AND r.reviewer_id = ?
		ORDER BY r.timestamp DESC
	`
	revRows, err := h.db.Query(revQuery, append(scopeArgs, userID)...)
	reviews := make([]models.GlobalProfileReview, 0)
	if err == nil {
		for revRows.Next() {
			var rev models.GlobalProfileReview
			if err := revRows.Scan(&rev.ArticleTitle, &rev.Submitter, &rev.Decision, &rev.Comment, &rev.ReviewedAt); err == nil {
				reviews = append(reviews, rev)
			}
		}
		revRows.Close()
	}

	// 3. Calculate standing for this user in this contest
	orderClause := "ORDER BY accepted_count DESC, total_words DESC, total_bytes DESC"
	if rankByWords == 1 {
		orderClause = "ORDER BY total_words DESC, accepted_count DESC, total_bytes DESC"
	} else if minBytes > 0 && minWords == 0 {
		orderClause = "ORDER BY accepted_count DESC, total_bytes DESC, total_words DESC"
	}

	var standing *models.StandingEntry
	standingsQuery := `
		SELECT u.wiki_username,
		       COUNT(CASE WHEN a.status = 'accepted' THEN 1 END) as accepted_count,
		       COUNT(CASE WHEN a.status = 'pending' THEN 1 END) as pending_count,
		       COUNT(CASE WHEN a.status = 'rejected' THEN 1 END) as rejected_count,
		       COALESCE(SUM(CASE WHEN a.status = 'accepted' THEN a.word_count ELSE 0 END), 0) as total_words,
		       COALESCE(SUM(CASE WHEN a.status = 'accepted' THEN a.byte_count ELSE 0 END), 0) as total_bytes,
		       COUNT(a.id) as submitted_count,
		       COALESCE(SUM(a.word_count), 0) as submitted_words,
		       COALESCE(SUM(a.byte_count), 0) as submitted_bytes
		FROM articles a
		JOIN users u ON a.submitter_id = u.id
		WHERE ` + inContest + ` AND a.status != 'validation_failed'
		GROUP BY u.id
	` + "\n\t\t" + orderClause + ", u.id ASC" // same rows and order as GetStandings
	stRows, err := h.db.Query(standingsQuery, scopeArgs...)
	if err == nil {
		rank := 1
		for stRows.Next() {
			var s models.StandingEntry
			s.Rank = rank
			if err := stRows.Scan(
				&s.Username, &s.AcceptedCount, &s.PendingCount, &s.RejectedCount,
				&s.TotalWords, &s.TotalBytes, &s.SubmittedCount, &s.SubmittedWords, &s.SubmittedBytes,
			); err == nil {
				if strings.EqualFold(s.Username, dbUsername) {
					standing = &s
					break
				}
			}
			rank++
		}
		stRows.Close()
	}

	var contestOrgCount, contestJuryCount int
	_ = h.db.QueryRow(`
		SELECT COUNT(1) FROM (
			SELECT 1 FROM contest_organizers WHERE contest_id = ? AND user_id = ?
			UNION
			SELECT 1 FROM contest_organizers co JOIN contests sub ON sub.parent_contest_id = co.contest_id WHERE sub.id = ? AND co.user_id = ?
		) AS t
	`, contestID, userID, contestID, userID).Scan(&contestOrgCount)
	_ = h.db.QueryRow(`
		SELECT COUNT(1) FROM (
			SELECT 1 FROM contest_juries WHERE contest_id = ? AND user_id = ?
			UNION
			SELECT 1 FROM contest_juries cj JOIN contests sub ON sub.parent_contest_id = cj.contest_id WHERE sub.id = ? AND cj.user_id = ?
		) AS t
	`, contestID, userID, contestID, userID).Scan(&contestJuryCount)

	profile := models.ContestUserProfile{
		Username:           dbUsername,
		Role:               role,
		IsContestOrganizer: contestOrgCount > 0,
		IsContestJury:      contestJuryCount > 0,
		ContestCode:        code,
		ContestName:        contestName,
		WikiURL:            wikiURL,
		RankByWords:        rankByWords == 1,
		MinWords:           minWords,
		MinBytes:           minBytes,
		Standing:           standing,
		Submissions:        submissions,
		Reviews:            reviews,
	}

	jsonResponse(w, http.StatusOK, profile)
}

// SuggestUsers returns Wikimedia username suggestions for autocomplete.
func (h *Handler) SuggestUsers(w http.ResponseWriter, r *http.Request) {
	prefix := strings.TrimSpace(r.URL.Query().Get("q"))
	if prefix == "" {
		jsonResponse(w, http.StatusOK, []string{})
		return
	}

	wikiURL := strings.TrimSpace(r.URL.Query().Get("wiki"))
	if wikiURL == "" {
		wikiURL = "https://meta.wikimedia.org"
	}

	seen := make(map[string]bool)
	var result []string

	// 1. Local users from database
	rows, err := h.db.Query("SELECT wiki_username FROM users WHERE LOWER(wiki_username) LIKE LOWER(?) LIMIT 8", prefix+"%")
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var u string
			if err := rows.Scan(&u); err == nil && !seen[u] {
				seen[u] = true
				result = append(result, u)
			}
		}
	}

	// 2. Remote users from MediaWiki Action API
	remote, err := mwclient.FetchUserSuggestions(wikiURL, prefix)
	if err == nil {
		for _, u := range remote {
			if !seen[u] {
				seen[u] = true
				result = append(result, u)
			}
		}
	}

	if result == nil {
		result = []string{}
	}
	jsonResponse(w, http.StatusOK, result)
}

// -------------------------------------------------------------
// Admin & Platform Management Endpoints
// -------------------------------------------------------------

func (h *Handler) GetAdminOverview(w http.ResponseWriter, r *http.Request) {
	currentUser := auth.GetUser(r.Context())
	if !h.isPlatformAdminOrOwner(currentUser) {
		jsonError(w, http.StatusForbidden, "Access denied: Admin or Owner privileges required")
		return
	}

	var overview models.AdminOverview
	_ = h.db.QueryRow("SELECT COUNT(*) FROM contests WHERE parent_contest_id IS NULL AND is_draft = 0 AND status != 'deleted'").Scan(&overview.TotalContests)
	_ = h.db.QueryRow("SELECT COUNT(*) FROM contests WHERE parent_contest_id IS NULL AND is_draft = 0 AND status = 'pending_approval'").Scan(&overview.PendingContests)
	_ = h.db.QueryRow("SELECT COUNT(*) FROM contests WHERE parent_contest_id IS NULL AND is_draft = 0 AND status = 'active'").Scan(&overview.ActiveContests)
	_ = h.db.QueryRow("SELECT COUNT(*) FROM contests WHERE parent_contest_id IS NULL AND is_draft = 0 AND status = 'ended'").Scan(&overview.EndedContests)
	_ = h.db.QueryRow("SELECT COUNT(*) FROM articles").Scan(&overview.TotalArticles)
	_ = h.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&overview.TotalUsers)

	jsonResponse(w, http.StatusOK, overview)
}

func (h *Handler) GetAdminContests(w http.ResponseWriter, r *http.Request) {
	currentUser := auth.GetUser(r.Context())
	if !h.isPlatformAdminOrOwner(currentUser) {
		jsonError(w, http.StatusForbidden, "Access denied: Admin or Owner privileges required")
		return
	}

	statusFilter := r.URL.Query().Get("status")

	query := `
		SELECT c.id, c.code, c.name, c.description, c.wiki_dbname, c.wiki_url, c.wiki_lang, COALESCE(c.onwiki_page_url, '') as onwiki_page_url,
		       c.start_date, c.end_date, c.status, c.is_draft,
		       COALESCE(c.is_umbrella, 0) as is_umbrella,
		       c.parent_contest_id,
		       (SELECT COUNT(*) FROM contests sub WHERE sub.parent_contest_id = c.id AND sub.status != 'deleted') as sub_contest_count,
		       -- Indexed per-contest subqueries (see ListContests); a campaign
		       -- counts all of its editions here, deleted ones included, as before.
		       (SELECT COUNT(*) FROM articles a WHERE a.contest_id = c.id)
		         + CASE WHEN c.is_umbrella = 1 THEN (SELECT COUNT(*) FROM articles a JOIN contests s ON s.id = a.contest_id
		                                             WHERE s.parent_contest_id = c.id) ELSE 0 END as total_articles,
		       (SELECT COUNT(*) FROM articles a WHERE a.contest_id = c.id AND a.status = 'accepted')
		         + CASE WHEN c.is_umbrella = 1 THEN (SELECT COUNT(*) FROM articles a JOIN contests s ON s.id = a.contest_id
		                                             WHERE s.parent_contest_id = c.id AND a.status = 'accepted') ELSE 0 END as accepted_articles,
		       (SELECT COUNT(DISTINCT cj.user_id) FROM contest_juries cj WHERE cj.contest_id = c.id) as total_juries,
		       COALESCE(u.wiki_username, '') as created_by_username,
		       c.created_at
		FROM contests c
		LEFT JOIN users u ON c.created_by_id = u.id
		WHERE c.parent_contest_id IS NULL AND c.is_draft = 0
	`
	var args []any
	if statusFilter != "" && statusFilter != "all" {
		query += " AND c.status = ?"
		args = append(args, statusFilter)
	}
	query += `
		ORDER BY CASE WHEN c.status = 'pending_approval' THEN 0 ELSE 1 END, c.created_at DESC
	`

	rows, err := h.db.Query(query, args...)
	if err != nil {
		log.Printf("[GetAdminContests] Query error: %v", err)
		jsonError(w, http.StatusInternalServerError, "Failed to fetch admin contests")
		return
	}
	defer rows.Close()

	var contests []models.Contest
	for rows.Next() {
		var c models.Contest
		var isUmbrellaInt int
		err := rows.Scan(
			&c.ID, &c.Code, &c.Name, &c.Description, &c.WikiDbName, &c.WikiURL, &c.WikiLang, &c.OnwikiPageURL,
			&c.StartDate, &c.EndDate, &c.Status, &c.IsDraft,
			&isUmbrellaInt, &c.ParentContestID, &c.SubContestCount,
			&c.TotalArticles, &c.AcceptedArticles, &c.TotalJuries,
			&c.CreatedByUsername, &c.CreatedAt,
		)
		if err != nil {
			log.Printf("[GetAdminContests] Scan error: %v", err)
			continue
		}
		c.IsUmbrella = isUmbrellaInt == 1
		contests = append(contests, c)
	}
	if contests == nil {
		contests = []models.Contest{}
	}
	jsonResponse(w, http.StatusOK, contests)
}

func (h *Handler) ApproveContest(w http.ResponseWriter, r *http.Request) {
	currentUser := auth.GetUser(r.Context())
	if !h.isPlatformAdminOrOwner(currentUser) {
		jsonError(w, http.StatusForbidden, "Access denied: Admin or Owner privileges required")
		return
	}

	code := chi.URLParam(r, "code")
	if code == "" {
		jsonError(w, http.StatusBadRequest, "Contest code required")
		return
	}

	var contestID int64
	var createdByID *int64
	var contestName string
	err := h.db.QueryRow("SELECT id, created_by_id, name FROM contests WHERE code = ?", code).Scan(&contestID, &createdByID, &contestName)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Contest not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Database error")
		return
	}

	tx, err := h.db.Begin()
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Transaction error")
		return
	}
	defer tx.Rollback()

	_, err = tx.Exec("UPDATE contests SET status = 'active' WHERE id = ?", contestID)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to approve contest")
		return
	}
	// Only editions waiting with the campaign; linked contests keep their own status.
	_, _ = tx.Exec("UPDATE contests SET status = 'active' WHERE parent_contest_id = ? AND status = 'pending_approval'", contestID)

	if err := tx.Commit(); err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to commit approval")
		return
	}

	if createdByID != nil && *createdByID > 0 {
		h.createNotification(
			*createdByID,
			contestID,
			nil,
			"contest_approved",
			fmt.Sprintf("Contest approved: %s", contestName),
			fmt.Sprintf("Your contest '%s' has been approved and is now live.", contestName),
			fmt.Sprintf("/contests/%s", code),
		)
	}

	log.Printf("[ApproveContest] Contest %s (ID: %d) approved by %s", code, contestID, currentUser.WikiUsername)
	jsonResponse(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"message": "Contest approved successfully",
	})
}

type RejectContestRequest struct {
	Reason string `json:"reason"`
}

func (h *Handler) RejectContest(w http.ResponseWriter, r *http.Request) {
	currentUser := auth.GetUser(r.Context())
	if !h.isPlatformAdminOrOwner(currentUser) {
		jsonError(w, http.StatusForbidden, "Access denied: Admin or Owner privileges required")
		return
	}

	code := chi.URLParam(r, "code")
	if code == "" {
		jsonError(w, http.StatusBadRequest, "Contest code required")
		return
	}

	var req RejectContestRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	rejectionReason := strings.TrimSpace(req.Reason)

	var contestID int64
	var createdByID *int64
	var contestName string
	err := h.db.QueryRow("SELECT id, created_by_id, name FROM contests WHERE code = ?", code).Scan(&contestID, &createdByID, &contestName)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Contest not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Database error")
		return
	}

	tx, err := h.db.Begin()
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Transaction error")
		return
	}
	defer tx.Rollback()

	_, err = tx.Exec("UPDATE contests SET status = 'rejected' WHERE id = ?", contestID)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to reject contest")
		return
	}
	_, _ = tx.Exec("UPDATE contests SET status = 'rejected' WHERE parent_contest_id = ? AND status = 'pending_approval'", contestID)

	if err := tx.Commit(); err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to commit rejection")
		return
	}

	if createdByID != nil && *createdByID > 0 {
		h.createNotification(
			*createdByID,
			contestID,
			nil,
			"contest_rejected",
			fmt.Sprintf("Contest rejected: %s", contestName),
			rejectionReason,
			fmt.Sprintf("/contests/%s", code),
		)
	}

	log.Printf("[RejectContest] Contest %s (ID: %d) rejected by %s, reason: %s", code, contestID, currentUser.WikiUsername, rejectionReason)
	jsonResponse(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"message": "Contest rejected",
	})
}

func (h *Handler) DeleteContest(w http.ResponseWriter, r *http.Request) {
	currentUser := auth.GetUser(r.Context())
	if currentUser == nil || currentUser.UserID <= 0 {
		jsonError(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	code := chi.URLParam(r, "code")
	if code == "" {
		jsonError(w, http.StatusBadRequest, "Contest code required")
		return
	}

	var contestID int64
	var createdByID *int64
	var contestName string
	err := h.db.QueryRow("SELECT id, created_by_id, name FROM contests WHERE code = ?", code).Scan(&contestID, &createdByID, &contestName)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Contest not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Database error")
		return
	}

	isOwner := h.isPlatformOwner(currentUser)
	isCreator := createdByID != nil && *createdByID == currentUser.UserID

	// (This was a hand-written query on users.username, a column that
	// does not exist, so it always errored and co-organizers got 403.)
	isOrganizer := h.isUserOrganizer(contestID, currentUser.UserID, currentUser.Role)

	if !isOwner && !isCreator && !isOrganizer {
		jsonError(w, http.StatusForbidden, "Permission denied: Only the platform owner and contest organizers can delete this contest")
		return
	}

	// Soft-delete: mark contest and sub-contests as 'deleted' without wiping articles, reviews, or jobs
	// Remember each contest's status so a restore cannot turn a contest
	// that was awaiting approval (or rejected) into a live one.
	_, err = h.db.Exec(`
		UPDATE contests SET pre_delete_status = status, status = 'deleted'
		WHERE (id = ? OR parent_contest_id = ?) AND status != 'deleted'
	`, contestID, contestID)
	if err != nil {
		log.Printf("[DeleteContest] Error soft-deleting contest %s (%d): %v", code, contestID, err)
		jsonError(w, http.StatusInternalServerError, "Failed to delete contest")
		return
	}

	log.Printf("[DeleteContest] Contest %s ('%s', ID: %d) soft-deleted by %s", code, contestName, contestID, currentUser.WikiUsername)
	jsonResponse(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"message": fmt.Sprintf("Contest '%s' deleted successfully", contestName),
	})
}

// RestoreContest restores a soft-deleted contest back to active or ended.
func (h *Handler) RestoreContest(w http.ResponseWriter, r *http.Request) {
	currentUser := auth.GetUser(r.Context())
	if currentUser == nil || currentUser.UserID <= 0 {
		jsonError(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	code := chi.URLParam(r, "code")
	if code == "" {
		jsonError(w, http.StatusBadRequest, "Contest code required")
		return
	}

	var contestID int64
	var createdByID *int64
	var contestName string
	err := h.db.QueryRow("SELECT id, created_by_id, name FROM contests WHERE code = ?", code).Scan(&contestID, &createdByID, &contestName)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Contest not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Database error")
		return
	}

	isAdminOrOwner := h.isPlatformAdminOrOwner(currentUser)
	isCreator := createdByID != nil && *createdByID == currentUser.UserID

	if !isAdminOrOwner && !isCreator {
		jsonError(w, http.StatusForbidden, "You do not have permission to restore this contest")
		return
	}

	// Restore: if past end_date, set to 'ended', otherwise 'active'
	// Restore to the status it had before deletion; contests deleted
	// before that was recorded fall back to ended/active by end date.
	_, err = h.db.Exec(`
		UPDATE contests
		SET status = CASE
				WHEN pre_delete_status IS NOT NULL AND pre_delete_status != '' AND pre_delete_status != 'deleted' THEN pre_delete_status
				WHEN end_date < CURRENT_TIMESTAMP THEN 'ended'
				ELSE 'active'
			END,
			pre_delete_status = NULL
		WHERE (id = ? OR parent_contest_id = ?) AND status = 'deleted'
	`, contestID, contestID)
	if err != nil {
		log.Printf("[RestoreContest] Error restoring contest %s (%d): %v", code, contestID, err)
		jsonError(w, http.StatusInternalServerError, "Failed to restore contest")
		return
	}

	log.Printf("[RestoreContest] Contest %s ('%s', ID: %d) restored by %s", code, contestName, contestID, currentUser.WikiUsername)
	jsonResponse(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"message": fmt.Sprintf("Contest '%s' restored successfully", contestName),
	})
}

// GetTalkQueue returns the status counts and recent jobs of the talk page queue for a contest.
func (h *Handler) GetTalkQueue(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")

	var contestID int64
	var addTalkTemplate int
	var talkTemplateName string
	err := h.db.QueryRow(`
		SELECT id, add_talk_template, COALESCE(talk_template_name, '')
		FROM contests WHERE code = ?
	`, code).Scan(&contestID, &addTalkTemplate, &talkTemplateName)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Contest not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Database query error")
		return
	}

	// 1. Get status counts
	rows, err := h.db.Query(`
		SELECT status, COUNT(*)
		FROM talk_page_jobs
		WHERE contest_id = ?
		GROUP BY status
	`, contestID)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to query queue counts")
		return
	}
	defer rows.Close()

	counts := map[string]int{
		"queued":     0,
		"processing": 0,
		"done":       0,
		"failed":     0,
		"total":      0,
	}

	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err == nil {
			counts[status] = count
			counts["total"] += count
		}
	}

	// 2. Get recent jobs (up to 30)
	jobRows, err := h.db.Query(`
		SELECT id, article_id, title, status, attempts, COALESCE(error, ''), created_at, processed_at
		FROM talk_page_jobs
		WHERE contest_id = ?
		ORDER BY id DESC
		LIMIT 30
	`, contestID)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to query queue jobs")
		return
	}
	defer jobRows.Close()

	var jobs []models.TalkPageJob
	for jobRows.Next() {
		var j models.TalkPageJob
		j.ContestID = contestID
		if err := jobRows.Scan(&j.ID, &j.ArticleID, &j.Title, &j.Status, &j.Attempts, &j.Error, &j.CreatedAt, &j.ProcessedAt); err == nil {
			jobs = append(jobs, j)
		}
	}

	// 3. Check the OAuth tokens of the users the queued jobs will edit
	// as (the user who requested each job, else its submitter; see
	// worker.processNextJob). The contest creator's token says nothing
	// about whether the queue can drain. auth_valid is false if any of
	// them has no token, or an expired token with no refresh token.
	authValid := true
	tokenRows, tokenErr := h.db.Query(`
		SELECT DISTINCT COALESCE(u.oauth_access_token, ''), COALESCE(u.oauth_refresh_token, '')
		FROM talk_page_jobs q
		JOIN articles a ON q.article_id = a.id
		LEFT JOIN users u ON u.id = COALESCE(q.requested_by_id, a.submitter_id)
		WHERE q.contest_id = ? AND q.status IN ('queued', 'processing')
	`, contestID)
	if tokenErr == nil {
		defer tokenRows.Close()
		for tokenRows.Next() {
			var token, refreshToken string
			if err := tokenRows.Scan(&token, &refreshToken); err != nil {
				continue
			}
			if token == "" || (mwclient.IsTokenExpired(token) && refreshToken == "") {
				authValid = false
				break
			}
		}
	}

	jsonResponse(w, http.StatusOK, map[string]any{
		"enabled":            addTalkTemplate == 1,
		"talk_template_name": talkTemplateName,
		"auth_valid":         authValid,
		"counts":             counts,
		"jobs":               jobs,
	})
}

// RetryTalkQueue resets failed talk page jobs to 'queued' so the background worker picks them up again.
func (h *Handler) RetryTalkQueue(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")

	var contestID int64
	err := h.db.QueryRow("SELECT id FROM contests WHERE code = ?", code).Scan(&contestID)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Contest not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Database query error")
		return
	}

	currentUser := auth.GetUser(r.Context())
	if currentUser == nil {
		jsonError(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	if !h.isUserOrganizer(contestID, currentUser.UserID, currentUser.Role) {
		jsonError(w, http.StatusForbidden, "Only organizers or juries can retry queue jobs")
		return
	}

	// Jobs that failed because their user's Wikimedia session expired
	// would fail again on retry, so the organizer retrying them takes
	// them over: their session is the one known to be live right now.
	_, _ = h.db.Exec(`
		UPDATE talk_page_jobs
		SET requested_by_id = ?
		WHERE contest_id = ? AND status IN ('failed', 'queued')
		  AND error LIKE '%Wikimedia OAuth session expired%'
	`, currentUser.UserID, contestID)

	// Reset failed or stuck jobs back to 'queued' with attempts reset to 0 and retry_after cleared.
	// 'processing' is left alone: the worker owns that job right now and
	// re-queues it itself if it was orphaned.
	res, err := h.db.Exec(`
		UPDATE talk_page_jobs
		SET status = 'queued', attempts = 0, error = '', retry_after = NULL
		WHERE contest_id = ? AND (status = 'failed' OR (status = 'queued' AND attempts > 0))
	`, contestID)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to retry jobs")
		return
	}

	affected, _ := res.RowsAffected()
	if h.talkQueue != nil {
		h.talkQueue.Notify()
	}

	jsonResponse(w, http.StatusOK, map[string]any{
		"message": fmt.Sprintf("Retried %d talk page job(s)", affected),
		"retried": affected,
	})
}

// EnqueueMissingTalkJobs enqueues all pending/accepted articles for this contest that do not already have a talk page job.
func (h *Handler) EnqueueMissingTalkJobs(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")

	var contestID int64
	var addTalkTemplate int
	var talkTemplateName string
	err := h.db.QueryRow(`
		SELECT id, add_talk_template, COALESCE(talk_template_name, '')
		FROM contests WHERE code = ?
	`, code).Scan(&contestID, &addTalkTemplate, &talkTemplateName)
	if err == sql.ErrNoRows {
		jsonError(w, http.StatusNotFound, "Contest not found")
		return
	} else if err != nil {
		jsonError(w, http.StatusInternalServerError, "Database query error")
		return
	}

	currentUser := auth.GetUser(r.Context())
	if currentUser == nil {
		jsonError(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	if !h.isUserOrganizer(contestID, currentUser.UserID, currentUser.Role) {
		jsonError(w, http.StatusForbidden, "Only organizers can enqueue talk page jobs")
		return
	}

	if addTalkTemplate == 0 || strings.TrimSpace(talkTemplateName) == "" {
		jsonError(w, http.StatusBadRequest, "Talk template is not enabled for this contest")
		return
	}

	// Insert all pending/accepted articles that are not yet in talk_page_jobs
	// The organizer who enqueues the jobs is the user they edit as.
	res, err := h.db.Exec(`
		INSERT INTO talk_page_jobs (contest_id, article_id, title, status, attempts, error, requested_by_id)
		SELECT a.contest_id, a.id, a.title, 'queued', 0, '', ?
		FROM articles a
		WHERE a.contest_id = ? 
		  AND a.status IN ('pending', 'accepted')
		  AND NOT EXISTS (
		      SELECT 1 FROM talk_page_jobs j
		      WHERE j.contest_id = a.contest_id AND j.article_id = a.id
		  )
	`, currentUser.UserID, contestID)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "Failed to enqueue missing articles")
		return
	}

	enqueued, _ := res.RowsAffected()
	if h.talkQueue != nil && enqueued > 0 {
		h.talkQueue.Notify()
	}

	jsonResponse(w, http.StatusOK, map[string]any{
		"message":  fmt.Sprintf("Enqueued %d missing article(s) to talk page queue", enqueued),
		"enqueued": enqueued,
	})
}

var (
	overviewCacheMu   sync.RWMutex
	overviewCacheData *models.PlatformOverview
	overviewCacheTime time.Time
)

// GetOverview returns platform-wide aggregated metrics, monthly momentum, and 30-day activity trend sparkline.
func (h *Handler) GetOverview(w http.ResponseWriter, r *http.Request) {
	overviewCacheMu.RLock()
	if overviewCacheData != nil && time.Since(overviewCacheTime) < 30*time.Second {
		cached := overviewCacheData
		overviewCacheMu.RUnlock()
		jsonResponse(w, http.StatusOK, cached)
		return
	}
	overviewCacheMu.RUnlock()

	overviewCacheMu.Lock()
	defer overviewCacheMu.Unlock()

	// Double-check after acquiring write lock
	if overviewCacheData != nil && time.Since(overviewCacheTime) < 30*time.Second {
		jsonResponse(w, http.StatusOK, overviewCacheData)
		return
	}

	var totals models.PlatformOverviewTotals
	_ = h.db.QueryRow(`
		SELECT 
			COALESCE(SUM(CASE WHEN status = 'accepted' THEN word_count ELSE 0 END), 0),
			COUNT(CASE WHEN status = 'accepted' THEN 1 END),
			COUNT(*),
			COUNT(DISTINCT submitter_id)
		FROM articles
	`).Scan(&totals.Words, &totals.Articles, &totals.Submissions, &totals.People)

	_ = h.db.QueryRow("SELECT COUNT(DISTINCT wiki_dbname) FROM contests WHERE is_draft = 0 AND status NOT IN ('deleted', 'pending_approval', 'rejected')").Scan(&totals.Wikis)
	_ = h.db.QueryRow("SELECT COUNT(*) FROM contests WHERE parent_contest_id IS NULL AND is_draft = 0 AND status NOT IN ('deleted', 'pending_approval', 'rejected')").Scan(&totals.Contests)

	now := time.Now().UTC()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	var month models.PlatformOverviewMonth
	_ = h.db.QueryRow(`
		SELECT 
			COUNT(*),
			COALESCE(SUM(CASE WHEN status = 'accepted' THEN word_count ELSE 0 END), 0),
			COUNT(DISTINCT submitter_id)
		FROM articles 
		WHERE submitted_at >= ?
	`, monthStart.Format("2006-01-02 15:04:05")).Scan(&month.Entries, &month.Words, &month.People)

	// Trend: past 30 days daily counts
	thirtyDaysAgo := now.AddDate(0, 0, -29)
	trendMap := make(map[string]int)
	trendRows, err := h.db.Query(`
		SELECT substr(submitted_at, 1, 10) as day, COUNT(*) 
		FROM articles 
		WHERE submitted_at >= ? 
		GROUP BY day
	`, thirtyDaysAgo.Format("2006-01-02"))
	if err == nil {
		for trendRows.Next() {
			var day string
			var cnt int
			if trendRows.Scan(&day, &cnt) == nil {
				trendMap[day] = cnt
			}
		}
		trendRows.Close()
	}

	trendList := make([]models.PlatformOverviewTrendItem, 30)
	for i := 0; i < 30; i++ {
		d := thirtyDaysAgo.AddDate(0, 0, i).Format("2006-01-02")
		trendList[i] = models.PlatformOverviewTrendItem{
			Date:  d,
			Count: trendMap[d],
		}
	}

	resp := &models.PlatformOverview{
		Totals: totals,
		Month:  month,
		Trend:  trendList,
	}

	overviewCacheData = resp
	overviewCacheTime = time.Now()

	jsonResponse(w, http.StatusOK, resp)
}

func jsonResponse(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func jsonError(w http.ResponseWriter, status int, message string) {
	jsonResponse(w, status, map[string]string{"error": message})
}

// LiveSession treats a session as logged out when its user no longer exists
// (merged into another row after a rename, see database.RenameUser) or has
// been renamed since it was issued: the JWT would otherwise keep writing
// under a deleted id or the old name. The cookie is cleared; the next login
// matches the account by its central id.
func (h *Handler) LiveSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c := auth.GetUser(r.Context()); c != nil {
			var name string
			err := h.db.QueryRow("SELECT wiki_username FROM users WHERE id = ?", c.UserID).Scan(&name)
			if err == sql.ErrNoRows || (err == nil && name != c.WikiUsername) {
				auth.ClearAuthCookie(w)
				r = r.WithContext(context.WithValue(r.Context(), auth.UserContextKey, nil))
			}
		}
		next.ServeHTTP(w, r)
	})
}

// HideDeletedContests answers 404 to GET requests for the sub-resources of
// a soft-deleted contest (/api/contests/{code}/articles, stats, standings,
// talk-queue, ...), except for platform admins/owners, who manage restores.
// GetContest itself already hides deleted contests. One check here instead
// of one in each of the ~20 read handlers.
func (h *Handler) HideDeletedContests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest, ok := strings.CutPrefix(r.URL.Path, "/api/contests/")
		if !ok {
			rest, ok = strings.CutPrefix(r.URL.Path, "/api/campaigns/")
		}
		code, sub, hasSub := strings.Cut(rest, "/")
		if r.Method == http.MethodGet && ok && hasSub && code != "" && sub != "" {
			// Status first: the admin check costs two queries and is only
			// needed for the rare deleted contest.
			var status string
			if h.db.QueryRow("SELECT status FROM contests WHERE code = ?", code).Scan(&status) == nil && status == "deleted" &&
				!h.isPlatformAdminOrOwner(auth.GetUser(r.Context())) {
				jsonError(w, http.StatusNotFound, "Contest not found")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// deleteArticleRows removes an article and everything that refers to it, in
// one transaction (MariaDB has no foreign keys, and SQLite's are off, so
// nothing cascades on its own).
func (h *Handler) deleteArticleRows(articleID int64) error {
	tx, err := h.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, table := range []string{"talk_page_jobs", "reviews", "article_messages", "notifications"} {
		if _, err := tx.Exec("DELETE FROM "+table+" WHERE article_id = ?", articleID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("DELETE FROM articles WHERE id = ?", articleID); err != nil {
		return err
	}
	return tx.Commit()
}

// tryLockArticle takes (or refreshes) the caller's 5-minute review lock in one
// conditional UPDATE, so two juries can never both hold it. It fails when
// another jury's lock is still live or the contest is soft-deleted.
func tryLockArticle(ex execer, articleID, userID int64) (bool, error) {
	now := time.Now().UTC()
	res, err := ex.Exec(`UPDATE articles SET locked_until = ?, locked_by_id = ?
		WHERE id = ? AND (locked_by_id IS NULL OR locked_by_id = ? OR locked_until IS NULL OR locked_until < ?)
		AND contest_id IN (SELECT id FROM contests WHERE status != 'deleted')`,
		now.Add(5*time.Minute).Format(time.DateTime), userID, articleID, userID, now.Format(time.DateTime))
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// isOwnArticle is the conflict-of-interest test: the user submitted the
// article or created it on-wiki.
func isOwnArticle(user *auth.Claims, submitterID int64, wikiCreator sql.NullString) bool {
	return user.UserID == submitterID ||
		(wikiCreator.Valid && strings.EqualFold(strings.TrimSpace(wikiCreator.String), strings.TrimSpace(user.WikiUsername)))
}

// localDay turns a UTC "YYYY-MM-DD HH:MM" prefix (either separator) into
// the date in loc. Anything shorter is taken as a date already.
// localWeekdayHour returns the weekday (0 = Sunday) and hour of a UTC
// "YYYY-MM-DD HH:MM" timestamp in loc.
func localWeekdayHour(utc string, loc *time.Location) (int, int, bool) {
	if len(utc) < 16 {
		return 0, 0, false
	}
	t, err := time.Parse("2006-01-02 15:04", utc[:10]+" "+utc[11:16])
	if err != nil {
		return 0, 0, false
	}
	t = t.In(loc)
	return int(t.Weekday()), t.Hour(), true
}

// wordHistogram buckets word counts (count -> articles) into at most about
// ten bands of a round width chosen from the 95th percentile, so one huge
// article does not flatten the chart; everything above goes in a last band
// with To = 0.
func wordHistogram(counts map[int]int) []models.ContestWordBucket {
	total, maxWC := 0, 0
	values := make([]int, 0, len(counts))
	for wc, n := range counts {
		total += n
		values = append(values, wc)
		maxWC = max(maxWC, wc)
	}
	if total == 0 {
		return []models.ContestWordBucket{}
	}
	slices.Sort(values)
	p95, seen := 0, 0
	for _, wc := range values {
		seen += counts[wc]
		if seen*100 >= total*95 {
			p95 = wc
			break
		}
	}
	width := 50
	for _, w := range []int{50, 100, 200, 250, 500, 1000, 2000, 2500, 5000, 10000, 20000, 50000} {
		width = w
		if (p95+1+w-1)/w <= 10 {
			break
		}
	}
	bands := max((p95+1+width-1)/width, 1)
	out := make([]models.ContestWordBucket, bands)
	for i := range out {
		out[i] = models.ContestWordBucket{From: i * width, To: (i + 1) * width}
	}
	if maxWC >= bands*width {
		out = append(out, models.ContestWordBucket{From: bands * width})
	}
	for wc, n := range counts {
		i := min(wc/width, len(out)-1)
		out[i].Count += n
	}
	return out
}

func localDay(utc string, loc *time.Location) string {
	if len(utc) < 16 {
		return utc[:min(len(utc), 10)]
	}
	t, err := time.Parse("2006-01-02 15:04", utc[:10]+" "+utc[11:16])
	if err != nil {
		return utc[:10]
	}
	return t.In(loc).Format("2006-01-02")
}

// undoReviewDecision removes the user's own review of an article (every
// review, for the platform owner). If a review was removed, the article
// takes the latest accept/reject decision still on record, or pending when
// none is left, so undoing never wipes a colleague's decision. It returns
// errNothingToUndo when the user has no review of the article, and otherwise
// the article's status afterwards.
func (h *Handler) undoReviewDecision(articleID, userID int64, allReviewers bool) (string, error) {
	res, err := h.db.Exec("DELETE FROM reviews WHERE article_id = ? AND (reviewer_id = ? OR ?)", articleID, userID, allReviewers)
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "", errNothingToUndo
	}
	// upsertReview keeps a jury's row id when it changes its decision, so
	// "latest" is by timestamp, then id.
	if _, err = h.db.Exec(`UPDATE articles SET status = COALESCE(
		(SELECT r.status FROM reviews r WHERE r.article_id = ? AND r.status IN ('accepted', 'rejected') ORDER BY r.timestamp DESC, r.id DESC LIMIT 1),
		'pending') WHERE id = ?`, articleID, articleID); err != nil {
		return "", err
	}
	var status string
	err = h.db.QueryRow("SELECT status FROM articles WHERE id = ?", articleID).Scan(&status)
	return status, err
}

var errNothingToUndo = errors.New("you have no decision on this article to undo")

// invalidWikiSettings checks a contest's wiki URL and talk templates before
// they are stored. The talk worker sends users' OAuth tokens to the wiki URL
// and prepends the templates under their names, so the URL must be a
// Wikimedia project and each template a single transclusion. An empty URL
// is allowed (the default wiki is used). Returns "" when both are fine.
func invalidWikiSettings(wikiURL, talkTemplates string) string {
	if strings.TrimSpace(wikiURL) != "" && !mwclient.IsWikimediaURL(wikiURL) {
		return fmt.Sprintf("Wiki URL %q is not a Wikimedia project (expected e.g. https://bn.wikipedia.org)", wikiURL)
	}
	if bad := worker.InvalidTalkTemplates(talkTemplates); len(bad) > 0 {
		return fmt.Sprintf("Talk page template %q must be a single template such as {{Name|param=value}}", bad[0])
	}
	return ""
}

// nullIfEmpty stores an empty string as NULL (unique columns allow many NULLs).
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
