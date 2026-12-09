package handlers

import (
	"testing"
	"time"
)

// A +06:00 contest's 20:00 UTC submission happened at 02:00 the next day.
func TestLocalWeekdayHour(t *testing.T) {
	dhaka, err := time.LoadLocation("Asia/Dhaka")
	if err != nil {
		t.Skip("no tzdata:", err)
	}
	wd, hr, ok := localWeekdayHour("2026-12-06 20:15", dhaka) // a Sunday in UTC
	if !ok || wd != int(time.Monday) || hr != 2 {
		t.Fatalf("got weekday %d hour %d ok %v, want Monday (1) 02", wd, hr, ok)
	}
	if _, _, ok := localWeekdayHour("2026-12-06", dhaka); ok {
		t.Fatal("a date without a time must be skipped")
	}
}

func TestWordHistogram(t *testing.T) {
	if got := wordHistogram(map[int]int{}); len(got) != 0 {
		t.Fatalf("empty contest: %v", got)
	}
	// 99 articles between 0 and 1,900 words and one of 40,000: the outlier
	// gets an "and above" band instead of stretching the chart to 40k.
	counts := map[int]int{40000: 1}
	for i := 0; i < 99; i++ {
		counts[i*20]++
	}
	got := wordHistogram(counts)
	sum := 0
	for _, b := range got {
		sum += b.Count
	}
	last := got[len(got)-1]
	if sum != 100 || last.To != 0 || last.Count != 1 || len(got) > 11 {
		t.Fatalf("histogram = %+v (sum %d)", got, sum)
	}
	if got[0].From != 0 || got[0].To != got[1].From {
		t.Fatalf("bands must start at 0 and touch: %+v", got[:2])
	}
	// No outlier: no open-ended band.
	if g := wordHistogram(map[int]int{100: 3, 450: 2}); g[len(g)-1].To == 0 {
		t.Fatalf("unexpected open band: %+v", g)
	}
}
