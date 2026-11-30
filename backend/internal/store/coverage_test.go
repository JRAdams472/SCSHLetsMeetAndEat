package store

// coverage_test.go targets branches not exercised by the behavior-driven
// tests in the other files: validation rejections, scan error paths reached
// by corrupting timestamp columns directly in SQLite, and the time parsing
// helpers that the modernc.org/sqlite driver normally bypasses by returning
// time.Time values for well-formed DATETIME columns.

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestCoverageSignupRejectionBranches(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	t.Run("missing event", func(t *testing.T) {
		_, err := store.CreateSignup(ctx, SignupInput{
			EventID:   424242,
			GuestName: "No Event",
			PartySize: 1,
		})
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("CreateSignup missing event error = %v, want ErrNotFound", err)
		}
	})

	t.Run("unpublished event", func(t *testing.T) {
		event, err := store.CreateEvent(ctx, EventInput{
			Title:     "Unpublished Dinner",
			EventDate: "2099-05-01",
			Capacity:  10,
			Published: false,
		})
		if err != nil {
			t.Fatalf("CreateEvent: %v", err)
		}
		_, err = store.CreateSignup(ctx, SignupInput{
			EventID:   event.ID,
			GuestName: "Too Early",
			PartySize: 1,
		})
		if !errors.Is(err, ErrEventUnavailable) {
			t.Errorf("unpublished signup error = %v, want ErrEventUnavailable", err)
		}
	})

	t.Run("future publish_at", func(t *testing.T) {
		future := time.Now().UTC().Add(48 * time.Hour)
		event, err := store.CreateEvent(ctx, EventInput{
			Title:     "Scheduled Dinner",
			EventDate: "2099-05-02",
			Capacity:  10,
			Published: true,
			PublishAt: &future,
		})
		if err != nil {
			t.Fatalf("CreateEvent: %v", err)
		}
		_, err = store.CreateSignup(ctx, SignupInput{
			EventID:   event.ID,
			GuestName: "Not Yet Live",
			PartySize: 1,
		})
		if !errors.Is(err, ErrEventUnavailable) {
			t.Errorf("future publish_at signup error = %v, want ErrEventUnavailable", err)
		}
	})

	t.Run("past event date", func(t *testing.T) {
		event, err := store.CreateEvent(ctx, EventInput{
			Title:     "Long Gone Dinner",
			EventDate: "2000-01-01",
			Capacity:  10,
			Published: true,
		})
		if err != nil {
			t.Fatalf("CreateEvent: %v", err)
		}
		_, err = store.CreateSignup(ctx, SignupInput{
			EventID:   event.ID,
			GuestName: "Too Late",
			PartySize: 1,
		})
		if !errors.Is(err, ErrEventUnavailable) {
			t.Errorf("past event signup error = %v, want ErrEventUnavailable", err)
		}
	})

	t.Run("missing referenced user", func(t *testing.T) {
		event := createSignupTestEvent(t, store, 10)
		missingUser := int64(424242)
		_, err := store.CreateSignup(ctx, SignupInput{
			EventID:   event.ID,
			UserID:    &missingUser,
			PartySize: 1,
		})
		// The foreign key violation is not a uniqueness error, so it must
		// surface as a wrapped insert failure rather than ErrDuplicateSignup.
		if err == nil {
			t.Error("expected foreign key violation for missing user")
		}
		if errors.Is(err, ErrDuplicateSignup) {
			t.Errorf("missing user error = %v, must not be ErrDuplicateSignup", err)
		}
	})

	t.Run("signup with zero and negative party size", func(t *testing.T) {
		event := createSignupTestEvent(t, store, 10)
		for _, size := range []int{0, -2} {
			if _, err := store.CreateSignup(ctx, SignupInput{
				EventID:   event.ID,
				GuestName: "Bad Size",
				PartySize: size,
			}); err == nil {
				t.Errorf("expected party size %d to be rejected", size)
			}
		}
	})
}

func TestCoverageSessionValidationBranches(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	user, err := store.CreateUser(ctx, "coverage-session@example.com", "hash", "Coverage User", "member")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	valid := Session{
		ID:        "coverage-valid",
		UserID:    user.ID,
		CSRFToken: "csrf",
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	}

	bad := valid
	bad.ID = ""
	if err := store.CreateSession(ctx, bad); err == nil {
		t.Error("expected error for empty session id")
	}

	bad = valid
	bad.UserID = 0
	if err := store.CreateSession(ctx, bad); err == nil {
		t.Error("expected error for zero user id")
	}

	bad = valid
	bad.ExpiresAt = time.Time{}
	if err := store.CreateSession(ctx, bad); err == nil {
		t.Error("expected error for zero expiration")
	}
}

