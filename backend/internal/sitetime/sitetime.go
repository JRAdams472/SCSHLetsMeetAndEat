// Package sitetime pins the site's civil timezone. The club serves Indio,
// California and nowhere else, so every date-sensitive decision — reminder
// send times, signup cutoffs, "is the event today" — is made in Pacific time
// rather than UTC or a configuration surface. Computing in UTC put morning
// reminders in the middle of the night local time and could close signups
// while the event was still happening.
package sitetime

import (
	"time"

	// The production image is Alpine without system tzdata, so the zone
	// database travels inside the binary.
	_ "time/tzdata"
)

// Location is always America/Los_Angeles (Pacific time). Loaded once at
// startup; a failure panics because the site cannot reason about dates
// correctly without it, and the embedded tzdata makes failure impossible in
// practice.
var Location = mustLoad()

func mustLoad() *time.Location {
	loc, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		panic("sitetime: cannot load America/Los_Angeles: " + err.Error())
	}
	return loc
}

// TodayString returns the current civil date in Pacific time as YYYY-MM-DD —
// the format event dates are stored and compared in.
func TodayString(now time.Time) string {
	return now.In(Location).Format("2006-01-02")
}
