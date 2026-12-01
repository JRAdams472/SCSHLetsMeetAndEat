package sitetime

import (
	"testing"
	"time"
)

func TestLocationIsPacific(t *testing.T) {
	if Location.String() != "America/Los_Angeles" {
		t.Fatalf("location = %v", Location)
	}
	// January is standard time: UTC-8.
	jan := time.Date(2025, 1, 15, 12, 0, 0, 0, Location)
	_, offset := jan.Zone()
	if offset != -8*3600 {
		t.Fatalf("January offset = %d, want %d", offset, -8*3600)
	}
	// July is daylight time: UTC-7.
	jul := time.Date(2025, 7, 15, 12, 0, 0, 0, Location)
	_, offset = jul.Zone()
	if offset != -7*3600 {
		t.Fatalf("July offset = %d, want %d", offset, -7*3600)
	}
}

func TestTodayStringUsesPacificDate(t *testing.T) {
	// 2025-03-10 05:00 UTC is still March 9 in Pacific (UTC-7 in PDT).
	now := time.Date(2025, 3, 10, 5, 0, 0, 0, time.UTC)
	if got := TodayString(now); got != "2025-03-09" {
		t.Fatalf("TodayString = %q, want 2025-03-09", got)
	}
	// 2025-03-10 08:00 UTC is March 10 in Pacific.
	now = time.Date(2025, 3, 10, 8, 0, 0, 0, time.UTC)
	if got := TodayString(now); got != "2025-03-10" {
		t.Fatalf("TodayString = %q, want 2025-03-10", got)
	}
}