func TestCoverageCreateSessionWithExplicitCreatedAt(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	user, err := store.CreateUser(ctx, "coverage-created@example.com", "hash", "Created User", "member")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	createdAt := time.Date(2025, 6, 7, 8, 9, 10, 0, time.UTC)
	expiresAt := createdAt.Add(2 * time.Hour)
	session := Session{
		ID:        "coverage-explicit-created",
		UserID:    user.ID,
		CSRFToken: "csrf",
		CreatedAt: createdAt,
		ExpiresAt: expiresAt,
	}
	if err := store.CreateSession(ctx, session); err != nil {
		t.Fatalf("CreateSession with explicit CreatedAt: %v", err)
	}

	got, err := store.SessionByID(ctx, session.ID)
	if err != nil {
		t.Fatalf("SessionByID: %v", err)
	}
	if !got.CreatedAt.Equal(createdAt) {
		t.Errorf("CreatedAt = %v, want %v", got.CreatedAt, createdAt)
	}
	// Null ip_address/user_agent must scan as empty strings.
	if got.IPAddress != "" || got.UserAgent != "" {
		t.Errorf("null ip/user_agent = %q/%q, want empty", got.IPAddress, got.UserAgent)
	}
}

func TestCoverageSessionCorruptTimestamps(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	user, err := store.CreateUser(ctx, "coverage-corrupt@example.com", "hash", "Corrupt User", "member")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	mk := func(id string) {
		t.Helper()
		if err := store.CreateSession(ctx, Session{
			ID:        id,
			UserID:    user.ID,
			CSRFToken: "csrf",
			ExpiresAt: time.Now().UTC().Add(time.Hour),
		}); err != nil {
			t.Fatalf("CreateSession %s: %v", id, err)
		}
	}

	mk("corrupt-created")
	if _, err := store.DB().Exec("UPDATE sessions SET created_at = 'garbage' WHERE id = 'corrupt-created'"); err != nil {
		t.Fatalf("corrupting created_at: %v", err)
	}
	if _, err := store.SessionByID(ctx, "corrupt-created"); err == nil {
		t.Error("expected scan error for corrupt created_at")
	}

	mk("corrupt-expires")
	if _, err := store.DB().Exec("UPDATE sessions SET expires_at = 'garbage' WHERE id = 'corrupt-expires'"); err != nil {
		t.Fatalf("corrupting expires_at: %v", err)
	}
	if _, err := store.SessionByID(ctx, "corrupt-expires"); err == nil {
		t.Error("expected scan error for corrupt expires_at")
	}
}

func TestCoverageEventValidationBranches(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	bad := EventInput{Title: "Dinner", EventDate: "2099-03-15", Capacity: 10, EndTime: "nine pm"}
	if _, err := store.CreateEvent(ctx, bad); err == nil {
		t.Error("expected invalid end_time validation error on create")
	}

	event, err := store.CreateEvent(ctx, EventInput{
		Title:     "Update Target",
		EventDate: "2099-03-15",
		Capacity:  10,
	})
	if err != nil {
		t.Fatalf("CreateEvent: %v", err)
	}

	invalid := EventInput{Title: "  ", EventDate: "2099-03-15", Capacity: 10}
	if _, err := store.UpdateEvent(ctx, event.ID, invalid); err == nil {
		t.Error("expected validation error on update")
	}

	invalid = EventInput{Title: "Dinner", EventDate: "2099-03-15", Capacity: 10, EndTime: "25:99"}
	if _, err := store.UpdateEvent(ctx, event.ID, invalid); err == nil {
		t.Error("expected end_time validation error on update")
	}
}

