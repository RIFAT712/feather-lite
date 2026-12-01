package config

import "testing"

func TestDevLoginEnabled(t *testing.T) {
	cases := []struct {
		flag, clientID, callback string
		want                     bool
	}{
		{"", "", "http://localhost:8080/auth/callback", true},                // local dev, no OAuth consumer
		{"", "", "http://127.0.0.1:8080/auth/callback", true},                //
		{"", "abc123", "https://feather.toolforge.org/auth/callback", false}, // Toolforge
		{"", "", "https://feather.toolforge.org/auth/callback", false},       // misconfigured prod: still off
		{"", "abc123", "http://localhost:8080/auth/callback", false},         // real OAuth configured locally
		{"1", "abc123", "https://feather.toolforge.org/auth/callback", true}, // explicit opt-in
		{"0", "", "https://evil.localhost.example.org/auth/callback", false}, // host must be exactly local
	}
	for _, c := range cases {
		if got := devLoginEnabled(c.flag, c.clientID, c.callback); got != c.want {
			t.Errorf("devLoginEnabled(%q, %q, %q) = %v, want %v", c.flag, c.clientID, c.callback, got, c.want)
		}
	}
}

func TestLoadOrCreateSecretPersists(t *testing.T) {
	path := t.TempDir() + "/secret"
	a := loadOrCreateSecret(path)
	b := loadOrCreateSecret(path)
	if len(a) != 64 || a != b {
		t.Fatalf("secret not generated/persisted: %q vs %q", a, b)
	}
	if a == "feather-development-secret-key-change-in-prod" {
		t.Fatal("public fallback key used")
	}
}

func TestMySQLDSN(t *testing.T) {
	t.Setenv("MYSQL_DSN", "")
	t.Setenv("TOOL_TOOLSDB_USER", "s57924")
	t.Setenv("TOOL_TOOLSDB_PASSWORD", "p@ss:word")
	t.Setenv("MYSQL_HOST", "")
	t.Setenv("MYSQL_DATABASE", "")
	got := mysqlDSN("/data/project/feather/feather.db")
	want := "s57924:p@ss:word@tcp(tools.db.svc.wikimedia.cloud:3306)/s57924__feather_lite?" + mysqlParams
	if got != want {
		t.Errorf("mysqlDSN from ToolsDB creds = %q, want %q", got, want)
	}
	if r := RedactDSN(got); r != "s57924:***@tcp(tools.db.svc.wikimedia.cloud:3306)/s57924__feather_lite" {
		t.Errorf("RedactDSN = %q", r)
	}
	if got := mysqlDSN("u:p@tcp(localhost:3306)/x?tls=false"); got != "u:p@tcp(localhost:3306)/x?tls=false&"+mysqlParams {
		t.Errorf("explicit DSN = %q", got)
	}
	t.Setenv("MYSQL_DSN", "a:b@tcp(h:1)/d?parseTime=true")
	if got := mysqlDSN(""); got != "a:b@tcp(h:1)/d?parseTime=true" {
		t.Errorf("MYSQL_DSN = %q", got)
	}
}
