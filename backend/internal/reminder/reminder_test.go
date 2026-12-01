package reminder

import (
	"strings"
	"testing"
	"time"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/sitetime"
)

// DST reference points for America/Los_Angeles in 2025: daylight time begins
// March 9 and ends November 2. The tests deliberately straddle both
// transitions because UTC-computed reminders were the original bug.

func TestScheduleBothFuturePacific(t *testing.T) {
	now := time.Date(2025, 3, 1, 12, 0, 0, 0, time.UTC)
	slots, err := Schedule("2025-03-10", "18:30", now)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(slots) != 2 {
		t.Fatalf("expected 2 slots, got %d: %v", len(slots), slots)
	}
	if slots[0].Kind != KindThreeDay || slots[1].Kind != KindMorningOf {
		t.Fatalf("kinds = %q, %q", slots[0].Kind, slots[1].Kind)
	}

	// Three days before is March 7 at 09:00 Pacific. March 7 is still
	// standard time (DST starts March 9), so 09:00 PST = 17:00 UTC.
	want3UTC := time.Date(2025, 3, 7, 17, 0, 0, 0, time.UTC)
	if !slots[0].When.Equal(want3UTC) {
		t.Fatalf("three-day = %v, want %v", slots[0].When, want3UTC)
	}
	// Morning of is March 10 at 08:00 Pacific, now in daylight time:
	// 08:00 PDT = 15:00 UTC.
	wantMUTC := time.Date(2025, 3, 10, 15, 0, 0, 0, time.UTC)
	if !slots[1].When.Equal(wantMUTC) {
		t.Fatalf("morning-of = %v, want %v", slots[1].When, wantMUTC)
	}

	// The wall-clock times in Pacific must be the social promise: morning.
	for _, slot := range slots {
		local := slot.When.In(sitetime.Location)
		if slot.Kind == KindMorningOf && local.Hour() != 8 {
			t.Fatalf("morning-of arrives at %02d:%02d Pacific", local.Hour(), local.Minute())
		}
		if slot.Kind == KindThreeDay && local.Hour() != 9 {
			t.Fatalf("three-day arrives at %02d:%02d Pacific", local.Hour(), local.Minute())
		}
	}
}

func TestScheduleFallDSTTransition(t *testing.T) {
	// Event November 8, 2025 — after the November 2 fallback, so Pacific is
	// on standard time (UTC-8) for both reminders.
	now := time.Date(2025, 11, 1, 12, 0, 0, 0, time.UTC)
	slots, err := Schedule("2025-11-08", "18:00", now)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(slots) != 2 {
		t.Fatalf("expected 2 slots, got %d", len(slots))
	}
	// Three-day: November 5 at 09:00 PST = 17:00 UTC.
	if want := time.Date(2025, 11, 5, 17, 0, 0, 0, time.UTC); !slots[0].When.Equal(want) {
		t.Fatalf("three-day = %v, want %v", slots[0].When, want)
	}
	// Morning-of: November 8 at 08:00 PST = 16:00 UTC.
	if want := time.Date(2025, 11, 8, 16, 0, 0, 0, time.UTC); !slots[1].When.Equal(want) {
		t.Fatalf("morning-of = %v, want %v", slots[1].When, want)
	}
}

func TestScheduleSummer(t *testing.T) {
	// July is daylight time throughout: PDT = UTC-7.
	now := time.Date(2025, 7, 1, 12, 0, 0, 0, time.UTC)
	slots, err := Schedule("2025-07-15", "18:00", now)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(slots) != 2 {
		t.Fatalf("expected 2 slots, got %d", len(slots))
	}
	// Three-day: July 12 at 09:00 PDT = 16:00 UTC.
	if want := time.Date(2025, 7, 12, 16, 0, 0, 0, time.UTC); !slots[0].When.Equal(want) {
		t.Fatalf("three-day = %v, want %v", slots[0].When, want)
	}
	// Morning-of: July 15 at 08:00 PDT = 15:00 UTC.
	if want := time.Date(2025, 7, 15, 15, 0, 0, 0, time.UTC); !slots[1].When.Equal(want) {
		t.Fatalf("morning-of = %v, want %v", slots[1].When, want)
	}
}

func TestScheduleWithoutStartTime(t *testing.T) {
	now := time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC)
	slots, err := Schedule("2025-03-10", "", now)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(slots) != 2 {
		t.Fatalf("expected 2 slots, got %d", len(slots))
	}
}

func TestScheduleSkipsPastTimes(t *testing.T) {
	// Now is after the three-day reminder but before the morning-of.
	// March 8 at 12:00 UTC is March 8 at 05:00 PDT — the three-day reminder
	// (March 7) is past, the morning-of (March 10 08:00 PDT = 15:00 UTC) is not.
	now := time.Date(2025, 3, 8, 12, 0, 0, 0, time.UTC)
	slots, err := Schedule("2025-03-10", "18:00", now)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(slots) != 1 {
		t.Fatalf("expected 1 slot, got %d: %v", len(slots), slots)
	}
	if slots[0].Kind != KindMorningOf {
		t.Fatalf("kind = %q, want morning-of", slots[0].Kind)
	}
	want := time.Date(2025, 3, 10, 15, 0, 0, 0, time.UTC)
	if !slots[0].When.Equal(want) {
		t.Fatalf("got %v, want %v", slots[0].When, want)
	}
}

func TestScheduleRejectsBadInput(t *testing.T) {
	now := time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC)
	if _, err := Schedule("not-a-date", "", now); err == nil {
		t.Fatal("expected error for bad date")
	}
	if _, err := Schedule("2025-03-10", "25:99", now); err == nil {
		t.Fatal("expected error for bad time")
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