func TestCoverageEventCorruptTimestamps(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	mk := func(title string) Event {
		t.Helper()
		event, err := store.CreateEvent(ctx, EventInput{
			Title:     title,
			EventDate: "2099-03-15",
			Capacity:  10,
			Published: true,
		})
		if err != nil {
			t.Fatalf("CreateEvent %q: %v", title, err)
		}
		return event
	}

	publishAtEvent := mk("Corrupt PublishAt")
	if _, err := store.DB().Exec("UPDATE events SET publish_at = 'garbage' WHERE id = ?", publishAtEvent.ID); err != nil {
		t.Fatalf("corrupting publish_at: %v", err)
	}
	if _, err := store.GetEvent(ctx, publishAtEvent.ID); err == nil {
		t.Error("expected scan error for corrupt publish_at")
	}

	createdEvent := mk("Corrupt CreatedAt")
	if _, err := store.DB().Exec("UPDATE events SET created_at = 'garbage' WHERE id = ?", createdEvent.ID); err != nil {
		t.Fatalf("corrupting created_at: %v", err)
	}
	if _, err := store.GetEvent(ctx, createdEvent.ID); err == nil {
		t.Error("expected scan error for corrupt created_at")
	}
	if _, err := store.ListEvents(ctx); err == nil {
		t.Error("expected ListEvents scan error for corrupt created_at")
	}
	if _, err := store.ListPublicEvents(ctx, time.Now().UTC()); err == nil {
		t.Error("expected ListPublicEvents scan error for corrupt created_at")
	}

	updatedEvent := mk("Corrupt UpdatedAt")
	if _, err := store.DB().Exec("UPDATE events SET updated_at = 'garbage' WHERE id = ?", updatedEvent.ID); err != nil {
		t.Fatalf("corrupting updated_at: %v", err)
	}
	if _, err := store.GetEvent(ctx, updatedEvent.ID); err == nil {
		t.Error("expected scan error for corrupt updated_at")
	}
}

func TestCoverageSignupCorruptTimestamps(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	event := createSignupTestEvent(t, store, 10)

	mk := func(name string) Signup {
		t.Helper()
		signup, err := store.CreateSignup(ctx, SignupInput{
			EventID:   event.ID,
			GuestName: name,
			PartySize: 1,
		})
		if err != nil {
			t.Fatalf("CreateSignup %q: %v", name, err)
		}
		return signup
	}

	created := mk("Corrupt Created")
	if _, err := store.DB().Exec("UPDATE event_signups SET created_at = 'garbage' WHERE id = ?", created.ID); err != nil {
		t.Fatalf("corrupting created_at: %v", err)
	}
	if _, err := store.GetSignup(ctx, created.ID); err == nil {
		t.Error("expected scan error for corrupt signup created_at")
	}
	if _, err := store.ListSignupsForEvent(ctx, event.ID); err == nil {
		t.Error("expected ListSignupsForEvent scan error for corrupt created_at")
	}

	// Repair the first row, then corrupt updated_at on a fresh row.
	if _, err := store.DB().Exec("UPDATE event_signups SET created_at = CURRENT_TIMESTAMP WHERE id = ?", created.ID); err != nil {
		t.Fatalf("repairing created_at: %v", err)
	}
	updated := mk("Corrupt Updated")
	if _, err := store.DB().Exec("UPDATE event_signups SET updated_at = 'garbage' WHERE id = ?", updated.ID); err != nil {
		t.Fatalf("corrupting updated_at: %v", err)
	}
	if _, err := store.GetSignup(ctx, updated.ID); err == nil {
		t.Error("expected scan error for corrupt signup updated_at")
	}
}

func TestCoverageUserCorruptTimestamps(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	mk := func(email string) User {
		t.Helper()
		user, err := store.CreateUser(ctx, email, "hash", "Corrupt User", "member")
		if err != nil {
			t.Fatalf("CreateUser %q: %v", email, err)
		}
		return user
	}

	created := mk("corrupt-created@example.com")
	if _, err := store.DB().Exec("UPDATE users SET created_at = 'garbage' WHERE id = ?", created.ID); err != nil {
		t.Fatalf("corrupting created_at: %v", err)
	}
	if _, err := store.UserByID(ctx, created.ID); err == nil {
		t.Error("expected scan error for corrupt user created_at")
	}
	if _, err := store.ListUsers(ctx); err == nil {
		t.Error("expected ListUsers scan error for corrupt created_at")
	}
	if _, err := store.DB().Exec("UPDATE users SET created_at = CURRENT_TIMESTAMP WHERE id = ?", created.ID); err != nil {
		t.Fatalf("repairing created_at: %v", err)
	}

	verified := mk("corrupt-verified@example.com")
	if _, err := store.DB().Exec("UPDATE users SET email_verified_at = 'garbage' WHERE id = ?", verified.ID); err != nil {
		t.Fatalf("corrupting email_verified_at: %v", err)
	}
	if _, err := store.UserByID(ctx, verified.ID); err == nil {
		t.Error("expected scan error for corrupt email_verified_at")
	}
	if _, err := store.UserByEmail(ctx, verified.Email); err == nil {
		t.Error("expected UserByEmail scan error for corrupt email_verified_at")
	}

	updated := mk("corrupt-updated@example.com")
	if _, err := store.DB().Exec("UPDATE users SET updated_at = 'garbage' WHERE id = ?", updated.ID); err != nil {
		t.Fatalf("corrupting updated_at: %v", err)
	}
	if _, err := store.UserByID(ctx, updated.ID); err == nil {
		t.Error("expected scan error for corrupt user updated_at")
	}
}

