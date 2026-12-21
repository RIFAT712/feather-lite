package mwclient

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"feather-backend/internal/config"
	"feather-backend/internal/wikitext"
)

const (
	WikimediaOAuthAuthorizeURL = "https://meta.wikimedia.org/w/rest.php/oauth2/authorize"
	WikimediaOAuthTokenURL     = "https://meta.wikimedia.org/w/rest.php/oauth2/access_token"
	WikimediaOAuthProfileURL   = "https://meta.wikimedia.org/w/rest.php/oauth2/resource/profile"
	DefaultUserAgent           = "FeatherContestTool/2.0 (Wikimedia Contest Engine; contact: r1f4t@toolforge.org)"
)

// wikimediaDomains are the registrable domains of the Wikimedia projects.
var wikimediaDomains = []string{
	"wikipedia.org", "wiktionary.org", "wikisource.org", "wikibooks.org",
	"wikiquote.org", "wikinews.org", "wikiversity.org", "wikivoyage.org",
	"wikimedia.org", "wikidata.org", "wikifunctions.org", "mediawiki.org",
}

// IsWikimediaURL reports whether raw is an https URL on a Wikimedia project
// host (e.g. https://bn.wikipedia.org). Contest wiki URLs must pass it:
// users' OAuth tokens are sent to them.
func IsWikimediaURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, d := range wikimediaDomains {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

// tokenHostAllowed guards every request that carries a user's OAuth token.
// Tests replace it to talk to an httptest server.
var tokenHostAllowed = IsWikimediaURL

// setBearer attaches the user's OAuth token, but only for a Wikimedia host.
func setBearer(req *http.Request, token string) error {
	if token == "" {
		return nil
	}
	if !tokenHostAllowed(req.URL.Scheme + "://" + req.URL.Host) {
		return fmt.Errorf("refusing to send an OAuth token to non-Wikimedia host %q", req.URL.Host)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	return nil
}

type UserProfile struct {
	Sub      string `json:"sub"`
	Username string `json:"username"`
	Email    string `json:"email"`
}

type PageInfo struct {
	Title        string    `json:"title"`
	Namespace    int       `json:"namespace"` // MediaWiki ns: 0 is an article
	Exists       bool      `json:"exists"`
	IsRedirect   bool      `json:"is_redirect"`
	IsDisambig   bool      `json:"is_disambig"`
	Creator      string    `json:"creator"`
	CreationDate time.Time `json:"creation_date"`
	ByteSize     int       `json:"byte_size"`
	WordCount    int       `json:"word_count"`
	RefCount     int       `json:"ref_count"`
}

var httpClient = &http.Client{
	Timeout: 20 * time.Second,
}

// -------------------------------------------------------------
// OAuth 2.0 Flow
// -------------------------------------------------------------

func GetAuthorizeURL(cfg *config.Config, state string) string {
	params := url.Values{}
	params.Set("client_id", cfg.WikimediaClientID)
	params.Set("response_type", "code")
	params.Set("redirect_uri", cfg.OAuthCallbackURL)
	params.Set("state", state)

	return fmt.Sprintf("%s?%s", WikimediaOAuthAuthorizeURL, params.Encode())
}

// IsTokenExpired checks whether a Wikimedia OAuth 2.0 JWT access token is expired or about to expire in the next 60s.
func IsTokenExpired(token string) bool {
	token = strings.TrimSpace(token)
	if token == "" {
		return true
	}
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return true
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		payloadBytes, err = base64.URLEncoding.DecodeString(parts[1])
		if err != nil {
			p := parts[1]
			if rem := len(p) % 4; rem != 0 {
				p += strings.Repeat("=", 4-rem)
			}
			payloadBytes, err = base64.StdEncoding.DecodeString(p)
			if err != nil {
				return true
			}
		}
	}
	var claims struct {
		Exp json.Number `json:"exp"`
	}
	decoder := json.NewDecoder(bytes.NewReader(payloadBytes))
	decoder.UseNumber()
	if err := decoder.Decode(&claims); err != nil {
		return true
	}
	expVal, err := claims.Exp.Float64()
	if err != nil || expVal == 0 {
		return true
	}
	return float64(time.Now().Unix()) >= (expVal - 60)
}

func ExchangeCodeForToken(cfg *config.Config, code string) (string, string, error) {
	data := url.Values{}
	data.Set("grant_type", "authorization_code")
	data.Set("client_id", cfg.WikimediaClientID)
	data.Set("client_secret", cfg.WikimediaClientSecret)
	data.Set("code", code)
	data.Set("redirect_uri", cfg.OAuthCallbackURL)

	req, err := http.NewRequest("POST", WikimediaOAuthTokenURL, strings.NewReader(data.Encode()))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", DefaultUserAgent)

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("token request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", "", fmt.Errorf("token endpoint returned HTTP %d: %s", resp.StatusCode, string(body))
	}

	var res struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		TokenType    string `json:"token_type"`
		ExpiresIn    int    `json:"expires_in"`
		Error        string `json:"error"`
		ErrorDesc    string `json:"error_description"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return "", "", fmt.Errorf("failed to parse token response: %w", err)
	}

	if res.Error != "" {
		return "", "", fmt.Errorf("oauth error: %s - %s", res.Error, res.ErrorDesc)
	}

	if res.AccessToken == "" {
		return "", "", errors.New("no access_token in response")
	}

	return res.AccessToken, res.RefreshToken, nil
}

// ErrRefreshTokenRejected is wrapped by RefreshAccessToken when the
// OAuth server answered and refused the refresh token itself (HTTP 400/
// 401 or an OAuth error such as invalid_grant), as opposed to a network
// failure. Such a token will never work again.
var ErrRefreshTokenRejected = errors.New("refresh token rejected")

// ErrCaptchaRequired: the wiki asked for a CAPTCHA, which Feather cannot
// answer. Retrying never helps. Normally the editor lacks the skipcaptcha
// right on that wiki (autoconfirmed/confirmed grant it).
var ErrCaptchaRequired = errors.New("mediawiki asked for a CAPTCHA, which Feather cannot answer")

func RefreshAccessToken(cfg *config.Config, refreshToken string) (string, string, error) {
	if strings.TrimSpace(refreshToken) == "" {
		return "", "", errors.New("empty refresh token")
	}
	data := url.Values{}
	data.Set("grant_type", "refresh_token")
	data.Set("client_id", cfg.WikimediaClientID)
	data.Set("client_secret", cfg.WikimediaClientSecret)
	data.Set("refresh_token", refreshToken)

	req, err := http.NewRequest("POST", WikimediaOAuthTokenURL, strings.NewReader(data.Encode()))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", DefaultUserAgent)

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("token refresh request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized {
			return "", "", fmt.Errorf("%w: token refresh endpoint returned HTTP %d: %s", ErrRefreshTokenRejected, resp.StatusCode, string(body))
		}
		return "", "", fmt.Errorf("token refresh endpoint returned HTTP %d: %s", resp.StatusCode, string(body))
	}

	var res struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		TokenType    string `json:"token_type"`
		ExpiresIn    int    `json:"expires_in"`
		Error        string `json:"error"`
		ErrorDesc    string `json:"error_description"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return "", "", fmt.Errorf("failed to parse refresh token response: %w", err)
	}

	if res.Error != "" {
		return "", "", fmt.Errorf("%w: oauth refresh error: %s - %s", ErrRefreshTokenRejected, res.Error, res.ErrorDesc)
	}

	if res.AccessToken == "" {
		return "", "", errors.New("no access_token in refresh response")
	}

	returnedRefresh := res.RefreshToken
	if returnedRefresh == "" {
		returnedRefresh = refreshToken
	}

	return res.AccessToken, returnedRefresh, nil
}

