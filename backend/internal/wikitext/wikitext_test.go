package wikitext

import "testing"

func TestCountRefs(t *testing.T) {
	if got := CountRefs("a<ref>x</ref> <ref name=b/> <!-- <ref>y</ref> --> <nowiki><ref></nowiki>"); got != 2 {
		t.Errorf("CountRefs = %d, want 2", got)
	}
}
