package handlers

import (
	"bytes"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"feather-backend/internal/auth"
	"feather-backend/internal/datagen"
)

// Short-lived cache for the expensive whole-contest aggregates (statistics,
// standings, jury statistics). Each of those runs several aggregate queries
// over every article and review of a contest (50k+ rows each for the large
// contests) on every page view. An entry is served only while
//   - it is younger than aggCacheTTL, and
//   - no API write happened since it was computed (datagen generation), and
//   - no word count changed in the contests it covers (datagen.ContestsGen
//     over the contest and its live editions),
//
// so a submission, review or delete shows up on the very next request, and
// changed word counts too. Only changes made outside both, such as a role
// update at login, wait for the TTL.
// Entries are per viewer (user id + role), because some responses depend on
// who is looking.
const (
	aggCacheTTL = 5 * time.Minute
	aggCacheMax = 500
)

type aggEntry struct {
	status int
	header http.Header
	body   []byte
	at     time.Time
	gen    uint64
	cgen   uint64
}

// aggScope resolves a contest code to the IDs its aggregates cover (the
// contest and its live editions). Set by New; nil means global generation only.
var aggScope func(code string) ([]int64, error)

var (
	aggMu    sync.Mutex
	aggCache = map[string]aggEntry{}
)

type bufferedResponse struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (b *bufferedResponse) Header() http.Header { return b.header }
func (b *bufferedResponse) Write(p []byte) (int, error) {
	if b.status == 0 {
		b.status = http.StatusOK
	}
	return b.body.Write(p)
}
func (b *bufferedResponse) WriteHeader(code int) {
	if b.status == 0 {
		b.status = code
	}
}

func writeEntry(w http.ResponseWriter, e aggEntry, state string) {
	for k, vs := range e.header {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.Header().Set("X-Feather-Cache", state)
	w.WriteHeader(e.status)
	_, _ = w.Write(e.body)
}

// CachedAggregate wraps a GET handler with the aggregate cache.
func CachedAggregate(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		viewer := "anon"
		if u := auth.GetUser(r.Context()); u != nil {
			viewer = strconv.FormatInt(u.UserID, 10) + ":" + u.Role
		}
		key := r.URL.Path + "?" + r.URL.RawQuery + "|" + viewer
		gen := datagen.Current()
		var scope []int64
		if aggScope != nil {
			var err error
			if scope, err = aggScope(chi.URLParam(r, "code")); err != nil {
				next(w, r) // unknown contest or database trouble: no caching
				return
			}
		}
		cgen := datagen.ContestsGen(scope)

		aggMu.Lock()
		e, ok := aggCache[key]
		aggMu.Unlock()
		if ok && e.gen == gen && e.cgen == cgen && time.Since(e.at) < aggCacheTTL {
			writeEntry(w, e, "HIT")
			return
		}

		buf := &bufferedResponse{header: http.Header{}}
		next(buf, r)
		if buf.status == 0 {
			buf.status = http.StatusOK
		}
		e = aggEntry{status: buf.status, header: buf.header, body: buf.body.Bytes(), at: time.Now(), gen: gen, cgen: cgen}
		if e.status == http.StatusOK {
			aggMu.Lock()
			if len(aggCache) >= aggCacheMax {
				for k, old := range aggCache { // drop expired/stale entries, else everything
					if old.gen != gen || time.Since(old.at) >= aggCacheTTL {
						delete(aggCache, k)
					}
				}
				if len(aggCache) >= aggCacheMax {
					aggCache = map[string]aggEntry{}
				}
			}
			aggCache[key] = e
			aggMu.Unlock()
		}
		writeEntry(w, e, "MISS")
	}
}

// InvalidateOnWrite bumps the data generation after every request that may
// change data (anything but GET/HEAD/OPTIONS), whatever its outcome.
func InvalidateOnWrite(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			datagen.Bump()
		}
	})
}
