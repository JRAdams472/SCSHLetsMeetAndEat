package reminder

import (
	"strings"
	"testing"
	"time"
)

func TestScheduleBothFuture(t *testing.T) {
	now := time.Date(2025, 3, 1, 12, 0, 0, 0, time.UTC)
	times, err := Schedule("2025-03-10", "18:30", now)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(times) != 2 {
		t.Fatalf("expected 2 times, got %d: %v", len(times), times)
	}
	// Three days before: March 7 at 09:00 UTC.
	want3 := time.Date(2025, 3, 7, 9, 0, 0, 0, time.UTC)
	if !times[0].Equal(want3) {
		t.Fatalf("three-day reminder = %v, want %v", times[0], want3)
	}
	// Morning of: March 10 at 08:00 UTC.
	wantM := time.Date(2025, 3, 10, 8, 0, 0, 0, time.UTC)
	if !times[1].Equal(wantM) {
		t.Fatalf("morning-of reminder = %v, want %v", times[1], wantM)
	}
	for _, tm := range times {
		if tm.Location() != time.UTC {
			t.Fatalf("time not in UTC: %v", tm)
		}
	}
}

func TestScheduleWithoutStartTime(t *testing.T) {
	now := time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC)
	times, err := Schedule("2025-03-10", "", now)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(times) != 2 {
		t.Fatalf("expected 2 times, got %d", len(times))
	}
}

func TestScheduleSkipsPastTimes(t *testing.T) {
	// Now is after the three-day reminder but before the morning-of.
	now := time.Date(2025, 3, 8, 12, 0, 0, 0, time.UTC)
	times, err := Schedule("2025-03-10", "18:00", now)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(times) != 1 {
		t.Fatalf("expected 1 time, got %d: %v", len(times), times)
	}
	want := time.Date(2025, 3, 10, 8, 0, 0, 0, time.UTC)
	if !times[0].Equal(want) {
		t.Fatalf("got %v, want %v", times[0], want)
	}
}

func TestScheduleAllPast(t *testing.T) {
	now := time.Date(2025, 3, 11, 0, 0, 0, 0, time.UTC)
	times, err := Schedule("2025-03-10", "", now)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(times) != 0 {
		t.Fatalf("expected no times, got %v", times)
	}
}

func TestScheduleExactNowSkipped(t *testing.T) {
	// now exactly at the morning-of reminder time — must be skipped (<= now).
	now := time.Date(2025, 3, 10, 8, 0, 0, 0, time.UTC)
	times, err := Schedule("2025-03-10", "", now)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(times) != 0 {
		t.Fatalf("time equal to now must be skipped: %v", times)
	}
}

func TestScheduleInvalidDate(t *testing.T) {
	for _, bad := range []string{"", "03-10-2025", "2025/03/10", "not-a-date", "2025-13-01"} {
		if _, err := Schedule(bad, "", time.Now()); err == nil {
			t.Fatalf("expected error for date %q", bad)
		}
	}
}

func TestScheduleInvalidStartTime(t *testing.T) {
	for _, bad := range []string{"25:00", "6pm", "18:60", "x"} {
		if _, err := Schedule("2025-03-10", bad, time.Now()); err == nil {
			t.Fatalf("expected error for start time %q", bad)
		}
	}
}

func TestMessageThreeDay(t *testing.T) {
	subject, body := Message(KindThreeDay, "Potluck Dinner", "2025-03-10", "18:30", 2)
	if !strings.Contains(subject, "Potluck Dinner") {
		t.Fatalf("subject missing title: %q", subject)
	}
	if !strings.Contains(body, "Potluck Dinner") || !strings.Contains(body, "2025-03-10") {
		t.Fatalf("body missing details: %q", body)
	}
	if !strings.Contains(body, "18:30") {
		t.Fatalf("body missing start time: %q", body)
	}
	if !strings.Contains(body, "2 seats") {
		t.Fatalf("body missing party size: %q", body)
	}
	if strings.Contains(body, "\n\n\n") {
		t.Fatalf("body has excessive blank lines: %q", body)
	}
}

func TestMessageMorningOf(t *testing.T) {
	subject, body := Message(KindMorningOf, "Book Club", "2025-03-10", "10:00", 1)
	if !strings.Contains(subject, "Today") {
		t.Fatalf("subject should say today: %q", subject)
	}
	if !strings.Contains(body, "today") {
		t.Fatalf("body should mention today: %q", body)
	}
	if !strings.Contains(body, "1 seat") {
		t.Fatalf("body missing singular party size: %q", body)
	}
}

func TestMessageNoStartTimeNoParty(t *testing.T) {
	subject, body := Message(KindThreeDay, "Lunch", "2025-03-10", "", 0)
	if subject == "" || body == "" {
		t.Fatal("subject and body must be non-empty")
	}
	if strings.Contains(body, "seat") {
		t.Fatalf("no party-size sentence expected for 0: %q", body)
	}
	if strings.Contains(body, "\n\n\n") {
		t.Fatalf("no triple blank lines: %q", body)
	}
}

func TestMessageUnknownKind(t *testing.T) {
	subject, body := Message("other", "Event", "2025-03-10", "", 0)
	if subject == "" || body == "" {
		t.Fatal("unknown kind must still produce a message")
	}
	if !strings.Contains(body, "Event") {
		t.Fatalf("body missing title: %q", body)
	}
}

func TestMessagePlainLanguage(t *testing.T) {
	// Senior-friendly: no jargon or URLs with markup.
	_, body := Message(KindMorningOf, "Dinner", "2025-03-10", "18:00", 2)
	for _, bad := range []string{"<html>", "RSVP ASAP", "TBD!"} {
		if strings.Contains(body, bad) {
			t.Fatalf("body contains %q: %q", bad, body)
		}
	}
}
