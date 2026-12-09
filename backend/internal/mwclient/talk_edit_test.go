package mwclient

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"feather-backend/internal/config"
)

func TestMissingTemplates(t *testing.T) {
	page := "{{উইকিপ্রকল্প বাংলাদেশ|class=start}}\n{{ Feather_Contest |year=2026}}\n== WLE ==\nThe WLE discussion mentions Translate."
	block := strings.Join([]string{
		"{{উইকিপ্রকল্প বাংলাদেশ}}",      // present, with params
		"{{Feather Contest|year=2026}}", // present as "{{ Feather_Contest |..."
		"{{WLE}}",                       // only in prose: NOT present (old check skipped it)
		"{{Translate}}",                 // only in prose: NOT present
		"{{Template:Other}}",            // not present
	}, "\n")
	got := MissingTemplates(page, block)
	want := []string{"{{WLE}}", "{{Translate}}", "{{Template:Other}}"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("MissingTemplates = %q, want %q", got, want)
	}

	if got := MissingTemplates("{{Template:WLE|2026}}", "{{WLE}}"); len(got) != 0 {
		t.Errorf("namespace-prefixed transclusion should count as present, got %q", got)
	}
	if got := MissingTemplates("{{WLE2026}}", "{{WLE}}"); len(got) != 1 {
		t.Errorf("{{WLE2026}} is a different template than {{WLE}}, got %q", got)
	}
}

// fakeWiki serves the three MediaWiki calls PrependTemplatesToTalkPage makes.
func fakeWiki(t *testing.T, existing string) (*httptest.Server, *url.Values) {
	t.Helper()
	var mu sync.Mutex
	edit := &url.Values{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost:
			body, _ := io.ReadAll(r.Body)
			v, _ := url.ParseQuery(string(body))
			mu.Lock()
			*edit = v
			mu.Unlock()
			_, _ = io.WriteString(w, `{"edit":{"result":"Success","newrevid":2}}`)
		case r.URL.Query().Get("meta") == "tokens":
			_, _ = io.WriteString(w, `{"query":{"tokens":{"csrftoken":"tok+\\"}}}`)
		default:
			if existing == "" {
				_, _ = io.WriteString(w, `{"query":{"pages":[{"missing":true}]}}`)
				return
			}
			_, _ = io.WriteString(w, `{"query":{"pages":[{"pageid":1,"revisions":[{"slots":{"main":{"content":`+jsonString(existing)+`}}}]}]}}`)
		}
	}))
	t.Cleanup(srv.Close)
	allowed := tokenHostAllowed
	tokenHostAllowed = func(raw string) bool { return raw == srv.URL || allowed(raw) }
	t.Cleanup(func() { tokenHostAllowed = allowed })
	return srv, edit
}

func TestIsWikimediaURL(t *testing.T) {
	for raw, want := range map[string]bool{
		"https://bn.wikipedia.org":         true,
		"https://bn.wikipedia.org/":        true,
		"https://BN.Wiktionary.org":        true,
		"https://commons.wikimedia.org":    true,
		"https://www.wikidata.org":         true,
		"https://evil.example":             false,
		"http://bn.wikipedia.org":          false, // no plain http
		"https://wikipedia.org.evil.com":   false,
		"https://evilwikipedia.org":        false,
		"https://bn.wikipedia.org:8443":    false,
		"https://x@bn.wikipedia.org":       false,
		"https://bn.wikipedia.org@evil.io": false,
		"":                                 false,
	} {
		if got := IsWikimediaURL(raw); got != want {
			t.Errorf("IsWikimediaURL(%q) = %v, want %v", raw, got, want)
		}
	}
}

// A user's OAuth token must never leave for a non-Wikimedia host, whatever
// wiki_url a contest has stored.
func TestTokenNeverSentToNonWikimediaHost(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_, _ = io.WriteString(w, `{"query":{"pages":[{"missing":true}]}}`)
	}))
	defer srv.Close()

	err := PrependTemplatesToTalkPage(srv.URL, "Talk:X", "{{A}}", "s", "secret-token")
	if err == nil || !strings.Contains(err.Error(), "non-Wikimedia host") {
		t.Fatalf("expected a refusal, got %v", err)
	}
	if gotAuth != "" {
		t.Fatalf("token leaked to %s: Authorization=%q", srv.URL, gotAuth)
	}
}

func jsonString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(s) + `"`
}

