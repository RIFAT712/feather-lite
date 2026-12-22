package handlers

import "testing"

func TestQuoteNoteKeepsTextAsWritten(t *testing.T) {
	cases := map[string]string{
		`plain note`: `"plain note"`,
		`তালিকায় "গ্যাব" নামের পদবি`: `"তালিকায় "গ্যাব" নামের পদবি"`,
		"  first line\nsecond line  ": "\"first line\nsecond line\"",
		`C:\path and a \ backslash`:   `"C:\path and a \ backslash"`,
	}
	for in, want := range cases {
		if got := quoteNote(in); got != want {
			t.Errorf("quoteNote(%q) = %q, want %q", in, got, want)
		}
	}
}