func TestCoverageContentCorruptTimestamps(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	mk := func(key string) {
		t.Helper()
		if _, err := store.UpsertContent(ctx, key, "md", "html", nil); err != nil {
			t.Fatalf("UpsertContent %q: %v", key, err)
		}
	}

	mk("corrupt.created")
	if _, err := store.DB().Exec("UPDATE site_content SET created_at = 'garbage' WHERE content_key = 'corrupt.created'"); err != nil {
		t.Fatalf("corrupting created_at: %v", err)
	}
	if _, err := store.ContentByKey(ctx, "corrupt.created"); err == nil {
		t.Error("expected scan error for corrupt content created_at")
	}
	if _, err := store.ListContent(ctx); err == nil {
		t.Error("expected ListContent scan error for corrupt created_at")
	}
	if _, err := store.DB().Exec("UPDATE site_content SET created_at = CURRENT_TIMESTAMP WHERE content_key = 'corrupt.created'"); err != nil {
		t.Fatalf("repairing created_at: %v", err)
	}

	mk("corrupt.updated")
	if _, err := store.DB().Exec("UPDATE site_content SET updated_at = 'garbage' WHERE content_key = 'corrupt.updated'"); err != nil {
		t.Fatalf("corrupting updated_at: %v", err)
	}
	if _, err := store.ContentByKey(ctx, "corrupt.updated"); err == nil {
		t.Error("expected scan error for corrupt content updated_at")
	}
}

func TestCoverageEmailJobCorruptTimestamps(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	scheduled := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)

	mk := func() EmailJob {
		t.Helper()
		job, err := store.CreateEmailJob(ctx, validEmailJobInput(scheduled))
		if err != nil {
			t.Fatalf("CreateEmailJob: %v", err)
		}
		return job
	}

	columns := []string{"scheduled_at", "created_at", "updated_at"}
	for _, column := range columns {
		job := mk()
		if _, err := store.DB().Exec("UPDATE email_jobs SET "+column+" = 'garbage' WHERE id = ?", job.ID); err != nil {
			t.Fatalf("corrupting %s: %v", column, err)
		}
		if _, err := store.ListEmailJobs(ctx, "", 0); err == nil {
			t.Errorf("expected ListEmailJobs scan error for corrupt %s", column)
		}
		if _, err := store.DB().Exec("DELETE FROM email_jobs WHERE id = ?", job.ID); err != nil {
			t.Fatalf("removing corrupt job: %v", err)
		}
	}

	sentJob := mk()
	if err := store.MarkEmailJobSent(ctx, sentJob.ID, scheduled); err != nil {
		t.Fatalf("MarkEmailJobSent: %v", err)
	}
	if _, err := store.DB().Exec("UPDATE email_jobs SET sent_at = 'garbage' WHERE id = ?", sentJob.ID); err != nil {
		t.Fatalf("corrupting sent_at: %v", err)
	}
	if _, err := store.ListEmailJobs(ctx, "", 0); err == nil {
		t.Error("expected ListEmailJobs scan error for corrupt sent_at")
	}
}

