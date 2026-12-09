package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"feather-backend/internal/auth"
	"feather-backend/internal/datagen"
)

func resetAggCache() {
	aggMu.Lock()
	aggCache = map[string]aggEntry{}
	aggMu.Unlock()
}

func TestCachedAggregate(t *testing.T) {
	resetAggCache()
	calls := 0
	status := http.StatusOK
	h := CachedAggregate(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"n":` + string(rune('0'+calls)) + `}`))
	})
	get := func(user *auth.Claims) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/contests/x/stats", nil)
		if user != nil {
			req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, user))
		}
		rec := httptest.NewRecorder()
		h(rec, req)
		return rec
	}

	a := get(nil)
	b := get(nil)
	if calls != 1 || a.Body.String() != b.Body.String() || b.Header().Get("X-Feather-Cache") != "HIT" {
		t.Fatalf("second anonymous request should be a cache hit: calls=%d %q %q", calls, a.Body.String(), b.Body.String())
	}
	if b.Header().Get("Content-Type") != "application/json" {
		t.Errorf("cached response lost its headers")
	}

	// Different viewers never share an entry (responses may depend on the viewer).
	get(&auth.Claims{UserID: 5, Role: "owner"})
	if calls != 2 {
		t.Fatalf("a different viewer must not get another viewer's cached response")
	}

	// Any write invalidates.
	write := InvalidateOnWrite(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	write.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/articles/1/review", nil))
	if c := get(nil); calls != 3 || c.Header().Get("X-Feather-Cache") != "MISS" {
		t.Fatalf("a write must invalidate cached aggregates (calls=%d)", calls)
	}
	// GETs do not invalidate.
	before := datagen.Current()
	write.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/contests", nil))
	if datagen.Current() != before {
		t.Fatalf("a GET bumped the data generation")
	}

	// Expiry.
	aggMu.Lock()
	for k, e := range aggCache {
		e.at = time.Now().Add(-aggCacheTTL - time.Second)
		aggCache[k] = e
	}
	aggMu.Unlock()
	get(nil)
	if calls != 4 {
		t.Fatalf("an expired entry was served")
	}

	// Errors are never cached.
	resetAggCache()
	status = http.StatusInternalServerError
	get(nil)
	get(nil)
	if calls != 6 {
		t.Fatalf("an error response was cached (calls=%d)", calls)
	}
}

// A word-count change clears only the aggregates of the contests it touched
// (a campaign's scope includes its editions).
func TestCachedAggregateContestScope(t *testing.T) {
	resetAggCache()
	aggScope = func(string) ([]int64, error) { return []int64{1, 2}, nil } // campaign 1, edition 2
	defer func() { aggScope = nil }()
	calls := 0
	h := CachedAggregate(func(w http.ResponseWriter, r *http.Request) { calls++ })
	get := func() string {
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest(http.MethodGet, "/api/contests/camp/stats", nil))
		return rec.Header().Get("X-Feather-Cache")
	}
	get()
	datagen.BumpContests(3) // another contest's recount
	if got := get(); got != "HIT" || calls != 1 {
		t.Fatalf("a recount in an unrelated contest dropped the entry (%s, calls=%d)", got, calls)
	}
	datagen.BumpContests(2) // the campaign's edition
	if got := get(); got != "MISS" || calls != 2 {
		t.Fatalf("a recount in the campaign's edition must drop the entry (%s, calls=%d)", got, calls)
	}
}