func TestPrependTemplatesUsesPrependTextAndSkipsPresent(t *testing.T) {
	srv, edit := fakeWiki(t, "{{Old}}\n\nSomeone's discussion")
	err := PrependTemplatesToTalkPage(srv.URL, "Talk:X", "{{Old}}\n{{New|y=1}}", "summary", "token")
	if err != nil {
		t.Fatalf("PrependTemplatesToTalkPage: %v", err)
	}
	if edit.Get("prependtext") != "{{New|y=1}}\n" {
		t.Errorf("prependtext = %q, want only the missing template", edit.Get("prependtext"))
	}
	if edit.Has("text") {
		t.Errorf("must not resend the whole page text (would overwrite concurrent edits)")
	}
	if edit.Get("title") != "Talk:X" || edit.Get("token") != `tok+\` {
		t.Errorf("edit title/token = %q/%q", edit.Get("title"), edit.Get("token"))
	}
	// Without assert=user a token the wiki rejects would edit logged out (as the Toolforge IP).
	if edit.Get("assert") != "user" {
		t.Errorf("assert = %q, want user", edit.Get("assert"))
	}
}

func TestPrependTemplatesNoEditWhenAllPresent(t *testing.T) {
	srv, edit := fakeWiki(t, "{{A}}\n{{B}}")
	if err := PrependTemplatesToTalkPage(srv.URL, "Talk:X", "{{A}}\n{{B}}", "s", "t"); err != nil {
		t.Fatal(err)
	}
	if len(*edit) != 0 {
		t.Errorf("an edit was made although every template was present")
	}
}

func TestRefreshAccessTokenRejectedIsDistinguishable(t *testing.T) {
	cfg := &config.Config{WikimediaClientID: "id", WikimediaClientSecret: "secret"}

	orig := httpClient
	defer func() { httpClient = orig }()
	httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusBadRequest, Body: io.NopCloser(strings.NewReader(`{"error":"invalid_grant"}`)), Header: http.Header{}}, nil
	})}
	if _, _, err := RefreshAccessToken(cfg, "dead"); !errors.Is(err, ErrRefreshTokenRejected) {
		t.Errorf("HTTP 400 invalid_grant: err = %v, want ErrRefreshTokenRejected", err)
	}

	httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return nil, errors.New("connection reset")
	})}
	if _, _, err := RefreshAccessToken(cfg, "maybe-fine"); err == nil || errors.Is(err, ErrRefreshTokenRejected) {
		t.Errorf("network error: err = %v, must not be treated as a rejected token", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// A moved article's Talk:Old is a redirect: the templates go on the target
// page, which is also the page MissingTemplates checks.
func TestPrependTemplatesFollowsTalkRedirect(t *testing.T) {
	var edit url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost:
			body, _ := io.ReadAll(r.Body)
			edit, _ = url.ParseQuery(string(body))
			_, _ = io.WriteString(w, `{"edit":{"result":"Success","newrevid":2}}`)
		case r.URL.Query().Get("meta") == "tokens":
			_, _ = io.WriteString(w, `{"query":{"tokens":{"csrftoken":"tok"}}}`)
		case r.URL.Query().Get("redirects") == "1":
			_, _ = io.WriteString(w, `{"query":{"redirects":[{"from":"Talk:Old","to":"Talk:New"}],"pages":[{"pageid":2,"title":"Talk:New","revisions":[{"slots":{"main":{"content":"{{A}}"}}}]}]}}`)
		default:
			_, _ = io.WriteString(w, `{"query":{"pages":[{"pageid":1,"title":"Talk:Old","revisions":[{"slots":{"main":{"content":"#REDIRECT [[Talk:New]]"}}}]}]}}`)
		}
	}))
	defer srv.Close()
	allowed := tokenHostAllowed
	tokenHostAllowed = func(raw string) bool { return raw == srv.URL || allowed(raw) }
	defer func() { tokenHostAllowed = allowed }()

	if err := PrependTemplatesToTalkPage(srv.URL, "Talk:Old", "{{A}}\n{{B}}", "s", "token"); err != nil {
		t.Fatal(err)
	}
	if edit.Get("title") != "Talk:New" || edit.Get("prependtext") != "{{B}}\n" {
		t.Errorf("edit title=%q prependtext=%q, want Talk:New and only {{B}}", edit.Get("title"), edit.Get("prependtext"))
	}
}

// A wiki that could not answer (maxlag, readonly, 5xx) must not make a title
// look nonexistent: it is left out of the result and an error is returned.
func TestFetchPagesBatchReportsWikiErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("action") == "parse" {
			_, _ = io.WriteString(w, `{"parse":{"text":"<p>One two three.</p>"}}`)
			return
		}
		switch r.URL.Query().Get("titles") {
		case "Lagged":
			_, _ = io.WriteString(w, `{"error":{"code":"maxlag","info":"Waiting for a database server: 6 seconds lagged."}}`)
		case "ReadOnly":
			_, _ = io.WriteString(w, `{"error":{"code":"readonly","info":"The wiki is in read-only mode."}}`)
		case "Down":
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, `{"query":{"pages":[{"missing":true}]}}`)
		case "Gone":
			_, _ = io.WriteString(w, `{"query":{"pages":[{"title":"Gone","missing":true}]}}`)
		default:
			_, _ = io.WriteString(w, `{"query":{"pages":[{"pageid":1,"title":"Fine","length":20,"revisions":[{"revid":5,"user":"U","timestamp":"2026-12-01T00:00:00Z","slots":{"main":{"content":"One two three."}}}]}]}}`)
		}
	}))
	defer srv.Close()

	got, err := FetchPagesBatch(srv.URL, []string{"Lagged", "ReadOnly", "Down", "Gone", "Fine"})
	if err == nil {
		t.Fatal("expected an error when the wiki could not be asked")
	}
	for _, title := range []string{"Lagged", "ReadOnly", "Down"} {
		if p, ok := got[title]; ok {
			t.Errorf("%s: failed lookup reported as %+v, want it left out", title, p)
		}
	}
	if p := got["Gone"]; p == nil || p.Exists {
		t.Errorf("Gone: got %+v, want Exists=false", p)
	}
	if p := got["Fine"]; p == nil || !p.Exists || p.WordCount != 3 {
		t.Errorf("Fine: got %+v, want an existing page with 3 words", p)
	}
}

func TestDisambigTemplateWholeNamesOnly(t *testing.T) {
	for text, want := range map[string]bool{
		"{{Disambig}}":           true,
		"{{disambiguation|geo}}": true,
		"{{ Dab }}":              true,
		"{{Template:Disambig}}":  true,
		"{{দ্ব্যর্থতা নিরসন}}":                                     true,
		"{{দ্ব্যর্থতা}}":                                           true,
		"He met [[Smith]]{{Disambiguation needed|date=May 2026}}.": false,
		"{{Disambig-cleanup}}":                                     false,
		"{{dabble}}":                                               false,
		"{{দ্ব্যর্থতা নিরসন প্রয়োজন}}": false,
	} {
		if got := disambigTemplate.MatchString(text); got != want {
			t.Errorf("disambigTemplate(%q) = %v, want %v", text, got, want)
		}
	}
}

// A failed lookup must not be cached as "not an admin", and cached answers expire.
func TestCheckIsAdminCache(t *testing.T) {
	orig := httpClient
	defer func() { httpClient = orig }()
	const name = "Cache Test User"
	defer adminStatusCache.Delete("cache test user")

	httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusServiceUnavailable, Body: io.NopCloser(strings.NewReader("down")), Header: http.Header{}}, nil
	})}
	if _, err := CheckIsAdminOnAnyWiki(name); err == nil {
		t.Error("both lookups failed: want an error")
	}
	if _, cached := IsCachedAdmin(name); cached {
		t.Error("a failed lookup was cached")
	}

	httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body := `{"query":{"globaluserinfo":{"groups":[]},"users":[{"groups":["user"]}]}}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})}
	if isAdmin, err := CheckIsAdminOnAnyWiki(name); err != nil || isAdmin {
		t.Fatalf("plain user: got %v, %v", isAdmin, err)
	}
	if isAdmin, cached := IsCachedAdmin(name); !cached || isAdmin {
		t.Errorf("answer not cached: %v %v", isAdmin, cached)
	}

	adminStatusCache.Store("cache test user", adminCacheEntry{true, time.Now().Add(-time.Second)})
	if _, cached := IsCachedAdmin(name); cached {
		t.Error("an expired entry is still served")
	}
	if GetAllCachedAdmins()["cache test user"] {
		t.Error("an expired entry is listed as admin")
	}
}
