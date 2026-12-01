// Command migrate-mysql copies a Feather SQLite database into MariaDB
// (Toolforge ToolsDB) and verifies the copy row by row.
//
// It never modifies the SQLite file. Run it on a SNAPSHOT copied while the
// webservice is stopped (feather.db plus its -wal/-shm), never on the live
// file from the bastion.
//
//	migrate-mysql -sqlite /data/project/feather/migrate/feather.db \
//	              -database s57924__feather_staging -mycnf ~/replica.my.cnf [-replace]
//
// Steps: integrity_check on the source; create the MariaDB schema; refuse a
// non-empty target unless -replace; copy every table in id order with ids
// and NULLs preserved and dates normalized to UTC "YYYY-MM-DD HH:MM:SS";
// then compare row counts and a checksum of every row (source vs target),
// AUTO_INCREMENT, and the spot checks from the migration guide.
// Exit code 0 only when everything matches. OAuth tokens are never printed.
package main

import (
	"bufio"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"flag"
	"fmt"
	"log"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "modernc.org/sqlite"

	"feather-backend/internal/database"
)

// Tables in dependency order (no FK constraints exist, the order just
// keeps the load readable).
var tables = []string{
	"users", "contests", "contest_juries", "contest_organizers", "contest_jury_restrictions",
	"articles", "reviews", "talk_page_jobs", "notifications", "article_messages",
	"community_chat_messages", "user_chat_moderation", "schema_migrations",
}

const batchSize = 500

type column struct {
	name     string
	dataType string // MariaDB DATA_TYPE: datetime, bigint, int, varchar, text
	nullable bool
}

func main() {
	sqlitePath := flag.String("sqlite", "", "SQLite snapshot to copy from (a copy, not the live file)")
	dbName := flag.String("database", "", "target database, e.g. s57924__feather_lite")
	mycnf := flag.String("mycnf", "", "MySQL option file with [client] user/password (e.g. ~/replica.my.cnf)")
	host := flag.String("host", "tools.db.svc.wikimedia.cloud", "MariaDB host")
	port := flag.Int("port", 3306, "MariaDB port")
	replace := flag.Bool("replace", false, "empty the target tables first (staging re-runs)")
	verifyOnly := flag.Bool("verify-only", false, "only compare source and target, do not load")
	flag.Parse()
	if *sqlitePath == "" || *dbName == "" {
		flag.Usage()
		os.Exit(2)
	}

	user, pass := os.Getenv("TOOL_TOOLSDB_USER"), os.Getenv("TOOL_TOOLSDB_PASSWORD")
	if *mycnf != "" {
		u, p, err := readMyCnf(*mycnf)
		if err != nil {
			log.Fatalf("reading %s: %v", *mycnf, err)
		}
		user, pass = u, p
	}
	if user == "" {
		log.Fatal("no MariaDB credentials: pass -mycnf or set TOOL_TOOLSDB_USER/TOOL_TOOLSDB_PASSWORD")
	}
	if !strings.HasPrefix(*dbName, user+"__") && *host == "tools.db.svc.wikimedia.cloud" {
		log.Fatalf("on ToolsDB the database name must start with %q", user+"__")
	}

	t0 := time.Now()
	src, err := sql.Open("sqlite", *sqlitePath)
	if err != nil {
		log.Fatal(err)
	}
	defer src.Close()
	src.SetMaxOpenConns(1)

	step("1/5", "integrity_check on the SQLite source")
	var ic string
	if err := src.QueryRow("PRAGMA integrity_check").Scan(&ic); err != nil || ic != "ok" {
		log.Fatalf("source failed integrity_check (%q, %v): rebuild it with scripts/repair_sqlite.py first", ic, err)
	}
	fmt.Println("      ok")

	server := fmt.Sprintf("%s:%s@tcp(%s:%d)/", user, pass, *host, *port)
	params := "?parseTime=true&loc=UTC&charset=utf8mb4&collation=utf8mb4_bin&clientFoundRows=true&timeout=10s&time_zone=%27%2B00%3A00%27"
	admin, err := sql.Open("mysql", server+params)
	if err != nil {
		log.Fatal(err)
	}
	if _, err := admin.Exec("CREATE DATABASE IF NOT EXISTS `" + *dbName + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		log.Fatalf("create database: %v", err)
	}
	admin.Close()
	dst, err := sql.Open("mysql", server+*dbName+params)
	if err != nil {
		log.Fatal(err)
	}
	defer dst.Close()
	dst.SetMaxOpenConns(2)

	if !*verifyOnly {
		step("2/5", "create the MariaDB schema in "+*dbName)
		for _, stmt := range database.MySQLSchemaStatements() {
			if _, err := dst.Exec(stmt); err != nil {
				log.Fatalf("schema: %v\n%s", err, stmt)
			}
		}
		fmt.Println("      ok")

		step("3/5", "copy tables")
		for _, t := range tables {
			var n int
			if err := dst.QueryRow("SELECT COUNT(*) FROM `" + t + "`").Scan(&n); err != nil {
				log.Fatalf("%s: %v", t, err)
			}
			if n > 0 && !*replace {
				log.Fatalf("target table %s already has %d rows; use -replace for a staging re-run (never on a live database)", t, n)
			}
			if n > 0 {
				if _, err := dst.Exec("DELETE FROM `" + t + "`"); err != nil {
					log.Fatalf("emptying %s: %v", t, err)
				}
			}
		}
		for _, t := range tables {
			copied, fixed, err := copyTable(src, dst, *dbName, t)
			if err != nil {
				log.Fatalf("copying %s: %v", t, err)
			}
			msg := fmt.Sprintf("      %-26s %7d rows", t, copied)
			if fixed > 0 {
				msg += fmt.Sprintf("  (%d date values normalized to UTC)", fixed)
			}
			fmt.Println(msg)
		}
	}

	step("4/5", "verify: row counts and per-row checksums (source vs target)")
	bad := 0
	for _, t := range tables {
		cols, err := targetColumns(dst, *dbName, t)
		if err != nil {
			log.Fatal(err)
		}
		sCount, sSum, err := checksum(src, t, cols, true)
		if err != nil {
			log.Fatalf("source checksum %s: %v", t, err)
		}
		dCount, dSum, err := checksum(dst, t, cols, false)
		if err != nil {
			log.Fatalf("target checksum %s: %v", t, err)
		}
		state := "OK"
		if sCount != dCount || sSum != dSum {
			state = "MISMATCH"
			bad++
		}
		fmt.Printf("      %-26s source %7d  target %7d  checksum %s  %s\n", t, sCount, dCount, dSum[:12], state)
	}

	step("5/5", "spot checks")
	bad += spotChecks(dst, *dbName)

	fmt.Printf("\nfinished in %.1fs\n", time.Since(t0).Seconds())
	if bad > 0 {
		fmt.Printf("VERIFICATION FAILED (%d problem(s)) - do not switch the app to this database\n", bad)
		os.Exit(1)
	}
	fmt.Println("MIGRATION VERIFIED OK")
}

