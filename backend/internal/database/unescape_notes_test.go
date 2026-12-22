package database

import "testing"

func TestUnescapeGoQuotedNote(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{
			`MdsShakil reviewed and marked this article as Rejected: "তালিকায় \"গ্যাব\" নামের\nপদবি"`,
			"MdsShakil reviewed and marked this article as Rejected: \"তালিকায় \"গ্যাব\" নামের\nপদবি\"",
			true,
		},
		{
			`A completed the re-review and marked the article as Accepted: "ok \"fine\""`,
			`A completed the re-review and marked the article as Accepted: "ok "fine""`,
			true,
		},
		{
			`B requested a re-review: "fixed the \"refs\"" (Refreshed metrics: 500 words, 3000 bytes)`,
			`B requested a re-review: "fixed the "refs"" (Refreshed metrics: 500 words, 3000 bytes)`,
			true,
		},
		{`C commented: "see \"this\"..."`, `C commented: "see "this"..."`, true},
		// Nothing escaped: left alone.
		{`D reviewed and marked this article as Accepted: "good work"`, `D reviewed and marked this article as Accepted: "good work"`, false},
		// Not a message the old code wrote: left alone.
		{`a path C:\temp in a user message`, `a path C:\temp in a user message`, false},
	}
	for _, c := range cases {
		got, ok := unescapeGoQuotedNote(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("unescapeGoQuotedNote(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}
