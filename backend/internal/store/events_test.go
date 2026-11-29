package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	appdb "github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/db"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()

	database, err := appdb.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { database.Close() })
	if err := appdb.Migrate(database); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return New(database)
}

func TestEventCRUDRoundTrip(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	publishAt := time.Date(2026, 3, 1, 9, 30, 0, 0, time.UTC)

	created, err := store.CreateEvent(ctx, EventInput{
		Title:           "Spring Dinner",
		BannerImage:     "/images/spring.png",
		EventDate:       "2026-03-15",
		StartTime:       "18:00",
		EndTime:         "21:00",
		DescriptionMD:   "# Dinner",
		DescriptionHTML: "<h1>Dinner</h1>",
		Location:        "Clubhouse",
		HostName:        "Jane Host",
		HostContact:     "jane@example.com",
		Capacity:        40,
		Published:       true,
		PublishAt:       &publishAt,
	})
	if err != nil {
		t.Fatalf("CreateEvent: %v", err)
	}
	if created.ID == 0 {
		t.Error("created event ID is zero")
	}
	if created.Title != "Spring Dinner" || created.Capacity != 40 || !created.Published {
		t.Errorf("created event mismatch: %+v", created)
	}
	if created.EventDate != "2026-03-15" {
		t.Errorf("EventDate = %q, want %q", created.EventDate, "2026-03-15")
	}
	if created.PublishAt == nil || !created.PublishAt.Equal(publishAt) {
		t.Errorf("PublishAt = %v, want %v", created.PublishAt, publishAt)
	}
	if created.SignupCount != 0 {
		t.Errorf("SignupCount = %d, want 0", created.SignupCount)
	}
	if created.CreatedAt.IsZero() || created.UpdatedAt.IsZero() {
		t.Error("created/updated timestamps should not be zero")
	}

	updatedInput := EventInput{
		Title:     "Updated Dinner",
		EventDate: "2026-03-16",
		Capacity:  25,
		Published: false,
	}
	updated, err := store.UpdateEvent(ctx, created.ID, updatedInput)
	if err != nil {
		t.Fatalf("UpdateEvent: %v", err)
	}
	if updated.Title != "Updated Dinner" || updated.EventDate != "2026-03-16" || updated.Capacity != 25 {
		t.Errorf("updated event mismatch: %+v", updated)
	}
	if updated.BannerImage != "" || updated.StartTime != "" || updated.Location != "" || updated.HostName != "" {
		t.Errorf("empty optional inputs should scan as empty strings: %+v", updated)
	}
	if updated.PublishAt != nil {
		t.Errorf("PublishAt = %v, want nil", updated.PublishAt)
	}
	if updated.Published {
		t.Error("Published = true, want false")
	}

	got, err := store.GetEvent(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetEvent: %v", err)
	}
	if got.Title != updated.Title {
		t.Errorf("GetEvent title = %q, want %q", got.Title, updated.Title)
	}

	events, err := store.ListEvents(ctx)
	if err != nil {
		t.Fatalf("ListEvents: %v", err)
	}
	if len(events) != 1 || events[0].ID != created.ID {
		t.Fatalf("ListEvents = %+v, want one created event", events)
	}

	if err := store.DeleteEvent(ctx, created.ID); err != nil {
		t.Fatalf("DeleteEvent: %v", err)
	}
	if _, err := store.GetEvent(ctx, created.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetEvent after delete error = %v, want ErrNotFound", err)
	}
	if err := store.DeleteEvent(ctx, created.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("DeleteEvent missing error = %v, want ErrNotFound", err)
	}
	if _, err := store.UpdateEvent(ctx, created.ID, updatedInput); !errors.Is(err, ErrNotFound) {
		t.Errorf("UpdateEvent missing error = %v, want ErrNotFound", err)
	}
}

func TestEventValidation(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	valid := EventInput{Title: "Dinner", EventDate: "2026-03-15", Capacity: 10}

	bad := valid
	bad.Title = "  "
	if _, err := store.CreateEvent(ctx, bad); err == nil {
		t.Error("expected empty title validation error")
	}

	bad = valid
	bad.Capacity = 0
	if _, err := store.CreateEvent(ctx, bad); err == nil {
		t.Error("expected non-positive capacity validation error")
	}

	bad = valid
	bad.EventDate = "03/15/2026"
	if _, err := store.CreateEvent(ctx, bad); err == nil {
		t.Error("expected invalid event_date validation error")
	}

	bad = valid
	bad.StartTime = "6pm"
	if _, err := store.CreateEvent(ctx, bad); err == nil {
		t.Error("expected invalid start_time validation error")
	}
}

func TestListPublicEventsFiltersScheduledPublication(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	now := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	future := now.Add(time.Hour)
	past := now.Add(-time.Hour)

	mustCreate := func(title, date string, published bool, publishAt *time.Time) Event {
		t.Helper()
		event, err := store.CreateEvent(ctx, EventInput{
			Title:     title,
			EventDate: date,
			Capacity:  10,
			Published: published,
			PublishAt: publishAt,
		})
		if err != nil {
			t.Fatalf("CreateEvent %q: %v", title, err)
		}
		return event
	}

	liveNoSchedule := mustCreate("Live unscheduled", "2026-02-02", true, nil)
	livePastSchedule := mustCreate("Live past schedule", "2026-02-01", true, &past)
	mustCreate("Scheduled", "2026-02-03", true, &future)
	mustCreate("Draft", "2026-02-04", false, nil)

	events, err := store.ListPublicEvents(ctx, now)
	if err != nil {
		t.Fatalf("ListPublicEvents: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("len(ListPublicEvents) = %d, want 2: %+v", len(events), events)
	}
	if events[0].ID != livePastSchedule.ID || events[1].ID != liveNoSchedule.ID {
		t.Errorf("public events are not ordered by event_date ASC, id ASC: %+v", events)
	}

	if state := store.PublicationState(Event{Published: false}, now); state != "draft" {
		t.Errorf("PublicationState draft = %q", state)
	}
	if state := store.PublicationState(Event{Published: true, PublishAt: &future}, now); state != "scheduled" {
		t.Errorf("PublicationState scheduled = %q", state)
	}
	if state := store.PublicationState(Event{Published: true, PublishAt: &past}, now); state != "live" {
		t.Errorf("PublicationState live = %q", state)
	}
}
