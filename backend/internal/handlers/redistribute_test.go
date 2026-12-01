package handlers

import (
	"testing"
	"time"

	"feather-backend/internal/balancer"
	"feather-backend/internal/config"
	"feather-backend/internal/database"
)

// 100 pending articles all on jury A, none on jury B: a full
// redistribution must split them evenly, not move everything to B.
func TestBalanceArticlesFullRedistributionIsEven(t *testing.T) {
	cfg := &config.Config{DBType: "sqlite", DatabaseURL: ":memory:", OwnerUsername: "Owner"}
	db, err := database.Connect(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	mustID := func(q string, args ...any) int64 {
		t.Helper()
		res, err := db.Exec(q, args...)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		return id
	}
	juryA := mustID(`INSERT INTO users (wiki_username, role) VALUES ('JuryA', 'jury')`)
	juryB := mustID(`INSERT INTO users (wiki_username, role) VALUES ('JuryB', 'jury')`)
	sub := mustID(`INSERT INTO users (wiki_username, role) VALUES ('Writer', 'participant')`)
	contestID := mustID(`INSERT INTO contests (code, name, wiki_url, wiki_lang, start_date, end_date, status, created_by_id, distribute_jury_queue)
		VALUES ('bal', 'Bal', 'https://bn.wikipedia.org', 'bn', ?, ?, 'active', ?, 1)`, time.Now(), time.Now().Add(time.Hour), juryA)
	mustID(`INSERT INTO contest_juries (contest_id, user_id) VALUES (?, ?)`, contestID, juryA)
	mustID(`INSERT INTO contest_juries (contest_id, user_id) VALUES (?, ?)`, contestID, juryB)

	var items []balancer.ArticleItem
	for i := 0; i < 100; i++ {
		id := mustID(`INSERT INTO articles (contest_id, title, submitter_id, status, assigned_to_id) VALUES (?, ?, ?, 'pending', ?)`,
			contestID, "A"+string(rune('a'+i%26))+time.Now().Format("150405.000000000"), sub, juryA)
		items = append(items, balancer.ArticleItem{ArticleID: id, SubmitterID: sub, CurrentOwnerID: juryA})
	}

	h := New(cfg, db, nil)
	h.balanceArticles(contestID, items)

	count := func(jury int64) (n int) {
		_ = db.QueryRow(`SELECT COUNT(*) FROM articles WHERE contest_id = ? AND assigned_to_id = ?`, contestID, jury).Scan(&n)
		return
	}
	if a, b := count(juryA), count(juryB); a != 50 || b != 50 {
		t.Fatalf("after redistribution A=%d B=%d, want 50/50", a, b)
	}
}
