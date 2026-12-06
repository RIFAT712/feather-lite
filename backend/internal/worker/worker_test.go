package worker

import (
	"encoding/base64"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"feather-backend/internal/config"
	"feather-backend/internal/database"
)

func TestFormatTemplates(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "single bare template",
			input:    "talk page",
			expected: []string{"{{talk page}}"},
		},
		{
			name:     "single wrapped template",
			input:    "{{talk page}}",
			expected: []string{"{{talk page}}"},
		},
		{
			name:  "multiple newline-separated templates",
			input: "{{talk page}}\n{{wiki loves earth}}",
			expected: []string{
				"{{talk page}}",
				"{{wiki loves earth}}",
			},
		},
		{
			name:  "multiple bare newline-separated templates with whitespace",
			input: "  talk page  \n\n  wiki loves earth \n",
			expected: []string{
				"{{talk page}}",
				"{{wiki loves earth}}",
			},
		},
		{
			name:  "JSON array format",
			input: `["talk page", "{{wiki loves earth}}"]`,
			expected: []string{
				"{{talk page}}",
				"{{wiki loves earth}}",
			},
		},
		{
			name:     "empty string",
			input:    "",
			expected: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result := FormatTemplates(tc.input)
			if len(tc.expected) == 0 && len(result) == 0 {
				return
			}
			if !reflect.DeepEqual(result, tc.expected) {
				t.Errorf("FormatTemplates(%q) = %v, want %v", tc.input, result, tc.expected)
			}
		})
	}
}

func TestGetBackoffSeconds(t *testing.T) {
	tests := []struct {
		attempts int
		expected int
	}{
		{0, 15},
		{1, 15},
		{2, 45},
		{3, 120},
		{4, 300},
		{5, 600},
		{10, 900},
	}

	for _, tc := range tests {
		got := getBackoffSeconds(tc.attempts)
		if got != tc.expected {
			t.Errorf("getBackoffSeconds(%d) = %d, want %d", tc.attempts, got, tc.expected)
		}
	}
}

func TestSubstitutePlaceholders(t *testing.T) {
	templates := []string{
		"{{Talk page}}",
		"{{Wiki Loves Earth $YEAR|user=$USER|article=$TITLE}}",
		"{{$CONTEST|author=$SUBMITTER}}",
	}

	res := SubstitutePlaceholders(templates, "R1F4T", "Shundorbon", "WLE Contest", "2026")

	expected := []string{
		"{{Talk page}}",
		"{{Wiki Loves Earth 2026|user=R1F4T|article=Shundorbon}}",
		"{{WLE Contest|author=R1F4T}}",
	}

	for i := range expected {
		if res[i] != expected[i] {
			t.Errorf("res[%d] = %q, want %q", i, res[i], expected[i])
		}
	}
}

func TestGetTalkEditSummary(t *testing.T) {
	templates := []string{"{{আলাপ পাতা}}"}

	// Bengali by wikiLang
	bnSummary := GetTalkEditSummary("bn", "https://bn.wikipedia.org", templates)
	expectedBn := "[[:m:Feather|ফেদার]]-এর মাধ্যমে প্রতিযোগিতার টেমপ্লেট যুক্ত করা হচ্ছে: {{আলাপ পাতা}}"
	if bnSummary != expectedBn {
		t.Errorf("GetTalkEditSummary(bn) = %q, want %q", bnSummary, expectedBn)
	}

	// Bengali inferred by wikiURL
	bnInferred := GetTalkEditSummary("", "https://bn.wikipedia.org", templates)
	if bnInferred != expectedBn {
		t.Errorf("GetTalkEditSummary(inferred bn) = %q, want %q", bnInferred, expectedBn)
	}

	// English default
	enSummary := GetTalkEditSummary("en", "https://en.wikipedia.org", []string{"{{Talk page}}"})
	expectedEn := "Adding contest templates via [[:m:Feather|Feather]]: {{Talk page}}"
	if enSummary != expectedEn {
		t.Errorf("GetTalkEditSummary(en) = %q, want %q", enSummary, expectedEn)
	}
}

func TestAuthHoldShouldFail(t *testing.T) {
	if authHoldShouldFail(1) || authHoldShouldFail(2) {
		t.Errorf("authHoldShouldFail should be false for attempts 1-2, so a transient expiry is held, not failed")
	}
	if !authHoldShouldFail(3) || !authHoldShouldFail(8) {
		t.Errorf("authHoldShouldFail should be true from attempt 3, so an expired submitter session does not loop forever in 'queued'")
	}
}

func TestRateLimitDelay(t *testing.T) {
	now := time.Now()
	if d := rateLimitDelay(time.Time{}, now); d != 0 {
		t.Errorf("rateLimitDelay with no previous edit = %v, want 0", d)
	}
	if d := rateLimitDelay(now.Add(-10*time.Second), now); d != 0 {
		t.Errorf("rateLimitDelay 10s after last edit = %v, want 0", d)
	}
	if d := rateLimitDelay(now.Add(-1*time.Second), now); d < 1500*time.Millisecond || d > 2500*time.Millisecond {
		t.Errorf("rateLimitDelay 1s after last edit = %v, want about 2s", d)
	}
}

// testJWT builds a minimal unsigned JWT whose payload carries only
// exp, so mwclient.IsTokenExpired can be tested without a real token.
func testJWT(t *testing.T, exp int64) string {
	t.Helper()
	payload, err := json.Marshal(map[string]int64{"exp": exp})
	if err != nil {
		t.Fatalf("marshal JWT payload: %v", err)
	}
	enc := base64.RawURLEncoding.EncodeToString
	return enc([]byte(`{"alg":"none"}`)) + "." + enc(payload) + "."
}