func step(n, msg string) { fmt.Printf("[%s] %s\n", n, msg) }

func readMyCnf(path string) (string, string, error) {
	if strings.HasPrefix(path, "~/") {
		home, _ := os.UserHomeDir()
		path = home + path[1:]
	}
	f, err := os.Open(path)
	if err != nil {
		return "", "", err
	}
	defer f.Close()
	var user, pass string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `'"`)
		switch strings.TrimSpace(k) {
		case "user":
			user = v
		case "password":
			pass = v
		}
	}
	return user, pass, sc.Err()
}

func targetColumns(dst *sql.DB, db, table string) ([]column, error) {
	rows, err := dst.Query(`SELECT COLUMN_NAME, DATA_TYPE, IS_NULLABLE FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ? ORDER BY ORDINAL_POSITION`, db, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []column
	for rows.Next() {
		var c column
		var nullable string
		if err := rows.Scan(&c.name, &c.dataType, &nullable); err != nil {
			return nil, err
		}
		c.nullable = nullable == "YES"
		cols = append(cols, c)
	}
	return cols, rows.Err()
}

func sourceColumns(src *sql.DB, table string) (map[string]bool, error) {
	rows, err := src.Query("PRAGMA table_info(`" + table + "`)")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var dflt any
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		out[name] = true
	}
	return out, rows.Err()
}