func TestCoverageParseSQLiteTime(t *testing.T) {
	valid := []struct {
		name  string
		value string
		want  time.Time
	}{
		{"space separated nanos", "2026-01-02 03:04:05.123456789", time.Date(2026, 1, 2, 3, 4, 5, 123456789, time.UTC)},
		{"space separated trailing zeros", "2026-01-02 03:04:05.100000000", time.Date(2026, 1, 2, 3, 4, 5, 100000000, time.UTC)},
		{"space separated seconds", "2026-01-02 03:04:05", time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)},
		{"iso nanos", "2026-01-02T03:04:05.5", time.Date(2026, 1, 2, 3, 4, 5, 500000000, time.UTC)},
		{"iso seconds", "2026-01-02T03:04:05", time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)},
		{"rfc3339nano", "2026-01-02T03:04:05.000000001Z", time.Date(2026, 1, 2, 3, 4, 5, 1, time.UTC)},
		{"space separated zone", "2026-01-02 03:04:05.123+00:00", time.Date(2026, 1, 2, 3, 4, 5, 123000000, time.UTC)},
		{"space separated zone no fraction", "2026-01-02 03:04:05+02:00", time.Date(2026, 1, 2, 1, 4, 5, 0, time.UTC)},
	}
	for _, tt := range valid {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseSQLiteTime(tt.value)
			if err != nil {
				t.Fatalf("parseSQLiteTime(%q): %v", tt.value, err)
			}
			if !got.Equal(tt.want) {
				t.Errorf("parseSQLiteTime(%q) = %v, want %v", tt.value, got, tt.want)
			}
		})
	}

	if _, err := parseSQLiteTime("not a timestamp"); err == nil {
		t.Error("expected error for unparseable value")
	}
	if _, err := parseSQLiteTime("   "); err == nil {
		t.Error("expected error for blank value")
	}
}

func TestCoverageParseAuthSQLiteTime(t *testing.T) {
	valid := []string{
		"2026-01-02T03:04:05.000000001Z",
		"2026-01-02 03:04:05.123456789-07:00",
		"2026-01-02T03:04:05.123456789-07:00",
		"2026-01-02 03:04:05.123456789+02:00",
		"2026-01-02T03:04:05.123456789+02:00",
		"2026-01-02 03:04:05.123456789 +0000 UTC",
		"2026-01-02 03:04:05.123456789",
		"2026-01-02T03:04:05.123456789",
		"2026-01-02 03:04:05",
		"2026-01-02T03:04:05",
		"2026-01-02 03:04",
		"2026-01-02T03:04",
		"2026-01-02",
	}
	for _, value := range valid {
		if _, err := parseAuthSQLiteTime(value); err != nil {
			t.Errorf("parseAuthSQLiteTime(%q): unexpected error %v", value, err)
		}
	}
	if _, err := parseAuthSQLiteTime("not a timestamp"); err == nil {
		t.Error("expected error for unparseable value")
	}
}

func TestCoverageScanSQLiteTimeVariants(t *testing.T) {
	want := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	got, err := scanSQLiteTime(want)
	if err != nil || !got.Equal(want) {
		t.Errorf("scanSQLiteTime(time.Time) = %v, %v; want %v", got, err, want)
	}

	got, err = scanSQLiteTime("2026-01-02 03:04:05")
	if err != nil || !got.Equal(want) {
		t.Errorf("scanSQLiteTime(string) = %v, %v; want %v", got, err, want)
	}

	got, err = scanSQLiteTime([]byte("2026-01-02 03:04:05"))
	if err != nil || !got.Equal(want) {
		t.Errorf("scanSQLiteTime([]byte) = %v, %v; want %v", got, err, want)
	}

	if _, err := scanSQLiteTime(nil); err == nil {
		t.Error("expected error for nil timestamp")
	}

	if _, err := scanSQLiteTime(42); err == nil {
		t.Error("expected error for unsupported type")
	}

	if _, err := scanSQLiteTime("garbage"); err == nil {
		t.Error("expected error for unparseable string")
	}
}

func TestCoverageScanNullableSQLiteTime(t *testing.T) {
	got, err := scanNullableSQLiteTime(nil)
	if err != nil || got != nil {
		t.Errorf("scanNullableSQLiteTime(nil) = %v, %v; want nil, nil", got, err)
	}

	got, err = scanNullableSQLiteTime("2026-01-02 03:04:05")
	if err != nil || got == nil {
		t.Fatalf("scanNullableSQLiteTime(valid) = %v, %v; want non-nil", got, err)
	}
	if !got.Equal(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)) {
		t.Errorf("scanNullableSQLiteTime(valid) = %v, unexpected value", got)
	}

	if _, err := scanNullableSQLiteTime("garbage"); err == nil {
		t.Error("expected error for unparseable nullable timestamp")
	}
}

