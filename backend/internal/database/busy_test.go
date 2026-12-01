package database

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"feather-backend/internal/config"
)

// Regression test for the talk-queue jam: busy_timeout used to be set
// with a single db.Exec, i.e. on one pooled connection only. A write on
// any other connection while a writer held the lock failed instantly
// with SQLITE_BUSY, and the worker silently lost its status update.
func TestConcurrentWritersWaitInsteadOfFailingBusy(t *testing.T) {
	cfg := &config.Config{DBType: "sqlite", DatabaseURL: filepath.Join(t.TempDir(), "busy.db")}
	db, err := Connect(cfg)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	holder, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Close()

	// Take the write lock on one connection and keep it for a while.
	if _, err := holder.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		t.Fatalf("BEGIN IMMEDIATE: %v", err)
	}
	if _, err := holder.ExecContext(ctx, "INSERT INTO users (wiki_username, role) VALUES ('Holder', 'participant')"); err != nil {
		t.Fatal(err)
	}
	released := make(chan struct{})
	go func() {
		time.Sleep(700 * time.Millisecond)
		_, _ = holder.ExecContext(ctx, "COMMIT")
		close(released)
	}()

	// A different connection writes meanwhile: it must wait for the
	// lock (busy_timeout) rather than fail with "database is locked".
	other, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	start := time.Now()
	_, err = other.ExecContext(ctx, "INSERT INTO users (wiki_username, role) VALUES ('Waiter', 'participant')")
	<-released
	if err != nil {
		t.Fatalf("second writer failed instead of waiting (%v after %s)", err, time.Since(start))
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Fatalf("second writer did not wait for the lock (took %s)", time.Since(start))
	}

	var timeout int
	if err := other.QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&timeout); err != nil || timeout != 10000 {
		t.Fatalf("busy_timeout on a second connection = %d (%v), want 10000", timeout, err)
	}
}

func TestSQLiteDSN(t *testing.T) {
	if got := sqliteDSN("/data/feather.db"); !strings.HasPrefix(got, "/data/feather.db?_pragma=busy_timeout(10000)&") {
		t.Errorf("sqliteDSN plain path = %q", got)
	}
	if got := sqliteDSN("file:x.db?mode=rwc"); !strings.HasPrefix(got, "file:x.db?mode=rwc&_pragma=") {
		t.Errorf("sqliteDSN with query = %q", got)
	}
}
