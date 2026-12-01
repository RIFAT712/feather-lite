// Package livecount keeps the byte and word counts of submitted articles
// current while their contest runs. It follows the Wikimedia EventStreams
// "recentchange" feed (https://stream.wikimedia.org) and, when a tracked
// article is edited, re-reads the article's latest revision and stores
// its counts.
package livecount

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"feather-backend/internal/datagen"
	"feather-backend/internal/mwclient"
)

const DefaultStreamURL = "https://stream.wikimedia.org/v2/stream/recentchange"

// Watcher follows the edit stream and refreshes article counts.
type Watcher struct {
	db        *sql.DB
	StreamURL string
	Client    *http.Client

	// IndexEvery is how often the set of tracked articles is reloaded
	// from the database; Debounce is how long an article must go
	// without further edits before its counts are re-fetched, so a burst
	// of quick edits costs one MediaWiki request.
	IndexEvery time.Duration
	Debounce   time.Duration

	// fetch reads the latest metrics of a page (a variable for tests).
	fetch func(wikiURL, title string) (*mwclient.PageInfo, error)

	mu      sync.Mutex
	tracked map[string]*target   // key(wiki, title) -> where the article is submitted
	pending map[string]time.Time // key -> time of the latest edit seen
}

// target is one article title on one wiki and the running contests it
// is submitted to.
type target struct {
	wikiURL    string
	title      string
	contestIDs []int64
}

func New(db *sql.DB) *Watcher {
	return &Watcher{
		db:         db,
		StreamURL:  DefaultStreamURL,
		Client:     &http.Client{}, // no overall timeout: the stream is a long-lived response
		IndexEvery: time.Minute,
		Debounce:   20 * time.Second,
		fetch:      mwclient.FetchLatestPageMetrics,
		tracked:    map[string]*target{},
		pending:    map[string]time.Time{},
	}
}

// key identifies an article on a wiki: "https://bn.wikipedia.org" and
// "bn.wikipedia.org/" are the same wiki, "Foo_bar" and "Foo bar" the
// same title.
func key(wikiURL, title string) string {
	host := strings.ToLower(strings.TrimSpace(wikiURL))
	host = strings.TrimPrefix(strings.TrimPrefix(host, "https://"), "http://")
	host = strings.TrimRight(host, "/")
	return host + "\x00" + strings.TrimSpace(strings.ReplaceAll(title, "_", " "))
}

// Start runs the watcher until ctx is cancelled.
func (w *Watcher) Start(ctx context.Context) {
	go w.indexLoop(ctx)
	go w.flushLoop(ctx)
	go w.streamLoop(ctx)
	log.Println("[LiveCount] Following Wikimedia EventStreams to keep article word counts current.")
}

func (w *Watcher) indexLoop(ctx context.Context) {
	t := time.NewTicker(w.IndexEvery)
	defer t.Stop()
	for {
		if err := w.reindex(); err != nil {
			log.Printf("[LiveCount] Reloading tracked articles failed: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// reindex loads the articles of contests that have not ended yet.
// Counts are frozen once a contest is over.
func (w *Watcher) reindex() error {
	rows, err := w.db.Query(`
		SELECT c.id, c.wiki_url, c.end_date, a.title
		FROM articles a
		JOIN contests c ON c.id = a.contest_id
		WHERE c.status NOT IN ('deleted', 'rejected')
		  AND a.status != 'validation_failed'
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	now := time.Now()
	tracked := map[string]*target{}
	for rows.Next() {
		var contestID int64
		var wikiURL, title string
		var end sql.NullTime
		if err := rows.Scan(&contestID, &wikiURL, &end, &title); err != nil {
			return err
		}
		if end.Valid && end.Time.Before(now) {
			continue
		}
		k := key(wikiURL, title)
		tg := tracked[k]
		if tg == nil {
			tg = &target{wikiURL: wikiURL, title: title}
			tracked[k] = tg
		}
		tg.contestIDs = append(tg.contestIDs, contestID)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	w.mu.Lock()
	w.tracked = tracked
	w.mu.Unlock()
	return nil
}

// event is the part of a recentchange event the watcher needs.
type event struct {
	Type      string `json:"type"`
	Namespace int    `json:"namespace"`
	Title     string `json:"title"`
	ServerURL string `json:"server_url"`
	Bot       bool   `json:"bot"`
}

// handle records an edit to a tracked article for a debounced refresh.
func (w *Watcher) handle(ev event, at time.Time) {
	if ev.Namespace != 0 || (ev.Type != "edit" && ev.Type != "new") {
		return
	}
	k := key(ev.ServerURL, ev.Title)
	w.mu.Lock()
	if _, ok := w.tracked[k]; ok {
		w.pending[k] = at
	}
	w.mu.Unlock()
}

func (w *Watcher) streamLoop(ctx context.Context) {
	backoff := time.Second
	lastID := ""
	for ctx.Err() == nil {
		start := time.Now()
		err := w.follow(ctx, &lastID)
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > time.Minute {
			backoff = time.Second // the connection was healthy for a while
		}
		log.Printf("[LiveCount] Edit stream disconnected (%v); reconnecting in %s", err, backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		if backoff < 2*time.Minute {
			backoff *= 2
		}
	}
}

// follow reads one EventStreams connection (Server-Sent Events) until it
// ends. lastID resumes from the last event seen after a reconnect.
func (w *Watcher) follow(ctx context.Context, lastID *string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, w.StreamURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("User-Agent", mwclient.DefaultUserAgent)
	if *lastID != "" {
		req.Header.Set("Last-Event-ID", *lastID)
	}
	resp, err := w.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	var data strings.Builder
	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == "":
			// End of one event.
			if data.Len() > 0 {
				var ev event
				if json.Unmarshal([]byte(data.String()), &ev) == nil {
					w.handle(ev, time.Now())
				}
				data.Reset()
			}
		case strings.HasPrefix(line, "data:"):
			if data.Len() > 0 {
				data.WriteByte('\n')
			}
			data.WriteString(strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		case strings.HasPrefix(line, "id:"):
			*lastID = strings.TrimSpace(strings.TrimPrefix(line, "id:"))
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	return fmt.Errorf("stream ended")
}

func (w *Watcher) flushLoop(ctx context.Context) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			w.flush(time.Now())
		}
	}
}

// flush refreshes every article whose last edit is older than Debounce.
func (w *Watcher) flush(now time.Time) {
	var due []target
	w.mu.Lock()
	for k, at := range w.pending {
		if now.Sub(at) < w.Debounce {
			continue
		}
		delete(w.pending, k)
		if tg, ok := w.tracked[k]; ok {
			due = append(due, *tg)
		}
	}
	w.mu.Unlock()

	for _, tg := range due {
		if err := w.refresh(tg); err != nil {
			log.Printf("[LiveCount] Refreshing %q on %s failed: %v", tg.title, tg.wikiURL, err)
		}
	}
}

// refresh stores the latest byte and word count of one article in the
// running contests it was submitted to.
func (w *Watcher) refresh(tg target) error {
	info, err := w.fetch(tg.wikiURL, tg.title)
	if err != nil {
		return err
	}
	if info == nil || !info.Exists {
		return nil // deleted or moved: keep the last known counts
	}
	for _, contestID := range tg.contestIDs {
		if _, err := w.db.Exec(`
			UPDATE articles
			SET byte_count = ?, word_count = ?
			WHERE contest_id = ? AND title = ? AND status != 'validation_failed'
		`, info.ByteSize, info.WordCount, contestID, tg.title); err != nil {
			return err
		}
	}
	datagen.Bump() // cached statistics/standings must pick up the new counts
	return nil
}