func TestCoverageDuplicateSessionInsert(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	user, err := store.CreateUser(ctx, "coverage-dupe@example.com", "hash", "Dupe User", "member")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	expiresAt := time.Now().UTC().Add(time.Hour)

	base := Session{ID: "dupe-no-created", UserID: user.ID, CSRFToken: "csrf", ExpiresAt: expiresAt}
	if err := store.CreateSession(ctx, base); err != nil {
		t.Fatalf("first CreateSession: %v", err)
	}
	if err := store.CreateSession(ctx, base); err == nil {
		t.Error("expected error for duplicate session id without explicit created_at")
	}

	explicit := Session{
		ID:        "dupe-with-created",
		UserID:    user.ID,
		CSRFToken: "csrf",
		CreatedAt: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
		ExpiresAt: expiresAt,
	}
	if err := store.CreateSession(ctx, explicit); err != nil {
		t.Fatalf("first CreateSession explicit: %v", err)
	}
	if err := store.CreateSession(ctx, explicit); err == nil {
		t.Error("expected error for duplicate session id with explicit created_at")
	}
}

func TestCoverageSignupCorruptPublishAt(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	event := createSignupTestEvent(t, store, 10)

	if _, err := store.DB().Exec("UPDATE events SET publish_at = 'garbage' WHERE id = ?", event.ID); err != nil {
		t.Fatalf("corrupting publish_at: %v", err)
	}
	if _, err := store.CreateSignup(ctx, SignupInput{
		EventID:   event.ID,
		GuestName: "Corrupt Publish",
		PartySize: 1,
	}); err == nil {
		t.Error("expected error for corrupt publish_at during signup")
	}
}

func TestCoverageEventDateParseBranch(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	// Right length, impossible date: exercises the time.Parse failure branch
	// rather than the length check.
	in := EventInput{Title: "Dinner", EventDate: "2026-13-45", Capacity: 10}
	if _, err := store.CreateEvent(ctx, in); err == nil {
		t.Error("expected parse error for impossible but correctly sized date")
	}
	if _, err := store.UpdateEvent(ctx, 1, in); err == nil {
		t.Error("expected parse error for impossible date on update")
	}

	// Wrong length: exercises the length-check rejection.
	in.EventDate = "2026-1-5"
	if _, err := store.CreateEvent(ctx, in); err == nil {
		t.Error("expected length error for short date")
	}
}

func TestCoverageEmailJobEventAndSignupLinks(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	event := createSignupTestEvent(t, store, 10)
	signup, err := store.CreateSignup(ctx, SignupInput{
		EventID:   event.ID,
		GuestName: "Linked Guest",
		PartySize: 1,
	})
	if err != nil {
		t.Fatalf("CreateSignup: %v", err)
	}

	in := validEmailJobInput(time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC))
	in.EventID = &event.ID
	in.SignupID = &signup.ID
	job, err := store.CreateEmailJob(ctx, in)
	if err != nil {
		t.Fatalf("CreateEmailJob with links: %v", err)
	}
	if job.EventID == nil || *job.EventID != event.ID {
		t.Errorf("EventID = %v, want %d", job.EventID, event.ID)
	}
	if job.SignupID == nil || *job.SignupID != signup.ID {
		t.Errorf("SignupID = %v, want %d", job.SignupID, signup.ID)
	}
}

func TestCoverageContentEmailTimeHelpers(t *testing.T) {
	want := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	got, err := scanContentEmailSQLiteTime(want)
	if err != nil || !got.Equal(want) {
		t.Errorf("scanContentEmailSQLiteTime(time.Time) = %v, %v; want %v", got, err, want)
	}

	got, err = scanContentEmailSQLiteTime("2026-01-02 03:04:05")
	if err != nil || !got.Equal(want) {
		t.Errorf("scanContentEmailSQLiteTime(string) = %v, %v; want %v", got, err, want)
	}

	got, err = scanContentEmailSQLiteTime([]byte("2026-01-02 03:04:05"))
	if err != nil || !got.Equal(want) {
		t.Errorf("scanContentEmailSQLiteTime([]byte) = %v, %v; want %v", got, err, want)
	}

	if _, err := scanContentEmailSQLiteTime(nil); err == nil {
		t.Error("expected error for nil timestamp")
	}
	if _, err := scanContentEmailSQLiteTime(42); err == nil {
		t.Error("expected error for unsupported type")
	}

	nilGot, err := scanNullableContentEmailSQLiteTime(nil)
	if err != nil || nilGot != nil {
		t.Errorf("scanNullableContentEmailSQLiteTime(nil) = %v, %v; want nil, nil", nilGot, err)
	}
	validGot, err := scanNullableContentEmailSQLiteTime("2026-01-02 03:04:05")
	if err != nil || validGot == nil || !validGot.Equal(want) {
		t.Errorf("scanNullableContentEmailSQLiteTime(valid) = %v, %v; want %v", validGot, err, want)
	}
	if _, err := scanNullableContentEmailSQLiteTime("garbage"); err == nil {
		t.Error("expected error for unparseable nullable timestamp")
	}

	valid := []string{
		"2026-01-02T03:04:05.000000001Z",
		"2026-01-02 03:04:05.123456789Z",
		"2026-01-02T03:04:05.123456789+02:00",
		"2026-01-02 03:04:05.123456789-07:00",
		"2026-01-02T03:04:05.123456789-07:00",
		"2026-01-02 03:04:05.123456789",
		"2026-01-02T03:04:05.123456789",
		"2026-01-02 03:04:05",
		"2026-01-02T03:04:05",
		"2026-01-02 03:04",
		"2026-01-02T03:04",
		"2026-01-02",
	}
	for _, value := range valid {
		if _, err := parseContentEmailSQLiteTime(value); err != nil {
			t.Errorf("parseContentEmailSQLiteTime(%q): unexpected error %v", value, err)
		}
	}
	if _, err := parseContentEmailSQLiteTime("not a timestamp"); err == nil {
		t.Error("expected error for unparseable value")
	}
}

