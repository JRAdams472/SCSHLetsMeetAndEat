// Package reminder computes reminder schedules and message copy for events.
package reminder

import (
	"fmt"
	"strings"
	"time"
)

// Kind values for reminder messages.
const (
	KindThreeDay  = "three-day"
	KindMorningOf = "morning-of"
)

// Schedule returns up to two future UTC reminder times for an event:
//   - three days before the event date at 09:00 (UTC-equivalent simple behavior)
//   - the morning of the event at 08:00
//
// eventDate must be YYYY-MM-DD. startTime is optional HH:MM (24-hour) and is
// validated when non-empty. Times that are at or before now are skipped.
func Schedule(eventDate, startTime string, now time.Time) ([]time.Time, error) {
	date, err := time.ParseInLocation("2006-01-02", eventDate, time.UTC)
	if err != nil {
		return nil, fmt.Errorf("invalid event date %q: expected YYYY-MM-DD", eventDate)
	}
	if startTime != "" {
		if _, err := time.Parse("15:04", startTime); err != nil {
			return nil, fmt.Errorf("invalid start time %q: expected HH:MM", startTime)
		}
	}

	y, m, d := date.Date()
	morningOf := time.Date(y, m, d, 8, 0, 0, 0, time.UTC)
	threeDay := morningOf.AddDate(0, 0, -3).Add(time.Hour) // 3 days earlier, at 09:00

	var out []time.Time
	for _, t := range []time.Time{threeDay, morningOf} {
		if t.After(now) {
			out = append(out, t)
		}
	}
	return out, nil
}

// Message builds senior-friendly subject and body copy for a reminder of the
// given kind. Unknown kinds produce a generic reminder.
func Message(kind, title, eventDate, startTime string, partySize int) (subject, body string) {
	when := eventDate
	if startTime != "" {
		when = eventDate + " at " + startTime
	}

	var who string
	switch {
	case partySize == 1:
		who = "You are signed up for 1 seat."
	case partySize > 1:
		who = fmt.Sprintf("You are signed up for %d seats.", partySize)
	}

	join := func(parts ...string) string {
		var nonEmpty []string
		for _, p := range parts {
			if strings.TrimSpace(p) != "" {
				nonEmpty = append(nonEmpty, p)
			}
		}
		return strings.Join(nonEmpty, "\n\n")
	}

	switch kind {
	case KindThreeDay:
		subject = fmt.Sprintf("Reminder: %s is coming up in 3 days", title)
		body = join(
			"Hello!",
			fmt.Sprintf("This is a friendly reminder that \"%s\" is coming up on %s.", title, when),
			who,
			"If your plans have changed, please cancel your reservation so someone else can take your spot.",
			"See you there!",
		)
	case KindMorningOf:
		subject = fmt.Sprintf("Today: %s", title)
		body = join(
			"Good morning!",
			fmt.Sprintf("\"%s\" is today, %s.", title, when),
			who,
			"We look forward to seeing you!",
		)
	default:
		subject = fmt.Sprintf("Reminder: %s", title)
		body = join(
			"Hello!",
			fmt.Sprintf("This is a reminder about \"%s\" on %s.", title, when),
			who,
		)
	}

	return subject, body
}
