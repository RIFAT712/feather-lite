package mwclient

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// fakeParseWiki answers action=query with revision 42 and action=parse with
// parseStatus and parseBody; it fails the test if parse asks for another revision.
func fakeParseWiki(t *testing.T, parseStatus int, parseBody string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		if q.Get("action") == "parse" {
			if q.Get("oldid") != "42" {
				t.Errorf("parse oldid = %q, want 42", q.Get("oldid"))
			}
			w.WriteHeader(parseStatus)
			_, _ = io.WriteString(w, parseBody)
			return
		}
		_, _ = io.WriteString(w, `{"query":{"pages":[{"pageid":7,"title":"পাতা","length":900,
			"revisions":[{"revid":42,"user":"Someone","timestamp":"2026-12-01T00:00:00Z",
			"slots":{"main":{"content":"{{তথ্যছক|নাম=অনেক শব্দ এখানে}}<ref>সূত্র</ref>"}}}]}]}}`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFetchLatestPageMetricsCountsRenderedHTML(t *testing.T) {
	srv := fakeParseWiki(t, http.StatusOK, `{"parse":{"text":"<p>এক দুই তিন</p>"}}`)
	info, err := FetchLatestPageMetrics(srv.URL, "পাতা")
	if err != nil {
		t.Fatalf("FetchLatestPageMetrics: %v", err)
	}
	if info.WordCount != 3 {
		t.Errorf("WordCount = %d, want 3 (from the rendered HTML)", info.WordCount)
	}
	if info.RefCount != 1 || info.ByteSize != 900 {
		t.Errorf("RefCount = %d, ByteSize = %d, want 1 and 900", info.RefCount, info.ByteSize)
	}
}

func TestFetchLatestPageMetricsFailsWhenParseFails(t *testing.T) {
	srv := fakeParseWiki(t, http.StatusInternalServerError, `oops`)
	if _, err := FetchLatestPageMetrics(srv.URL, "পাতা"); err == nil {
		t.Fatal("FetchLatestPageMetrics succeeded although action=parse failed")
	}
}
