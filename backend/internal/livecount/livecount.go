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

	// fetch reads the latest metrics of a page and resolve follows
	// redirects (variables for tests).
	fetch   func(wikiURL, title string) (*mwclient.PageInfo, error)
	resolve func(wikiURL string, titles []string) (map[string]string, error)

	// OnRename, when set, is called for each global account rename seen on
	// the stream (meta's gblrename log), so Feather's user follows it.
	OnRename func(oldName, newName string)

	mu      sync.Mutex
	tracked map[string]*target   // key(wiki, title) -> where the article is submitted
	pending map[string]time.Time // key -> time of the latest edit seen
	// A submitted article that was moved keeps its submitted title in the
	// database; its counts are read from where it lives now.
	movedTo map[string]string // key(submitted title) -> current title
	alias   map[string]string // key(current title) -> key(submitted title)
}

// target is one article title on one wiki and the running contests it
// is submitted to.
type target struct {
	wikiURL    string
	title      string
	contestIDs []int64
	ends       []time.Time // end_date of each contest in contestIDs (zero: none)
}

func New(db *sql.DB) *Watcher {
	return &Watcher{
		db:         db,
		StreamURL:  DefaultStreamURL,
		Client:     &http.Client{}, // no overall timeout: the stream is a long-lived response
		IndexEvery: time.Minute,
		Debounce:   20 * time.Second,
		fetch:      mwclient.FetchLatestPageMetrics,
		resolve:    mwclient.RedirectTargets,
		tracked:    map[string]*target{},
		pending:    map[string]time.Time{},
		movedTo:    map[string]string{},
		alias:      map[string]string{},
	}
}