func FetchUserProfile(accessToken string) (*UserProfile, error) {
	req, err := http.NewRequest("GET", WikimediaOAuthProfileURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("User-Agent", DefaultUserAgent)

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("profile fetch request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("profile endpoint returned HTTP %d: %s", resp.StatusCode, string(body))
	}

	var profile UserProfile
	if err := json.NewDecoder(resp.Body).Decode(&profile); err != nil {
		return nil, fmt.Errorf("failed to parse profile response: %w", err)
	}

	return &profile, nil
}

// adminCacheTTL bounds how long a verified admin status is trusted, so rights
// granted or removed on the wikis are picked up without a restart.
const adminCacheTTL = time.Hour

type adminCacheEntry struct {
	isAdmin bool
	expires time.Time
}

var (
	adminStatusCache sync.Map // lowercased username -> adminCacheEntry
)

func loadCachedAdmin(clean string) (bool, bool) {
	val, ok := adminStatusCache.Load(clean)
	if !ok {
		return false, false
	}
	e := val.(adminCacheEntry)
	if time.Now().After(e.expires) {
		adminStatusCache.Delete(clean)
		return false, false
	}
	return e.isAdmin, true
}

// IsCachedAdmin returns true if the user is verified as an admin in memory cache.
func IsCachedAdmin(username string) (bool, bool) {
	clean := strings.ToLower(strings.TrimSpace(username))
	if clean == "" {
		return false, false
	}
	return loadCachedAdmin(clean)
}

// SetCachedAdmin stores admin verification status for a username.
func SetCachedAdmin(username string, isAdmin bool) {
	clean := strings.ToLower(strings.TrimSpace(username))
	if clean != "" {
		adminStatusCache.Store(clean, adminCacheEntry{isAdmin, time.Now().Add(adminCacheTTL)})
	}
}

// GetAllCachedAdmins returns a map of all usernames verified as admin in cache.
func GetAllCachedAdmins() map[string]bool {
	out := make(map[string]bool)
	now := time.Now()
	adminStatusCache.Range(func(key, value any) bool {
		if k, ok := key.(string); ok {
			if e, ok := value.(adminCacheEntry); ok && e.isAdmin && now.Before(e.expires) {
				out[k] = true
			}
		}
		return true
	})
	return out
}

// CheckIsAdminOnAnyWiki checks MediaWiki CentralAuth to verify if a user has sysop or higher rights on ANY Wikimedia wiki.
func CheckIsAdminOnAnyWiki(username string) (bool, error) {
	cleanName := strings.TrimSpace(username)
	if cleanName == "" {
		return false, nil
	}

	lower := strings.ToLower(cleanName)
	if isAdmin, ok := loadCachedAdmin(lower); ok {
		return isAdmin, nil
	}
	answered := false // at least one lookup got a usable answer

	elevatedGroups := map[string]bool{
		"sysop":                   true,
		"administrator":           true,
		"bureaucrat":              true,
		"bureaucrats":             true,
		"steward":                 true,
		"stewards":                true,
		"global-sysop":            true,
		"interface-admin":         true,
		"checkuser":               true,
		"suppress":                true,
		"oversight":               true,
		"global-interface-editor": true,
		"ombuds":                  true,
		"staff":                   true,
		"sysadmin":                true,
	}

	// 1. Primary check: Meta-Wiki CentralAuth globaluserinfo
	apiEndpoint := "https://meta.wikimedia.org/w/api.php"
	params := url.Values{}
	params.Set("action", "query")
	params.Set("meta", "globaluserinfo")
	params.Set("guiuser", cleanName)
	params.Set("guiprop", "groups|merged")
	params.Set("format", "json")
	params.Set("formatversion", "2")

	req, err := http.NewRequest("GET", fmt.Sprintf("%s?%s", apiEndpoint, params.Encode()), nil)
	if err == nil {
		req.Header.Set("User-Agent", DefaultUserAgent)
		resp, reqErr := httpClient.Do(req)
		if reqErr == nil && resp.StatusCode == http.StatusOK {
			var result struct {
				Query struct {
					GlobalUserInfo struct {
						ID     int64    `json:"id"`
						Name   string   `json:"name"`
						Groups []string `json:"groups"`
						Merged []struct {
							Wiki   string   `json:"wiki"`
							Groups []string `json:"groups"`
						} `json:"merged"`
					} `json:"globaluserinfo"`
				} `json:"query"`
				Error struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			if decodeErr := json.NewDecoder(resp.Body).Decode(&result); decodeErr == nil {
				resp.Body.Close()
				answered = result.Error.Code == ""

				// Check global rights
				for _, g := range result.Query.GlobalUserInfo.Groups {
					if elevatedGroups[strings.ToLower(strings.TrimSpace(g))] {
						SetCachedAdmin(lower, true)
						return true, nil
					}
				}

				// Check local rights across ANY merged wiki
				for _, m := range result.Query.GlobalUserInfo.Merged {
					for _, g := range m.Groups {
						if elevatedGroups[strings.ToLower(strings.TrimSpace(g))] {
							SetCachedAdmin(lower, true)
							return true, nil
						}
					}
				}
			} else {
				resp.Body.Close()
			}
		} else if resp != nil {
			resp.Body.Close()
		}
	}

	// 2. Secondary check: Direct local check on bnwiki (or metawiki) in case CentralAuth cache is lagging
	bnAPI := "https://bn.wikipedia.org/w/api.php"
	bnParams := url.Values{}
	bnParams.Set("action", "query")
	bnParams.Set("list", "users")
	bnParams.Set("ususers", cleanName)
	bnParams.Set("usprop", "groups")
	bnParams.Set("format", "json")
	bnParams.Set("formatversion", "2")

	bnReq, bnErr := http.NewRequest("GET", fmt.Sprintf("%s?%s", bnAPI, bnParams.Encode()), nil)
	if bnErr == nil {
		bnReq.Header.Set("User-Agent", DefaultUserAgent)
		bnResp, bnDoErr := httpClient.Do(bnReq)
		if bnDoErr == nil && bnResp.StatusCode == http.StatusOK {
			var bnRes struct {
				Query struct {
					Users []struct {
						Name   string   `json:"name"`
						Groups []string `json:"groups"`
					} `json:"users"`
				} `json:"query"`
				Error struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			if bnDecodeErr := json.NewDecoder(bnResp.Body).Decode(&bnRes); bnDecodeErr == nil {
				bnResp.Body.Close()
				answered = answered || bnRes.Error.Code == ""
				for _, u := range bnRes.Query.Users {
					for _, g := range u.Groups {
						if elevatedGroups[strings.ToLower(strings.TrimSpace(g))] {
							SetCachedAdmin(lower, true)
							return true, nil
						}
					}
				}
			} else {
				bnResp.Body.Close()
			}
		} else if bnResp != nil {
			bnResp.Body.Close()
		}
	}

	if !answered {
		// Don't cache a guess: the next call asks again.
		return false, fmt.Errorf("could not check admin rights for %q: both lookups failed", cleanName)
	}
	SetCachedAdmin(lower, false)
	return false, nil
}

// -------------------------------------------------------------
// Real MediaWiki Article Query & Verification (Concurrent Pool)
// -------------------------------------------------------------

type mwQueryResponse struct {
	Query struct {
		Pages []struct {
			PageID    int            `json:"pageid"`
			Ns        int            `json:"ns"`
			Title     string         `json:"title"`
			Missing   bool           `json:"missing"`
			Redirect  any            `json:"redirect"`
			Length    int            `json:"length"`
			Touched   string         `json:"touched"`
			PageProps map[string]any `json:"pageprops"`
			Revisions []struct {
				RevID     int64  `json:"revid"`
				User      string `json:"user"`
				Timestamp string `json:"timestamp"`
				Slots     struct {
					Main struct {
						Content string `json:"content"`
					} `json:"main"`
				} `json:"slots"`
			} `json:"revisions"`
		} `json:"pages"`
	} `json:"query"`
	Error struct {
		Code string `json:"code"`
		Info string `json:"info"`
	} `json:"error"`
}

// isRedirectField checks whether a MediaWiki API "redirect" field represents a true redirect.
// MediaWiki returns bool true in formatversion=2, but can return empty string "" in formatversion=1.
func isRedirectField(val any) bool {
	if val == nil {
		return false
	}
	switch v := val.(type) {
	case bool:
		return v
	case string:
		return v != "false" && v != "0"
	default:
		return true
	}
}

// isDisambigData inspects article title, MediaWiki pageprops, and Wikidata items to detect disambiguation pages.
func isDisambigData(title string, pageProps map[string]any) bool {
	if IsDisambigTitle(title) {
		return true
	}
	if pageProps != nil {
		if _, ok := pageProps["disambiguation"]; ok {
			return true
		}
		if _, ok := pageProps["disambig"]; ok {
			return true
		}
		if item, ok := pageProps["wikibase_item"].(string); ok {
			switch strings.ToUpper(strings.TrimSpace(item)) {
			case "Q4167410", "Q22808320", "Q21128613", "Q17379835":
				return true
			}
		}
		if desc, ok := pageProps["wikibase-shortdesc"].(string); ok {
			descLower := strings.ToLower(desc)
			if strings.Contains(descLower, "disambiguation") ||
				strings.Contains(descLower, "দ্ব্যর্থতা") ||
				strings.Contains(descLower, "topics referred to by the same term") {
				return true
			}
		}
	}
	return false
}

// FetchPageInfo queries a single page's first revision (original creator and
// creation date) and cleans its wikitext.
func FetchPageInfo(wikiURL string, title string) (*PageInfo, error) {
	info, _, err := fetchPageRevision(wikiURL, title, "newer")
	return info, err
}

// disambigTemplate matches a transclusion of a whole disambiguation template
// name ({{Disambig}}, {{dab|...}}, {{দ্ব্যর্থতা নিরসন}}), never a prefix such
// as enwiki's inline {{Disambiguation needed|...}}. The "disambiguation" page
// prop (isDisambigData) is the primary signal; this is the fallback.
var disambigTemplate = regexp.MustCompile(`(?i)\{\{\s*(?:[^{}|:]+:\s*)?(?:disambig|disambiguation|disamb|dab|দ্ব্যর্থতা|দ্ব্যর্থতা নিরসন)\s*(?:\||\}\})`)

// fetchPageRevision reads one revision of title: the first (rvdir "newer") or
// the latest ("older"). An HTTP or API error (maxlag, ratelimited, readonly,
// 5xx) is returned as an error, never reported as a missing page. It also
// returns the revision id (0 when the page has no revision). Word counts come
// from the rendered page, see FetchLatestPageMetrics.
func fetchPageRevision(wikiURL, title, rvdir string) (*PageInfo, int64, error) {
	apiEndpoint := strings.TrimRight(wikiURL, "/") + "/w/api.php"
	params := url.Values{}
	params.Set("action", "query")
	params.Set("prop", "info|revisions|pageprops")
	params.Set("rvprop", "ids|user|timestamp|size|content")
	params.Set("rvslots", "main")
	params.Set("rvlimit", "1")
	params.Set("rvdir", rvdir)
	params.Set("titles", title)
	params.Set("format", "json")
	params.Set("formatversion", "2")

	req, err := http.NewRequest("GET", fmt.Sprintf("%s?%s", apiEndpoint, params.Encode()), nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", DefaultUserAgent)

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("mediawiki query failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("mediawiki query returned HTTP %d", resp.StatusCode)
	}

	var result mwQueryResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, 0, fmt.Errorf("failed to decode mediawiki response: %w", err)
	}
	if result.Error.Code != "" {
		return nil, 0, fmt.Errorf("mediawiki error %s: %s", result.Error.Code, result.Error.Info)
	}

	if len(result.Query.Pages) == 0 || result.Query.Pages[0].Missing {
		return &PageInfo{
			Title:  title,
			Exists: false,
		}, 0, nil
	}

	page := result.Query.Pages[0]
	user := ""
	var revTime time.Time
	var revID int64
	refCount := 0
	isRedirect := isRedirectField(page.Redirect)
	isDisambig := isDisambigData(page.Title, page.PageProps)

	if len(page.Revisions) > 0 {
		rev := page.Revisions[0]
		user = rev.User
		revTime, _ = time.Parse(time.RFC3339, rev.Timestamp)
		revID = rev.RevID
		rawText := rev.Slots.Main.Content
		refCount = wikitext.CountRefs(rawText)

		trimmed := strings.TrimSpace(rawText)
		trimmedLower := strings.ToLower(trimmed)
		if strings.HasPrefix(trimmedLower, "#redirect") ||
			strings.HasPrefix(trimmed, "#পুনর্নির্দেশ") ||
			strings.HasPrefix(trimmed, "#পুনঃনির্দেশ") ||
			strings.HasPrefix(trimmed, "#পুনর্নিদের্শ") {
			isRedirect = true
		}
		if disambigTemplate.MatchString(strings.ReplaceAll(rawText, "_", " ")) {
			isDisambig = true
		}
	}

	return &PageInfo{
		Title:        page.Title,
		Namespace:    page.Ns,
		Exists:       true,
		IsRedirect:   isRedirect,
		IsDisambig:   isDisambig,
		Creator:      user,
		CreationDate: revTime,
		ByteSize:     page.Length,
		RefCount:     refCount,
	}, revID, nil
}

// RedirectTargets resolves up to 50 titles in one request. The result maps
// each title that is a redirect (as MediaWiki normalizes it) to the final
// page of its redirect chain; titles that are not redirects are left out.
func RedirectTargets(wikiURL string, titles []string) (map[string]string, error) {
	params := url.Values{}
	params.Set("action", "query")
	params.Set("redirects", "1")
	params.Set("titles", strings.Join(titles, "|"))
	params.Set("format", "json")
	params.Set("formatversion", "2")
	req, err := http.NewRequest("POST", strings.TrimRight(wikiURL, "/")+"/w/api.php", strings.NewReader(params.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", DefaultUserAgent)
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var result struct {
		Query struct {
			Normalized []struct{ From, To string } `json:"normalized"`
			Redirects  []struct{ From, To string } `json:"redirects"`
		} `json:"query"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	next := map[string]string{}
	for _, r := range result.Query.Redirects {
		next[r.From] = r.To
	}
	norm := map[string]string{}
	for _, n := range result.Query.Normalized {
		norm[n.From] = n.To
	}
	out := map[string]string{}
	for _, t := range titles {
		cur := t
		if n, ok := norm[cur]; ok {
			cur = n
		}
		start, moved := cur, false
		for i := 0; i < 10; i++ { // follow the chain, guarding against loops
			to, ok := next[cur]
			if !ok {
				break
			}
			cur, moved = to, true
		}
		if moved && cur != start {
			out[t] = cur
		}
	}
	return out, nil
}

// FetchLatestPageMetrics queries the latest revision of a page to get up-to-date byte size, word count, and ref count.
// Unlike FetchPageInfo (which inspects the original creator revision), this queries the current state of the page.
// Creator and CreationDate hold the last editor and the edit time.
func FetchLatestPageMetrics(wikiURL string, title string) (*PageInfo, error) {
	if strings.TrimSpace(wikiURL) == "" {
		wikiURL = "https://bn.wikipedia.org"
	}
	info, revID, err := fetchPageRevision(wikiURL, title, "older")
	if err != nil || !info.Exists || revID == 0 {
		return info, err
	}
	if info.WordCount, err = fetchRenderedWordCount(wikiURL, revID); err != nil {
		return nil, err
	}
	return info, nil
}

// fetchRenderedWordCount counts the words of one revision from its rendered
// HTML (action=parse), so templates, references and banners are already
// resolved. A failed request is an error: there is no fallback count.
func fetchRenderedWordCount(wikiURL string, revID int64) (int, error) {
	params := url.Values{}
	params.Set("action", "parse")
	params.Set("oldid", strconv.FormatInt(revID, 10))
	params.Set("prop", "text")
	params.Set("disableeditsection", "1")
	params.Set("disabletoc", "1")
	params.Set("disablelimitreport", "1")
	params.Set("format", "json")
	params.Set("formatversion", "2")
	req, err := http.NewRequest("GET", strings.TrimRight(wikiURL, "/")+"/w/api.php?"+params.Encode(), nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", DefaultUserAgent)
	resp, err := httpClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("mediawiki parse failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("mediawiki parse returned HTTP %d", resp.StatusCode)
	}
	var result struct {
		Parse struct {
			Text string `json:"text"`
		} `json:"parse"`
		Error struct {
			Code string `json:"code"`
			Info string `json:"info"`
		} `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return 0, fmt.Errorf("failed to decode mediawiki parse response: %w", err)
	}
	if result.Error.Code != "" {
		return 0, fmt.Errorf("mediawiki error %s: %s", result.Error.Code, result.Error.Info)
	}
	return wikitext.CountRenderedWords(result.Parse.Text), nil
}

// FetchPagesBatch validates multiple titles in parallel using a controlled worker pool.
// Avoids MediaWiki's 'invalidparammix' constraint while running in sub-second response times.
// A title whose lookup failed (network, HTTP or API error) is left out of the
// result and the first such error is returned, so callers can tell "the wiki
// could not be asked" from "the page does not exist".
func FetchPagesBatch(wikiURL string, titles []string) (map[string]*PageInfo, error) {
	results := make(map[string]*PageInfo)
	if len(titles) == 0 {
		return results, nil
	}

	var mu sync.Mutex
	var wg sync.WaitGroup
	var firstErr error
	sem := make(chan struct{}, 8) // Max 8 parallel connections

	for _, t := range titles {
		clean := strings.TrimSpace(t)
		if clean == "" {
			continue
		}
		wg.Add(1)
		go func(title string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			info, err := FetchPageInfo(wikiURL, title)
			// FetchPageInfo reads the FIRST revision (for creator and
			// creation date), so its word/ref counts describe the page
			// as it was created, while ByteSize is the current length.
			// Count words and refs on the current revision, which is
			// what min_words/min_refs and the leaderboard are about.
			if err == nil && info.Exists {
				var latest *PageInfo
				if latest, err = FetchLatestPageMetrics(wikiURL, title); err == nil && latest.Exists {
					info.WordCount = latest.WordCount
					info.RefCount = latest.RefCount
					info.ByteSize = latest.ByteSize
					info.IsRedirect = latest.IsRedirect
					info.IsDisambig = latest.IsDisambig
				}
			}
			mu.Lock()
			if err != nil {
				if firstErr == nil {
					firstErr = fmt.Errorf("%q: %w", title, err)
				}
			} else {
				results[title] = info
			}
			mu.Unlock()
		}(clean)
	}

	wg.Wait()
	return results, firstErr
}

// FetchRenderedContent retrieves both real HTML parsing and raw wikitext from MediaWiki action=parse
func FetchRenderedContent(wikiURL string, title string) (html string, wikitext string, err error) {
	apiEndpoint := strings.TrimRight(wikiURL, "/") + "/w/api.php"
	params := url.Values{}
	params.Set("action", "parse")
	params.Set("page", title)
	params.Set("prop", "text|wikitext")
	params.Set("disableeditsection", "1")
	params.Set("format", "json")
	params.Set("formatversion", "2")

	req, err := http.NewRequest("GET", fmt.Sprintf("%s?%s", apiEndpoint, params.Encode()), nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", DefaultUserAgent)

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("parse request failed: %w", err)
	}
	defer resp.Body.Close()

	var res struct {
		Parse struct {
			Title    string `json:"title"`
			Text     string `json:"text"`
			Wikitext string `json:"wikitext"`
		} `json:"parse"`
		Error struct {
			Code string `json:"code"`
			Info string `json:"info"`
		} `json:"error"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return "", "", fmt.Errorf("failed to decode parse response: %w", err)
	}

	if res.Error.Code != "" {
		return "", "", fmt.Errorf("mediawiki parse error: %s", res.Error.Info)
	}

	return res.Parse.Text, res.Parse.Wikitext, nil
}

// FetchRenderedHTML retrieves real HTML parsing from MediaWiki action=parse
func FetchRenderedHTML(wikiURL string, title string) (string, error) {
	html, _, err := FetchRenderedContent(wikiURL, title)
	return html, err
}

type UserCreation struct {
	Title     string `json:"title"`
	CreatedAt string `json:"created_at"`
}

// FetchUserCreatedArticles queries MediaWiki list=usercontribs to list all articles created by the user within the date range.
// It automatically follows continuation tokens (uccontinue) to fetch all creations without a 500-article ceiling.
func FetchUserCreatedArticles(wikiURL, username, startTS, endTS string) ([]UserCreation, error) {
	apiEndpoint := strings.TrimRight(wikiURL, "/") + "/w/api.php"
	var out []UserCreation
	seen := make(map[string]bool)
	uccontinue := ""
	const maxPages = 100 // up to 50,000 creations

	for page := 0; page < maxPages; page++ {
		params := url.Values{}
		params.Set("action", "query")
		params.Set("list", "usercontribs")
		params.Set("ucuser", username)
		if startTS != "" {
			params.Set("ucstart", startTS)
		}
		if endTS != "" {
			params.Set("ucend", endTS)
		}
		params.Set("ucdir", "newer")
		params.Set("ucnamespace", "0")
		params.Set("ucprop", "title|timestamp")
		params.Set("ucshow", "new")
		params.Set("uclimit", "500")
		params.Set("format", "json")
		params.Set("formatversion", "2")
		if uccontinue != "" {
			params.Set("uccontinue", uccontinue)
			params.Set("continue", "-||")
		}

		req, err := http.NewRequest("GET", fmt.Sprintf("%s?%s", apiEndpoint, params.Encode()), nil)
		if err != nil {
			if len(out) > 0 {
				return out, nil
			}
			return nil, err
		}
		req.Header.Set("User-Agent", DefaultUserAgent)

		resp, err := httpClient.Do(req)
		if err != nil {
			if len(out) > 0 {
				log.Printf("[FetchUserCreatedArticles] page %d failed for %s: %v; returning %d articles fetched so far", page, username, err, len(out))
				return out, nil
			}
			return nil, fmt.Errorf("usercontribs request failed: %w", err)
		}

		var res struct {
			Continue struct {
				Uccontinue string `json:"uccontinue"`
				Continue   string `json:"continue"`
			} `json:"continue"`
			Query struct {
				Usercontribs []struct {
					Title     string `json:"title"`
					Timestamp string `json:"timestamp"`
				} `json:"usercontribs"`
			} `json:"query"`
			Error struct {
				Code string `json:"code"`
				Info string `json:"info"`
			} `json:"error"`
		}

		decodeErr := json.NewDecoder(resp.Body).Decode(&res)
		resp.Body.Close()
		if decodeErr != nil {
			if len(out) > 0 {
				return out, nil
			}
			return nil, fmt.Errorf("failed to decode usercontribs response: %w", decodeErr)
		}

		if res.Error.Code != "" {
			if len(out) > 0 {
				return out, nil
			}
			return nil, fmt.Errorf("mediawiki usercontribs error: %s", res.Error.Info)
		}

		for _, c := range res.Query.Usercontribs {
			if !seen[c.Title] && !IsDisambigTitle(c.Title) {
				seen[c.Title] = true
				out = append(out, UserCreation{
					Title:     c.Title,
					CreatedAt: c.Timestamp,
				})
			}
		}

		if res.Continue.Uccontinue == "" {
			break
		}
		uccontinue = res.Continue.Uccontinue
	}

	if out == nil {
		out = []UserCreation{}
	}

	// Filter out disambiguation pages, redirects, and missing/deleted pages
	if len(out) > 0 {
		filtered, err := FilterDisambigsAndRedirects(wikiURL, out)
		if err != nil {
			log.Printf("[FetchUserCreatedArticles] FilterDisambigsAndRedirects error: %v", err)
			var safeOut []UserCreation
			for _, item := range out {
				if !IsDisambigTitle(item.Title) {
					safeOut = append(safeOut, item)
				}
			}
			out = safeOut
		} else {
			out = filtered
		}
	}

	return out, nil
}

// IsDisambigTitle checks common disambiguation title patterns across Wikimedia languages
func IsDisambigTitle(title string) bool {
	tLower := strings.ToLower(strings.TrimSpace(title))
	if tLower == "" {
		return false
	}
	disambigPatterns := []string{
		"(disambiguation)",
		"(disambig)",
		"(dab)",
		"(দ্ব্যর্থতা নিরসন)",
		"(দ্ব্যর্থতা প্রকাশ)",
		"(দ্ব্যর্থতা)",
		"(দ্ব্যর্থ নিরসন)",
		"(দ্ব্যর্থতা নিরসন পাতা)",
		"(দ্ব্যর্থতা দূরীকরণ)",
		"(দ্ব্যর্থতা দুরীকরণ)",
		"(দ্ব্যর্থবোধক)",
		"(অর্থভেদ)",
		"(শব্দার্থ)",
		"(দ্ব্যৰ্থতা দূৰীকৰণ)",
		"(দ্ব্যৰ্থতা স্পষ্টকৰণ)",
		"(বহুৱিকল্পী)",
		"(বহুবিকল্প)",
		"(बहुविकल्पी)",
		"(बहुविकल्पी शब्द)",
		"(स्पष्टता)",
		"(توضيح)",
		"(ابهام‌زدایی)",
		"(ابهام زدایی)",
		"(توضیح)",
		"(homonymie)",
		"(begriffsklärung)",
		"(desambiguación)",
		"(desambiguacion)",
		"(desambiguação)",
		"(desambiguacao)",
		"(disambigua)",
		"(значения)",
		"(значення)",
		"(একটি দ্ব্যর্থতা নিরসন পাতা)",
		"(ujednoznacznienie)",
		"(doorverwijspagina)",
		"(täsmennyssivu)",
		"(fleirtyding)",
		"(pekerside)",
		"(rozcestník)",
		"(egyértelműsítő lap)",
		"(消歧义)",
		"(消歧義)",
		"(曖昧さ回避)",
		"(동음이의)",
	}
	for _, p := range disambigPatterns {
		if strings.Contains(tLower, p) {
			return true
		}
	}
	return false
}

// FilterDisambigsAndRedirects queries MediaWiki in chunks of 50 using POST to strip redirects, disambiguation pages, and deleted entries.
func FilterDisambigsAndRedirects(wikiURL string, creations []UserCreation) ([]UserCreation, error) {
	if len(creations) == 0 {
		return []UserCreation{}, nil
	}

	apiEndpoint := strings.TrimRight(wikiURL, "/") + "/w/api.php"
	var filtered []UserCreation
	chunkSize := 50

	for i := 0; i < len(creations); i += chunkSize {
		end := i + chunkSize
		if end > len(creations) {
			end = len(creations)
		}
		chunk := creations[i:end]

		titleList := make([]string, len(chunk))
		for j, c := range chunk {
			titleList[j] = c.Title
		}

		params := url.Values{}
		params.Set("action", "query")
		params.Set("prop", "info|pageprops")
		params.Set("format", "json")
		params.Set("formatversion", "2")
		params.Set("titles", strings.Join(titleList, "|"))

		// Use HTTP POST with retry to prevent URL length overflow with large multilingual title batches
		var res struct {
			Query struct {
				Normalized []struct {
					From string `json:"from"`
					To   string `json:"to"`
				} `json:"normalized"`
				Redirects []struct {
					From string `json:"from"`
					To   string `json:"to"`
				} `json:"redirects"`
				Pages []struct {
					Title     string         `json:"title"`
					Missing   bool           `json:"missing"`
					Redirect  any            `json:"redirect"`
					PageProps map[string]any `json:"pageprops"`
				} `json:"pages"`
			} `json:"query"`
		}

		var querySuccess bool
		var lastErr error
		for attempt := 0; attempt < 3; attempt++ {
			if attempt > 0 {
				time.Sleep(300 * time.Millisecond)
			}

			req, err := http.NewRequest("POST", apiEndpoint, strings.NewReader(params.Encode()))
			if err != nil {
				lastErr = err
				continue
			}
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("User-Agent", DefaultUserAgent)

			resp, err := httpClient.Do(req)
			if err != nil {
				lastErr = err
				log.Printf("[FilterDisambigsAndRedirects] request attempt %d failed: %v", attempt+1, err)
				continue
			}

			if resp.StatusCode != http.StatusOK {
				resp.Body.Close()
				lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
				log.Printf("[FilterDisambigsAndRedirects] attempt %d returned HTTP %d", attempt+1, resp.StatusCode)
				continue
			}

			decodeErr := json.NewDecoder(resp.Body).Decode(&res)
			resp.Body.Close()
			if decodeErr != nil {
				lastErr = decodeErr
				log.Printf("[FilterDisambigsAndRedirects] JSON decode error on attempt %d: %v", attempt+1, decodeErr)
				continue
			}

			querySuccess = true
			break
		}

		if !querySuccess {
			return nil, fmt.Errorf("mediaWiki query failed: %w", lastErr)
		}

		invalidSet := make(map[string]bool)
		addInvalid := func(t string) {
			clean := strings.ToLower(strings.TrimSpace(t))
			if clean != "" {
				invalidSet[clean] = true
				invalidSet[strings.ReplaceAll(clean, " ", "_")] = true
				invalidSet[strings.ReplaceAll(clean, "_", " ")] = true
			}
		}

		for _, p := range res.Query.Pages {
			isRedirect := isRedirectField(p.Redirect)
			isDisambig := isDisambigData(p.Title, p.PageProps)
			if p.Missing || isRedirect || isDisambig {
				addInvalid(p.Title)
			}
		}

		for _, red := range res.Query.Redirects {
			addInvalid(red.From)
		}

		for _, norm := range res.Query.Normalized {
			normTo := strings.ToLower(strings.TrimSpace(norm.To))
			if invalidSet[normTo] || invalidSet[strings.ReplaceAll(normTo, " ", "_")] || invalidSet[strings.ReplaceAll(normTo, "_", " ")] {
				addInvalid(norm.From)
			}
		}

		for _, c := range chunk {
			cClean := strings.ToLower(strings.TrimSpace(c.Title))
			isInvalid := invalidSet[cClean] ||
				invalidSet[strings.ReplaceAll(cClean, " ", "_")] ||
				invalidSet[strings.ReplaceAll(cClean, "_", " ")] ||
				IsDisambigTitle(c.Title)

			if !isInvalid {
				filtered = append(filtered, c)
			}
		}
	}

	if filtered == nil {
		filtered = []UserCreation{}
	}
	return filtered, nil
}

// FetchUserSuggestions queries MediaWiki action=query&list=allusers for username autocomplete.
func FetchUserSuggestions(wikiURL, prefix string) ([]string, error) {
	if strings.TrimSpace(wikiURL) == "" {
		wikiURL = "https://meta.wikimedia.org"
	}
	apiURL := fmt.Sprintf("%s/w/api.php?action=query&list=allusers&auprefix=%s&aulimit=10&format=json",
		strings.TrimRight(wikiURL, "/"),
		url.QueryEscape(prefix),
	)

	req, err := http.NewRequest("GET", apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", DefaultUserAgent)

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("mediawiki api error: %d", resp.StatusCode)
	}

	var res struct {
		Query struct {
			AllUsers []struct {
				Name string `json:"name"`
			} `json:"allusers"`
		} `json:"query"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return nil, err
	}

	var users []string
	for _, u := range res.Query.AllUsers {
		users = append(users, u.Name)
	}
	if users == nil {
		users = []string{}
	}
	return users, nil
}

// FetchCSRFToken queries MediaWiki action=query&meta=tokens&type=csrf to obtain an edit token.
func FetchCSRFToken(wikiURL, oauthToken string) (string, error) {
	if strings.TrimSpace(wikiURL) == "" {
		wikiURL = "https://bn.wikipedia.org"
	}
	apiURL := fmt.Sprintf("%s/w/api.php?action=query&meta=tokens&type=csrf&format=json", strings.TrimRight(wikiURL, "/"))
	req, err := http.NewRequest("GET", apiURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", DefaultUserAgent)
	if err := setBearer(req, oauthToken); err != nil {
		return "", err
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("csrf token request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return "", errors.New("wikimedia oauth token expired or invalid (HTTP 401)")
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("mediawiki csrf endpoint HTTP %d: %s", resp.StatusCode, string(body))
	}

	var res struct {
		Query struct {
			Tokens struct {
				CsrfToken string `json:"csrftoken"`
			} `json:"tokens"`
		} `json:"query"`
		Error struct {
			Code string `json:"code"`
			Info string `json:"info"`
		} `json:"error"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return "", fmt.Errorf("failed to decode csrf response: %w", err)
	}
	if res.Error.Code != "" {
		return "", fmt.Errorf("mediawiki csrf error: %s", res.Error.Info)
	}
	if res.Query.Tokens.CsrfToken == "" {
		return "", errors.New("empty csrf token returned from mediawiki")
	}

	return res.Query.Tokens.CsrfToken, nil
}

// FetchPageWikitext retrieves existing wikitext, the page's resolved title and
// its existence status. Redirects are followed (a moved article's Talk:Old is
// a redirect to Talk:New), so the title returned is the page to edit.
func FetchPageWikitext(wikiURL, title, oauthToken string) (string, string, bool, error) {
	if strings.TrimSpace(wikiURL) == "" {
		wikiURL = "https://bn.wikipedia.org"
	}
	apiURL := fmt.Sprintf("%s/w/api.php?action=query&prop=revisions&redirects=1&titles=%s&rvprop=content&rvslots=main&format=json&formatversion=2",
		strings.TrimRight(wikiURL, "/"),
		url.QueryEscape(title),
	)

	req, err := http.NewRequest("GET", apiURL, nil)
	if err != nil {
		return "", title, false, err
	}
	req.Header.Set("User-Agent", DefaultUserAgent)
	if err := setBearer(req, oauthToken); err != nil {
		return "", title, false, err
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", title, false, err
	}
	defer resp.Body.Close()

	var res struct {
		Query struct {
			Pages []struct {
				PageID    int    `json:"pageid"`
				Title     string `json:"title"`
				Missing   bool   `json:"missing"`
				Revisions []struct {
					Slots struct {
						Main struct {
							Content string `json:"content"`
						} `json:"main"`
					} `json:"slots"`
				} `json:"revisions"`
			} `json:"pages"`
		} `json:"query"`
		Error struct {
			Code string `json:"code"`
			Info string `json:"info"`
		} `json:"error"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return "", title, false, err
	}
	if res.Error.Code != "" {
		return "", title, false, fmt.Errorf("mediawiki error: %s", res.Error.Info)
	}

	if len(res.Query.Pages) == 0 {
		return "", title, false, nil
	}
	page := res.Query.Pages[0]
	if page.Title != "" {
		title = page.Title
	}
	if page.Missing {
		return "", title, false, nil
	}
	if len(page.Revisions) > 0 {
		return page.Revisions[0].Slots.Main.Content, title, true, nil
	}
	return "", title, true, nil
}

// PrependTemplatesToTalkPage prepends the given templates to the talk page, skipping any already present.
// It uses the edit API's prependtext, so MediaWiki inserts the templates
// into the current revision itself: a talk-page edit made by someone
// between our read and our write is never overwritten.
func PrependTemplatesToTalkPage(wikiURL, talkTitle, templatesBlock, summary, oauthToken string) error {
	existingWikitext, talkTitle, _, err := FetchPageWikitext(wikiURL, talkTitle, oauthToken)
	if err != nil {
		return fmt.Errorf("failed checking talk page: %w", err)
	}

	linesToAdd := MissingTemplates(existingWikitext, templatesBlock)
	if len(linesToAdd) == 0 {
		// All templates already exist on the talk page
		return nil
	}

	csrfToken, err := FetchCSRFToken(wikiURL, oauthToken)
	if err != nil {
		return fmt.Errorf("failed fetching edit token: %w", err)
	}

	apiURL := fmt.Sprintf("%s/w/api.php", strings.TrimRight(wikiURL, "/"))
	form := url.Values{}
	form.Set("action", "edit")
	form.Set("title", talkTitle)
	form.Set("prependtext", strings.Join(linesToAdd, "\n")+"\n")
	form.Set("summary", summary)
	form.Set("token", csrfToken)
	form.Set("bot", "1")
	// Refuse instead of editing logged out if the wiki does not accept the token.
	form.Set("assert", "user")
	form.Set("format", "json")
	form.Set("formatversion", "2")

	req, err := http.NewRequest("POST", apiURL, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", DefaultUserAgent)
	if err := setBearer(req, oauthToken); err != nil {
		return err
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("edit request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return errors.New("wikimedia oauth token expired or invalid (HTTP 401)")
	}

	var editRes struct {
		Edit struct {
			Result string `json:"result"`
			// Why a "Failure" happened: ConfirmEdit sets captcha,
			// SpamBlacklist spamblacklist, AbuseFilter code/info.
			Captcha       json.RawMessage `json:"captcha"`
			SpamBlacklist string          `json:"spamblacklist"`
			Code          string          `json:"code"`
			Info          string          `json:"info"`
		} `json:"edit"`
		Error struct {
			Code string `json:"code"`
			Info string `json:"info"`
		} `json:"error"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&editRes); err != nil {
		return fmt.Errorf("failed to decode edit response (HTTP %d): %w", resp.StatusCode, err)
	}
	if editRes.Error.Code != "" {
		return fmt.Errorf("mediawiki edit error: %s (%s)", editRes.Error.Info, editRes.Error.Code)
	}
	if e := editRes.Edit; e.Result != "Success" {
		switch {
		case len(e.Captcha) > 0:
			// Say who the wiki takes the token for, and what it sent, so the
			// monitor shows whether it is the account or a logged-out request.
			return fmt.Errorf("%w (wiki sees the token as %s; wiki reply: %.200s)",
				ErrCaptchaRequired, tokenIdentity(apiURL, oauthToken), e.Captcha)
		case e.SpamBlacklist != "":
			return fmt.Errorf("mediawiki edit failed: blocked by the spam blacklist (%s)", e.SpamBlacklist)
		case e.Code != "" || e.Info != "":
			return fmt.Errorf("mediawiki edit failed: %s (%s)", e.Info, e.Code)
		}
		return fmt.Errorf("mediawiki edit failed with result: %s", e.Result)
	}

	return nil
}

// tokenIdentity says who the wiki whose api.php is apiURL takes the token
// for, and whether that account has skipcaptcha there.
func tokenIdentity(apiURL, oauthToken string) string {
	req, err := http.NewRequest("GET", apiURL+"?action=query&meta=userinfo&uiprop=rights&format=json&formatversion=2", nil)
	if err != nil {
		return "unknown"
	}
	req.Header.Set("User-Agent", DefaultUserAgent)
	if setBearer(req, oauthToken) != nil {
		return "unknown"
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "unknown"
	}
	defer resp.Body.Close()
	var res struct {
		Query struct {
			UserInfo struct {
				Name   string   `json:"name"`
				Anon   bool     `json:"anon"`
				Rights []string `json:"rights"`
			} `json:"userinfo"`
		} `json:"query"`
	}
	if json.NewDecoder(resp.Body).Decode(&res) != nil {
		return "unknown"
	}
	u := res.Query.UserInfo
	if u.Anon {
		return "logged out (" + u.Name + ")"
	}
	return fmt.Sprintf("%s, skipcaptcha=%v", u.Name, slices.Contains(u.Rights, "skipcaptcha"))
}

// MissingTemplates returns the template lines of templatesBlock (one
// "{{Name|...}}" per line) that are not yet transcluded in wikitext.
// A template counts as present when "{{Name" is followed by "|", "}"
// or whitespace, ignoring case, "_" vs " " and a "Template:"-style
// prefix. The old check looked for the bare name anywhere in the page,
// so a template named e.g. "WLE" was skipped whenever "WLE" appeared in
// any discussion text.
func MissingTemplates(wikitext, templatesBlock string) []string {
	normalize := func(s string) string {
		return strings.ToLower(strings.ReplaceAll(s, "_", " "))
	}
	page := normalize(wikitext)

	var missing []string
	for _, line := range strings.Split(templatesBlock, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		name := strings.TrimSpace(strings.Trim(trimmed, "{}"))
		if i := strings.Index(name, "|"); i != -1 {
			name = strings.TrimSpace(name[:i])
		}
		if name == "" {
			continue
		}
		pattern := `\{\{\s*(?:[^{}|:]+:\s*)?` + regexp.QuoteMeta(normalize(name)) + `\s*(?:\||\}|$)`
		if re, err := regexp.Compile(pattern); err == nil && re.MatchString(page) {
			continue
		}
		missing = append(missing, trimmed)
	}
	return missing
}

// metaAPI is the Meta-Wiki API, where global accounts and renames are recorded.
const metaAPI = "https://meta.wikimedia.org/w/api.php"

func metaQuery(params url.Values, out any) error {
	params.Set("action", "query")
	params.Set("format", "json")
	params.Set("formatversion", "2")
	req, err := http.NewRequest("GET", metaAPI+"?"+params.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", DefaultUserAgent)
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("meta API returned HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// CentralIDs returns the CentralAuth id (the OAuth "sub") of each existing
// global account among names (at most 50). Names with no account, e.g.
// because it was renamed, are left out.
func CentralIDs(names []string) (map[string]string, error) {
	var res struct {
		Query struct {
			Users []struct {
				Name       string `json:"name"`
				Missing    bool   `json:"missing"`
				CentralIDs struct {
					CentralAuth int64 `json:"CentralAuth"`
				} `json:"centralids"`
			} `json:"users"`
		} `json:"query"`
	}
	if err := metaQuery(url.Values{"list": {"users"}, "ususers": {strings.Join(names, "|")}, "usprop": {"centralids"}}, &res); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, u := range res.Query.Users {
		if !u.Missing && u.CentralIDs.CentralAuth > 0 {
			out[u.Name] = strconv.FormatInt(u.CentralIDs.CentralAuth, 10)
		}
	}
	return out, nil
}

// RenamedTo returns the name oldName was renamed to, from Meta's renameuser
// log (a global rename logs one there, titled User:<old name>), or "".
func RenamedTo(oldName string) (string, error) {
	var res struct {
		Query struct {
			LogEvents []struct {
				Params struct {
					NewUser string `json:"newuser"`
				} `json:"params"`
			} `json:"logevents"`
		} `json:"query"`
	}
	if err := metaQuery(url.Values{"list": {"logevents"}, "letype": {"renameuser"}, "letitle": {"User:" + oldName},
		"leprop": {"details"}, "lelimit": {"1"}}, &res); err != nil {
		return "", err
	}
	if len(res.Query.LogEvents) == 0 {
		return "", nil
	}
	return res.Query.LogEvents[0].Params.NewUser, nil
}

// NameOfCentralID returns the current name of the global account with this
// CentralAuth id, or "" when there is none.
func NameOfCentralID(centralID string) (string, error) {
	var res struct {
		Query struct {
			GlobalUserInfo struct {
				Name    string `json:"name"`
				Missing bool   `json:"missing"`
			} `json:"globaluserinfo"`
		} `json:"query"`
	}
	if err := metaQuery(url.Values{"meta": {"globaluserinfo"}, "guiid": {centralID}}, &res); err != nil {
		return "", err
	}
	if res.Query.GlobalUserInfo.Missing {
		return "", nil
	}
	return res.Query.GlobalUserInfo.Name, nil
}
