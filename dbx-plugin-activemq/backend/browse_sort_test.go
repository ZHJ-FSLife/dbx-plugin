package main

import "testing"

func TestSortNewestFirst(t *testing.T) {
	rows := []map[string]any{
		{"JMSMessageID": "old", "JMSTimestamp": float64(1000)},
		{"JMSMessageID": "new", "JMSTimestamp": float64(3000)},
		{"JMSMessageID": "mid", "JMSTimestamp": float64(2000)},
	}
	sortNewestFirst(rows)
	got := []string{rows[0]["JMSMessageID"].(string), rows[1]["JMSMessageID"].(string), rows[2]["JMSMessageID"].(string)}
	if got[0] != "new" || got[1] != "mid" || got[2] != "old" {
		t.Fatalf("order = %v, want [new mid old]", got)
	}
}

func TestSortNewestFirstToleratesOddTimestamps(t *testing.T) {
	rows := []map[string]any{
		{"JMSMessageID": "no-ts"},
		{"JMSMessageID": "string-ts", "JMSTimestamp": "5000"},
		{"JMSMessageID": "zero", "JMSTimestamp": float64(0)},
	}
	// Must not panic; the string timestamp sorts first, the rest keep order.
	sortNewestFirst(rows)
	if rows[0]["JMSMessageID"] != "string-ts" {
		t.Fatalf("first = %v, want string-ts", rows[0]["JMSMessageID"])
	}
}

// TestSortNewestFirstISOTimestamp is the format Jolokia actually returns
// (verified against a live broker): an ISO-8601 instant, not a number.
// Numeric-only parsing made every row compare equal to 0 and the sort a
// no-op, which is why the UI kept the broker's oldest-first order.
func TestSortNewestFirstISOTimestamp(t *testing.T) {
	rows := []map[string]any{
		{"JMSMessageID": "old", "JMSTimestamp": "2026-12-28T07:36:55.741Z"},
		{"JMSMessageID": "new", "JMSTimestamp": "2026-12-28T07:37:03.349Z"},
		{"JMSMessageID": "mid", "JMSTimestamp": "2026-12-28T07:37:01.123Z"},
	}
	sortNewestFirst(rows)
	got := []string{rows[0]["JMSMessageID"].(string), rows[1]["JMSMessageID"].(string), rows[2]["JMSMessageID"].(string)}
	if got[0] != "new" || got[1] != "mid" || got[2] != "old" {
		t.Fatalf("order = %v, want [new mid old]", got)
	}
}

func TestSortNewestFirstStableForEqualTimestamps(t *testing.T) {
	rows := []map[string]any{
		{"JMSMessageID": "a", "JMSTimestamp": float64(1000)},
		{"JMSMessageID": "b", "JMSTimestamp": float64(1000)},
	}
	sortNewestFirst(rows)
	if rows[0]["JMSMessageID"] != "a" || rows[1]["JMSMessageID"] != "b" {
		t.Fatalf("stable order broken: %v then %v", rows[0]["JMSMessageID"], rows[1]["JMSMessageID"])
	}
}