func TestProcessNextJobUsesSubmitterTokenNotCreatorToken(t *testing.T) {
	cfg := &config.Config{DBType: "sqlite", DatabaseURL: ":memory:", OwnerUsername: "PlatformOwner"} // the creator is not the owner; only the owner is a fallback
	db, err := database.Connect(cfg)
	if err != nil {
		t.Fatalf("database.Connect: %v", err)
	}
	defer db.Close()

	// Contest creator has a VALID token; the submitter's token is
	// expired and has no refresh token. Old code would have used the
	// creator's token (and tried a real MediaWiki edit); new code must
	// hold/fail on the submitter's session instead, without any
	// network call.
	creatorToken := testJWT(t, time.Now().Add(24*time.Hour).Unix())
	submitterToken := testJWT(t, time.Now().Add(-1*time.Hour).Unix())
	if _, err := db.Exec(`INSERT INTO users (wiki_username, role, oauth_access_token, oauth_refresh_token) VALUES ('CreatorUser', 'participant', ?, '')`, creatorToken); err != nil {
		t.Fatalf("insert creator: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO users (wiki_username, role, oauth_access_token, oauth_refresh_token) VALUES ('SubmitterUser', 'participant', ?, '')`, submitterToken); err != nil {
		t.Fatalf("insert submitter: %v", err)
	}
	res, err := db.Exec(`INSERT INTO contests (code, name, wiki_url, wiki_lang, start_date, end_date, status, add_talk_template, talk_template_name, created_by_id)
		VALUES ('test1', 'Test Contest', 'https://bn.wikipedia.org', 'bn', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, 'active', 1, 'TestTemplate', 1)`)
	if err != nil {
		t.Fatalf("insert contest: %v", err)
	}
	contestID, _ := res.LastInsertId()
	res, err = db.Exec(`INSERT INTO articles (contest_id, title, submitter_id, status) VALUES (?, 'Test Article', 2, 'pending')`, contestID)
	if err != nil {
		t.Fatalf("insert article: %v", err)
	}
	articleID, _ := res.LastInsertId()
	if _, err := db.Exec(`INSERT INTO talk_page_jobs (contest_id, article_id, title, status, attempts, error) VALUES (?, ?, 'Test Article', 'queued', 0, '')`, contestID, articleID); err != nil {
		t.Fatalf("insert job: %v", err)
	}

	w := NewTalkQueueWorker(db.DB, cfg)

	// Hold 1 and 2: job stays queued with a submitter-auth error.
	for hold := 1; hold <= 2; hold++ {
		w.processNextJob()
		var status, jobErr string
		var attempts int
		if err := db.QueryRow(`SELECT status, attempts, error FROM talk_page_jobs WHERE article_id = ?`, articleID).Scan(&status, &attempts, &jobErr); err != nil {
			t.Fatalf("query job after hold %d: %v", hold, err)
		}
		if status != "queued" || attempts != hold {
			t.Fatalf("after hold %d: status=%q attempts=%d, want queued/%d", hold, status, attempts, hold)
		}
		if jobErr == "" {
			t.Fatalf("after hold %d: expected a submitter-auth error, got empty error", hold)
		}
		// Simulate the 300s backoff elapsing so the next hold can run.
		if _, err := db.Exec(`UPDATE talk_page_jobs SET retry_after = NULL WHERE article_id = ?`, articleID); err != nil {
			t.Fatalf("clear retry_after: %v", err)
		}
	}

	// Hold 3: job is marked failed, not looped forever in queued.
	w.processNextJob()
	var status, jobErr string
	var attempts int
	if err := db.QueryRow(`SELECT status, attempts, error FROM talk_page_jobs WHERE article_id = ?`, articleID).Scan(&status, &attempts, &jobErr); err != nil {
		t.Fatalf("query job after hold 3: %v", err)
	}
	if status != "failed" || attempts != 3 {
		t.Fatalf("after hold 3: status=%q attempts=%d, want failed/3", status, attempts)
	}
	if jobErr == "" {
		t.Fatalf("after hold 3: expected a submitter-auth error, got empty error")
	}
}

// A talk template setting must never prepend arbitrary wikitext.
func TestTalkTemplatesCannotInjectWikitext(t *testing.T) {
	// The seven template settings live on 5 Dec 2026 all stay valid.
	for _, ok := range []string{"hello", "{{আলাপ পাতা}}", "আলাপ পাতা/উইকিঅভিধান ভুক্তি প্রতিযোগিতা ২০২৬",
		"{{Contest|user=$USER|year={{CURRENTYEAR}}}}", "{{{{Nested}}}}"} {
		if bad := InvalidTalkTemplates(ok); len(bad) != 0 {
			t.Errorf("valid template %q refused", ok)
		}
	}
	for _, evil := range []string{"X}} spam {{Y", "X}} [[Category:Spam]]", "{{A}}{{B}}", "X<!--", "}}{{", "X}"} {
		if bad := InvalidTalkTemplates(evil); len(bad) == 0 {
			t.Errorf("injection %q accepted", evil)
		}
	}
	if got := FormatTemplates("{{Good}}\nX}} spam {{Y"); !reflect.DeepEqual(got, []string{"{{Good}}"}) {
		t.Errorf("FormatTemplates kept an injected template: %q", got)
	}
	got := SubstitutePlaceholders([]string{"{{T|$CONTEST}}"}, "U", "P", "Name}} spam {{X|y", "2026")
	if !reflect.DeepEqual(got, []string{"{{T|Name spam Xy}}"}) {
		t.Errorf("contest name escaped the template: %q", got)
	}
}
