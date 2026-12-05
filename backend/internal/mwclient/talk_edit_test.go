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
