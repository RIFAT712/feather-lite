package database

import (
	"path/filepath"
	"slices"
	"testing"

	"feather-backend/internal/config"
)

// A campaign's scope is itself plus its live editions: never a deleted
// edition, and never a contest of another campaign.
func TestContestScope(t *testing.T) {
	db, err := Connect(&config.Config{DBType: "sqlite", DatabaseURL: filepath.Join(t.TempDir(), "scope.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	add := func(code, status string, parent any) int64 {
		res, err := db.Exec(`INSERT INTO contests (code, name, wiki_dbname, wiki_url, status, parent_contest_id, start_date, end_date)
			VALUES (?, ?, 'bnwiki', 'https://bn.wikipedia.org', ?, ?, '2026-12-01', '2026-12-31')`, code, code, status, parent)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		return id
	}
	camp := add("camp", "active", nil)
	live := add("live", "active", camp)
	add("gone", "deleted", camp)
	other := add("other", "active", nil)
	add("otherkid", "active", other)

	ph, args, err := db.ContestScope(camp)
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(args, func(a, b any) int { return int(a.(int64) - b.(int64)) })
	if ph != "?,?" || !slices.Equal(args, []any{camp, live}) {
		t.Fatalf("campaign scope = %q %v, want ?,? [%d %d]", ph, args, camp, live)
	}
	if ph, args, _ := db.ContestScope(live); ph != "?" || !slices.Equal(args, []any{live}) {
		t.Fatalf("edition scope = %q %v", ph, args)
	}
	if ph, args, _ := db.ContestScope(999); ph != "?" || !slices.Equal(args, []any{int64(999)}) {
		t.Fatalf("unknown contest scope = %q %v", ph, args)
	}
	if _, args, _ := db.ContestScope(camp); cap(args) != len(args) {
		t.Fatal("scope args must be clipped so callers can append safely")
	}
}
