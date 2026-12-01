package main

import (
	"testing"
	"time"
)

func TestParseAnyTime(t *testing.T) {
	cases := map[string]string{
		"2026-11-26 06:34:21":                                 "2026-11-26 06:34:21", // plain SQLite CURRENT_TIMESTAMP: unchanged
		"2026-12-01 10:00:00.123456789 +0600 +06 m=+300.0001": "2026-12-01 04:00:00", // Go time.String() with monotonic clock, Dhaka zone
		"2026-12-01 04:00:00 +0000 UTC":                       "2026-12-01 04:00:00",
		"2026-12-01T10:00:00+06:00":                           "2026-12-01 04:00:00",
		"2026-12-01T04:00:00Z":                                "2026-12-01 04:00:00",
		"2026-12-01 04:00:00.5":                               "2026-12-01 04:00:00",
		"2026-12-01":                                          "2026-12-01 00:00:00",
	}
	for in, want := range cases {
		got, ok := parseAnyTime(in)
		if !ok || got.Format(sqlDateTime) != want {
			t.Errorf("parseAnyTime(%q) = %v %v, want %s", in, got.Format(sqlDateTime), ok, want)
		}
	}
	if _, ok := parseAnyTime("not a date"); ok {
		t.Errorf("garbage parsed as a date")
	}
}

func TestConvert(t *testing.T) {
	dt := column{name: "created_at", dataType: "datetime", nullable: true}
	nn := column{name: "start_date", dataType: "datetime", nullable: false}

	if v, changed, _ := convert("2026-11-26 06:34:21", dt); v != "2026-11-26 06:34:21" || changed {
		t.Errorf("plain datetime must pass through unchanged, got %v changed=%v", v, changed)
	}
	if v, _, _ := convert(time.Date(2026, 12, 1, 10, 0, 0, 0, time.FixedZone("BST", 6*3600)), dt); v != "2026-12-01 04:00:00" {
		t.Errorf("time.Time not normalized to UTC: %v", v)
	}
	if v, _, _ := convert(nil, dt); v != nil {
		t.Errorf("NULL must stay NULL, got %v", v)
	}
	if v, changed, _ := convert("garbage", dt); v != nil || !changed {
		t.Errorf("unparseable date in a nullable column should become NULL, got %v", v)
	}
	if _, _, err := convert("garbage", nn); err == nil {
		t.Errorf("unparseable date in NOT NULL column must stop the load")
	}
	if v, _, _ := convert([]byte("নদী"), column{dataType: "varchar"}); v != "নদী" {
		t.Errorf("Bengali text changed: %v", v)
	}
	if v, _, _ := convert("", column{dataType: "text"}); v != "" {
		t.Errorf("empty string must stay empty (not NULL), got %v", v)
	}
	if v, _, _ := convert(int64(7), column{dataType: "bigint"}); v != int64(7) {
		t.Errorf("int changed: %v", v)
	}
}