func copyTable(src, dst *sql.DB, db, table string) (int, int, error) {
	tcols, err := targetColumns(dst, db, table)
	if err != nil {
		return 0, 0, err
	}
	scols, err := sourceColumns(src, table)
	if err != nil {
		return 0, 0, err
	}
	if len(scols) == 0 {
		return 0, 0, nil // table does not exist in this SQLite file
	}
	var cols []column
	have := map[string]bool{}
	for _, c := range tcols {
		if scols[c.name] {
			cols = append(cols, c)
			have[c.name] = true
		}
	}
	var missing []string
	for name := range scols {
		if !have[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return 0, 0, fmt.Errorf("SQLite columns %v have no MariaDB column; add them to schema_mysql.sql first (no data may be dropped)", missing)
	}

	names := make([]string, len(cols))
	for i, c := range cols {
		names[i] = "`" + c.name + "`"
	}
	order := "rowid"
	if have["id"] {
		order = "id"
	}
	rows, err := src.Query("SELECT " + strings.Join(names, ", ") + " FROM `" + table + "` ORDER BY " + order)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	rowPH := "(" + strings.TrimSuffix(strings.Repeat("?, ", len(cols)), ", ") + ")"
	insertPrefix := "INSERT INTO `" + table + "` (" + strings.Join(names, ", ") + ") VALUES "
	var batch []any
	nInBatch, copied, fixed := 0, 0, 0
	flush := func() error {
		if nInBatch == 0 {
			return nil
		}
		q := insertPrefix + strings.TrimSuffix(strings.Repeat(rowPH+", ", nInBatch), ", ")
		if _, err := dst.Exec(q, batch...); err != nil {
			return fmt.Errorf("batch ending at row %d: %w", copied, err)
		}
		batch, nInBatch = batch[:0], 0
		return nil
	}
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return copied, fixed, err
		}
		for i, c := range cols {
			v, changed, err := convert(vals[i], c)
			if err != nil {
				return copied, fixed, fmt.Errorf("row %d column %s: %w", copied+1, c.name, err)
			}
			if changed {
				fixed++
			}
			batch = append(batch, v)
		}
		nInBatch++
		copied++
		if nInBatch == batchSize {
			if err := flush(); err != nil {
				return copied, fixed, err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return copied, fixed, err
	}
	return copied, fixed, flush()
}

const sqlDateTime = "2006-01-02 15:04:05"

var zoneAbbrev = regexp.MustCompile(`^(.*\s[+-]\d{4})\s+\S+$`)

// parseAnyTime parses the date formats found in Feather's SQLite file:
// "YYYY-MM-DD HH:MM:SS", RFC3339, and Go time.String() output such as
// "2026-12-01 10:00:00.1234 +0600 +06 m=+300.0".
func parseAnyTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, " m="); i >= 0 {
		s = s[:i]
	}
	if m := zoneAbbrev.FindStringSubmatch(s); m != nil {
		s = m[1]
	}
	for _, l := range []string{
		sqlDateTime, "2006-01-02 15:04:05.999999999", time.RFC3339Nano, "2006-01-02T15:04:05",
		"2006-01-02 15:04:05.999999999 -0700", "2006-01-02 15:04:05 -0700", "2006-01-02",
	} {
		if t, err := time.Parse(l, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

// convert maps a SQLite value to what the MariaDB column needs. Dates become
// UTC "YYYY-MM-DD HH:MM:SS" ("changed" is true only when the text differs).
func convert(v any, c column) (any, bool, error) {
	if v == nil {
		return nil, false, nil
	}
	switch c.dataType {
	case "datetime", "timestamp", "date":
		switch x := v.(type) {
		case time.Time:
			// "changed" when the stored value was not already a plain UTC second.
			return x.UTC().Format(sqlDateTime), x.Location() != time.UTC || x.Nanosecond() != 0, nil
		case string, []byte:
			s := strings.TrimSpace(fmt.Sprint(asString(x)))
			if s == "" {
				if c.nullable {
					return nil, true, nil
				}
				return nil, false, fmt.Errorf("empty date in NOT NULL column")
			}
			t, ok := parseAnyTime(s)
			if !ok {
				if c.nullable {
					return nil, true, nil
				}
				return nil, false, fmt.Errorf("unparseable date %q in NOT NULL column", s)
			}
			out := t.Format(sqlDateTime)
			return out, out != s, nil
		case int64:
			return time.Unix(x, 0).UTC().Format(sqlDateTime), true, nil
		}
	case "bigint", "int", "tinyint", "smallint":
		switch x := v.(type) {
		case int64:
			return x, false, nil
		case bool:
			if x {
				return int64(1), false, nil
			}
			return int64(0), false, nil
		case string, []byte:
			n, err := strconv.ParseInt(strings.TrimSpace(asString(x)), 10, 64)
			if err != nil {
				return nil, false, fmt.Errorf("non-integer %q in integer column", asString(x))
			}
			return n, true, nil
		case float64:
			return int64(x), true, nil
		}
	default:
		switch x := v.(type) {
		case []byte:
			return string(x), false, nil
		case time.Time:
			return x.UTC().Format(sqlDateTime), true, nil
		}
	}
	return v, false, nil
}

func asString(v any) string {
	if b, ok := v.([]byte); ok {
		return string(b)
	}
	return fmt.Sprint(v)
}

// checksum reads every row of table in id order, normalizes each value the
// same way for both databases, and hashes the result.
func checksum(db *sql.DB, table string, cols []column, isSource bool) (int, string, error) {
	if isSource {
		scols, err := sourceColumns(db, table)
		if err != nil {
			return 0, "", err
		}
		if len(scols) == 0 {
			return 0, hex.EncodeToString(sha256.New().Sum(nil)), nil
		}
		var keep []column
		for _, c := range cols {
			if scols[c.name] {
				keep = append(keep, c)
			}
		}
		cols = keep
	}
	names := make([]string, len(cols))
	hasID := false
	for i, c := range cols {
		names[i] = "`" + c.name + "`"
		hasID = hasID || c.name == "id"
	}
	order := "1"
	if hasID {
		order = "id"
	}
	rows, err := db.Query("SELECT " + strings.Join(names, ", ") + " FROM `" + table + "` ORDER BY " + order)
	if err != nil {
		return 0, "", err
	}
	defer rows.Close()
	h := sha256.New()
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	n := 0
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return n, "", err
		}
		for i, c := range cols {
			v, _, err := convert(vals[i], c)
			if err != nil {
				return n, "", err
			}
			if v == nil {
				fmt.Fprint(h, "\x00NULL\x00")
			} else {
				fmt.Fprintf(h, "%v\x00", v)
			}
		}
		fmt.Fprint(h, "\x01")
		n++
	}
	return n, hex.EncodeToString(h.Sum(nil)), rows.Err()
}