func TestCoverageClosedDBErrorPaths(t *testing.T) {
	// Every store method must surface a wrapped error rather than panic when
	// the underlying database is closed. This deterministically exercises the
	// query/exec error branches that never fail against a healthy SQLite file.
	ctx := context.Background()
	store := openTestStore(t)
	if err := store.DB().Close(); err != nil {
		t.Fatalf("closing db: %v", err)
	}

	validEvent := EventInput{Title: "Dinner", EventDate: "2099-03-15", Capacity: 10}
	if _, err := store.CreateEvent(ctx, validEvent); err == nil {
		t.Error("CreateEvent on closed db: expected error")
	}
	if _, err := store.UpdateEvent(ctx, 1, validEvent); err == nil {
		t.Error("UpdateEvent on closed db: expected error")
	}
	if _, err := store.GetEvent(ctx, 1); err == nil {
		t.Error("GetEvent on closed db: expected error")
	}
	if _, err := store.ListEvents(ctx); err == nil {
		t.Error("ListEvents on closed db: expected error")
	}
	if _, err := store.ListPublicEvents(ctx, time.Now().UTC()); err == nil {
		t.Error("ListPublicEvents on closed db: expected error")
	}
	if err := store.DeleteEvent(ctx, 1); err == nil {
		t.Error("DeleteEvent on closed db: expected error")
	}

	if _, err := store.CreateSignup(ctx, SignupInput{EventID: 1, GuestName: "G", PartySize: 1}); err == nil {
		t.Error("CreateSignup on closed db: expected error")
	}
	if _, err := store.ListSignupsForEvent(ctx, 1); err == nil {
		t.Error("ListSignupsForEvent on closed db: expected error")
	}
	if _, err := store.GetSignup(ctx, 1); err == nil {
		t.Error("GetSignup on closed db: expected error")
	}
	if _, err := store.CancelSignup(ctx, 1); err == nil {
		t.Error("CancelSignup on closed db: expected error")
	}

	if _, err := store.CreateUser(ctx, "closed@example.com", "hash", "Closed", "member"); err == nil {
		t.Error("CreateUser on closed db: expected error")
	}
	if _, err := store.UserByID(ctx, 1); err == nil {
		t.Error("UserByID on closed db: expected error")
	}
	if _, err := store.ListUsers(ctx); err == nil {
		t.Error("ListUsers on closed db: expected error")
	}
	if _, err := store.SetUserDisabled(ctx, 1, true); err == nil {
		t.Error("SetUserDisabled on closed db: expected error")
	}
	if err := store.SetUserPasswordHash(ctx, 1, "hash"); err == nil {
		t.Error("SetUserPasswordHash on closed db: expected error")
	}

	if err := store.CreateSession(ctx, Session{
		ID:        "closed",
		UserID:    1,
		CSRFToken: "csrf",
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	}); err == nil {
		t.Error("CreateSession on closed db: expected error")
	}
	if err := store.CreateSession(ctx, Session{
		ID:        "closed-explicit",
		UserID:    1,
		CSRFToken: "csrf",
		CreatedAt: time.Now().UTC(),
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	}); err == nil {
		t.Error("CreateSession explicit created_at on closed db: expected error")
	}
	if _, err := store.SessionByID(ctx, "closed"); err == nil {
		t.Error("SessionByID on closed db: expected error")
	}
	if err := store.DeleteSession(ctx, "closed"); err == nil {
		t.Error("DeleteSession on closed db: expected error")
	}
	if err := store.DeleteSessionsForUser(ctx, 1); err == nil {
		t.Error("DeleteSessionsForUser on closed db: expected error")
	}
	if err := store.DeleteExpiredSessions(ctx, time.Now().UTC()); err == nil {
		t.Error("DeleteExpiredSessions on closed db: expected error")
	}

	if _, err := store.UpsertContent(ctx, "key", "md", "html", nil); err == nil {
		t.Error("UpsertContent on closed db: expected error")
	}
	if _, err := store.ContentByKey(ctx, "key"); err == nil {
		t.Error("ContentByKey on closed db: expected error")
	}
	if _, err := store.ListContent(ctx); err == nil {
		t.Error("ListContent on closed db: expected error")
	}

	if _, err := store.CreateEmailJob(ctx, validEmailJobInput(time.Now().UTC())); err == nil {
		t.Error("CreateEmailJob on closed db: expected error")
	}
	if _, err := store.ListEmailJobs(ctx, "", 0); err == nil {
		t.Error("ListEmailJobs on closed db: expected error")
	}
	if _, err := store.ListDueEmailJobs(ctx, time.Now().UTC(), 0); err == nil {
		t.Error("ListDueEmailJobs on closed db: expected error")
	}
	if err := store.MarkEmailJobSent(ctx, 1, time.Now().UTC()); err == nil {
		t.Error("MarkEmailJobSent on closed db: expected error")
	}
	if err := store.MarkEmailJobFailed(ctx, 1, "boom"); err == nil {
		t.Error("MarkEmailJobFailed on closed db: expected error")
	}
}