// recordMove notes that the submitted article k now lives at newTitle, so
// edits there refresh it. Caller holds w.mu.
func (w *Watcher) recordMove(k, wikiURL, newTitle string) {
	w.movedTo[k] = newTitle
	w.alias[key(wikiURL, newTitle)] = k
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
	var lastSweep time.Time
	refreshed := false
	for {
		if err := w.reindex(); err != nil {
			log.Printf("[LiveCount] Reloading tracked articles failed: %v", err)
		} else {
			if time.Since(lastSweep) > time.Hour {
				lastSweep = time.Now()
				w.sweepMoves()
			}
			if !refreshed {
				// Edits made while the server was down (and counts from an
				// older counting rule) are only caught by a full refresh.
				refreshed = true
				go w.refreshAll(ctx)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// StreamIdle is how long the edit stream may stay silent before reconnecting.
var StreamIdle = 2 * time.Minute

// RefreshGap spaces the startup refresh's MediaWiki requests.
var RefreshGap = 250 * time.Millisecond

// refreshAll re-reads the counts of every tracked article (the articles of
// contests that have not ended) once, one request at a time.
func (w *Watcher) refreshAll(ctx context.Context) {
	w.mu.Lock()
	all := make([]target, 0, len(w.tracked))
	for _, tg := range w.tracked {
		all = append(all, *tg)
	}
	w.mu.Unlock()

	start, failed := time.Now(), 0
	for i, tg := range all {
		if ctx.Err() != nil {
			return
		}
		if i > 0 && RefreshGap > 0 {
			select {
			case <-ctx.Done(): // don't hold up shutdown
				return
			case <-time.After(RefreshGap):
			}
		}
		if err := w.refresh(tg); err != nil {
			failed++
		}
	}
	log.Printf("[LiveCount] Startup refresh: re-counted %d articles of running contests in %s (%d failed).",
		len(all), time.Since(start).Round(time.Second), failed)
}

// sweepMoves finds tracked articles that were moved while the move event was
// missed (e.g. before a restart): their submitted title is now a redirect.
// Each one is recorded at its new title and its counts are refreshed.
func (w *Watcher) sweepMoves() {
	byWiki := map[string][]string{}
	w.mu.Lock()
	for k, tg := range w.tracked {
		if _, known := w.movedTo[k]; !known {
			byWiki[tg.wikiURL] = append(byWiki[tg.wikiURL], tg.title)
		}
	}
	w.mu.Unlock()

	found := 0
	for wikiURL, titles := range byWiki {
		for i := 0; i < len(titles); i += 50 {
			batch := titles[i:min(i+50, len(titles))]
			moved, err := w.resolve(wikiURL, batch)
			if err != nil {
				log.Printf("[LiveCount] Checking %s for moved articles failed: %v", wikiURL, err)
				break
			}
			w.mu.Lock()
			for from, to := range moved {
				k := key(wikiURL, from)
				if _, ok := w.tracked[k]; ok {
					w.recordMove(k, wikiURL, to)
					w.pending[k] = time.Time{} // refresh on the next flush
					found++
				}
			}
			w.mu.Unlock()
		}
	}
	if found > 0 {
		log.Printf("[LiveCount] %d tracked articles were moved; following them at their new titles.", found)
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
		tg.ends = append(tg.ends, end.Time)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	w.mu.Lock()
	w.tracked = tracked
	// Forget the moves of articles no longer tracked (contest ended,
	// article deleted), so these maps don't grow for ever.
	for k := range w.movedTo {
		if tracked[k] == nil {
			delete(w.movedTo, k)
		}
	}
	for a, k := range w.alias {
		if tracked[k] == nil {
			delete(w.alias, a)
		}
	}
	w.mu.Unlock()
	return nil
}

// event is the part of a recentchange event the watcher needs.
type event struct {
	Type      string          `json:"type"`
	Namespace int             `json:"namespace"`
	Title     string          `json:"title"`
	ServerURL string          `json:"server_url"`
	Bot       bool            `json:"bot"`
	LogType   string          `json:"log_type"`
	LogAction string          `json:"log_action"`
	LogParams json.RawMessage `json:"log_params"`
}

// renameOf returns the names of a global account rename event: meta's
// gblrename/rename log. Each attached wiki also logs a local renameuser
// entry for it; those are ignored, so one rename is applied once.
func renameOf(ev event) (oldName, newName string, ok bool) {
	if ev.Type != "log" || ev.LogType != "gblrename" || ev.LogAction != "rename" ||
		strings.TrimSuffix(strings.TrimPrefix(ev.ServerURL, "https://"), "/") != "meta.wikimedia.org" {
		return "", "", false
	}
	var p struct {
		OldUser string `json:"olduser"`
		NewUser string `json:"newuser"`
	}
	if json.Unmarshal(ev.LogParams, &p) != nil || strings.TrimSpace(p.OldUser) == "" || strings.TrimSpace(p.NewUser) == "" {
		return "", "", false
	}
	return strings.TrimSpace(p.OldUser), strings.TrimSpace(p.NewUser), true
}

// handle records an edit to a tracked article (at its submitted title or the
// title it was moved to) for a debounced refresh, and follows page moves.
func (w *Watcher) handle(ev event, at time.Time) {
	// Renames are logged in the Special namespace, so before the filter below;
	// and outside w.mu, as they write to the database.
	if oldName, newName, ok := renameOf(ev); ok {
		if w.OnRename != nil {
			w.OnRename(oldName, newName)
		}
		return
	}
	if ev.Namespace != 0 {
		return
	}
	isEdit := ev.Type == "edit" || ev.Type == "new"
	isMove := ev.Type == "log" && ev.LogType == "move"
	if !isEdit && !isMove {
		return
	}
	k := key(ev.ServerURL, ev.Title)
	w.mu.Lock()
	defer w.mu.Unlock()
	if orig, ok := w.alias[k]; ok {
		k = orig
	}
	if _, ok := w.tracked[k]; !ok {
		return
	}
	if isMove {
		var p struct {
			Target string `json:"target"`
		}
		if json.Unmarshal(ev.LogParams, &p) != nil || strings.TrimSpace(p.Target) == "" {
			return
		}
		w.recordMove(k, ev.ServerURL, p.Target)
	}
	w.pending[k] = at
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
func (w *Watcher) follow(parent context.Context, lastID *string) error {
	// A connection that goes silent without closing would block the read
	// for ever; recentchange sends several events a second, so silence for
	// StreamIdle means the stream is dead.
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	idle := time.AfterFunc(StreamIdle, cancel)
	defer idle.Stop()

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
		idle.Reset(StreamIdle)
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
	if ctx.Err() != nil && parent.Err() == nil {
		return fmt.Errorf("no data for %s", StreamIdle)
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
	k := key(tg.wikiURL, tg.title)
	w.mu.Lock()
	current, moved := w.movedTo[k]
	w.mu.Unlock()
	if !moved {
		current = tg.title
	}
	info, err := w.fetch(tg.wikiURL, current)
	if err != nil {
		return err
	}
	if info != nil && info.Exists && info.IsRedirect {
		// Moved (the redirect left behind was edited, or the move happened
		// while we were not listening): count the page it points to, and
		// listen for edits there from now on.
		m, rerr := w.resolve(tg.wikiURL, []string{current})
		target := m[current]
		if rerr != nil || target == "" {
			return rerr // keep the last known counts, never the redirect's
		}
		w.mu.Lock()
		w.recordMove(k, tg.wikiURL, target)
		w.mu.Unlock()
		if info, err = w.fetch(tg.wikiURL, target); err != nil {
			return err
		}
		if info != nil && info.IsRedirect {
			return nil
		}
	}
	if info == nil || !info.Exists {
		return nil // deleted: keep the last known counts
	}
	var changed []int64
	for i, contestID := range tg.contestIDs {
		if end := tg.ends[i]; !end.IsZero() && time.Now().After(end) {
			continue // ended since the last reindex: counts are frozen
		}
		// Only rows whose counts differ, so a recount that changes nothing
		// leaves cached statistics alone.
		res, err := w.db.Exec(`
			UPDATE articles
			SET byte_count = ?, word_count = ?
			WHERE contest_id = ? AND title = ? AND status != 'validation_failed'
			  AND (byte_count IS NULL OR word_count IS NULL OR byte_count != ? OR word_count != ?)
		`, info.ByteSize, info.WordCount, contestID, tg.title, info.ByteSize, info.WordCount)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			changed = append(changed, contestID)
		}
	}
	if len(changed) > 0 {
		datagen.BumpContests(changed...) // cached statistics/standings of these contests must pick up the new counts
	}
	return nil
}