func spotChecks(dst *sql.DB, db string) int {
	bad := 0
	check := func(label string, ok bool, detail string) {
		state := "OK"
		if !ok {
			state = "FAIL"
			bad++
		}
		fmt.Printf("      %-58s %s %s\n", label, state, detail)
	}
	var created string
	if err := dst.QueryRow("SELECT DATE_FORMAT(created_at, '%Y-%m-%d %H:%i:%s') FROM talk_page_jobs WHERE id = 13406").Scan(&created); err == nil {
		check("talk job 13406 created_at preserved", created == "2026-11-26 06:34:21", created)
	}
	for _, id := range []int{13425, 13426} {
		var st string
		if err := dst.QueryRow("SELECT status FROM talk_page_jobs WHERE id = ?", id).Scan(&st); err == nil {
			check(fmt.Sprintf("talk job %d kept as done (repaired duplicate)", id), st == "done", st)
		}
	}
	// Bengali round-trip: pick recent titles in Go (REGEXP ranges do not work
	// under the binary collation). Fails if no Bengali title is found at all.
	isBengali := func(r rune) bool { return r >= 0x0980 && r <= 0x09FF }
	found := ""
	if rows, err := dst.Query("SELECT title FROM articles ORDER BY id DESC LIMIT 500"); err == nil {
		for rows.Next() {
			var t string
			if rows.Scan(&t) == nil && found == "" && strings.IndexFunc(t, isBengali) >= 0 {
				found = t
			}
		}
		rows.Close()
	}
	check("Bengali text round-trips (no ? or mojibake)",
		found != "" && !strings.ContainsRune(found, '?') && !strings.ContainsRune(found, '\uFFFD'), found)
	for _, t := range tables {
		if t == "schema_migrations" {
			continue
		}
		var maxID sql.NullInt64
		var autoInc sql.NullInt64
		_ = dst.QueryRow("SELECT MAX(id) FROM `" + t + "`").Scan(&maxID)
		_ = dst.QueryRow("SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?", db, t).Scan(&autoInc)
		if maxID.Valid {
			check("AUTO_INCREMENT above MAX(id) in "+t, autoInc.Valid && autoInc.Int64 > maxID.Int64, fmt.Sprintf("max %d, next %d", maxID.Int64, autoInc.Int64))
		}
	}
	// Orphans are reported, not fixed: SQLite never enforced foreign keys, so
	// historical orphans are expected and the counts must equal the source's.
	for _, q := range []struct{ label, sql string }{
		{"articles without submitter (info)", "SELECT COUNT(*) FROM articles a LEFT JOIN users u ON a.submitter_id = u.id WHERE u.id IS NULL"},
		{"reviews without article (info)", "SELECT COUNT(*) FROM reviews r LEFT JOIN articles a ON r.article_id = a.id WHERE a.id IS NULL"},
		{"talk jobs without article (info)", "SELECT COUNT(*) FROM talk_page_jobs j LEFT JOIN articles a ON j.article_id = a.id WHERE a.id IS NULL"},
	} {
		var n int
		_ = dst.QueryRow(q.sql).Scan(&n)
		fmt.Printf("      %-58s %d\n", q.label, n)
	}
	return bad
}