func TestCoverageSmallHelpers(t *testing.T) {
	if isUniqueConstraintError(nil) {
		t.Error("isUniqueConstraintError(nil) = true, want false")
	}
	if isUniqueConstraintError(errors.New("some other error")) {
		t.Error("isUniqueConstraintError(other) = true, want false")
	}
	if !isUniqueConstraintError(errors.New("UNIQUE constraint failed: x")) {
		t.Error("isUniqueConstraintError(unique) = false, want true")
	}

	if err := validateOptionalClockTime("", "start_time"); err != nil {
		t.Errorf("empty clock time should be valid: %v", err)
	}
	if err := validateOptionalClockTime("23:59", "start_time"); err != nil {
		t.Errorf("valid clock time rejected: %v", err)
	}
	if err := validateOptionalClockTime("24:00", "end_time"); err == nil {
		t.Error("expected error for invalid clock time")
	}

	if nullableString("") != nil {
		t.Error("nullableString empty should be nil")
	}
	if nullableString("x") != "x" {
		t.Error("nullableString non-empty should pass through")
	}
	if nullableTime(nil) != nil {
		t.Error("nullableTime nil should be nil")
	}
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if got := nullableTime(&now); got != "2026-01-02 03:04:05.000000000" {
		t.Errorf("nullableTime = %v, want formatted string", got)
	}

	if sqliteBool(true) != 1 || sqliteBool(false) != 0 {
		t.Error("sqliteBool mapping incorrect")
	}

	if !validUserRole("member") || !validUserRole("admin") || !validUserRole("superuser") {
		t.Error("validUserRole mismatch: member, admin and superuser must all be valid")
	}
	if validUserRole("overlord") || validUserRole("") {
		t.Error("validUserRole mismatch: unknown roles must be rejected")
	}
}

func TestListSignupsForUserAndRosterCoverage(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	user := mustCreateUser(t, store, "roster-member@example.com", "member")

	event, err := store.CreateEvent(ctx, EventInput{
		Title: "Roster Event", EventDate: "2099-01-01", Capacity: 10, Published: true,
	})
	if err != nil {
		t.Fatalf("create event: %v", err)
	}
	userID := user.ID
	if _, err := store.CreateSignup(ctx, SignupInput{EventID: event.ID, UserID: &userID, PartySize: 2}); err != nil {
		t.Fatalf("create signup: %v", err)
	}

	mine, err := store.ListSignupsForUser(ctx, user.ID)
	if err != nil || len(mine) != 1 {
		t.Fatalf("signups for user = %d err %v, want 1", len(mine), err)
	}
	roster, err := store.ListRosterForEvent(ctx, event.ID)
	if err != nil || len(roster) != 1 {
		t.Fatalf("roster = %d err %v, want 1", len(roster), err)
	}
}
