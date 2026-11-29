package store

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
)

func TestConcurrentSignupsCannotExceedCapacity(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	event, err := store.CreateEvent(ctx, EventInput{
		Title:     "Limited Dinner",
		EventDate: "2099-06-15",
		Capacity:  4,
		Published: true,
	})
	if err != nil {
		t.Fatalf("CreateEvent: %v", err)
	}

	const attempts = 12
	userIDs := make([]int64, attempts)
	for i := range userIDs {
		user, err := store.CreateUser(ctx, fmt.Sprintf("member%d@example.com", i), "hash", "Member", "member")
		if err != nil {
			t.Fatalf("CreateUser %d: %v", i, err)
		}
		userIDs[i] = user.ID
	}

	var wg sync.WaitGroup
	results := make(chan error, attempts)
	for _, userID := range userIDs {
		userID := userID
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := store.CreateSignup(ctx, SignupInput{
				EventID:   event.ID,
				UserID:    &userID,
				PartySize: 1,
			})
			results <- err
		}()
	}
	wg.Wait()
	close(results)

	successes := 0
	capacityRejections := 0
	for err := range results {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, ErrCapacityExceeded):
			capacityRejections++
		default:
			t.Errorf("unexpected concurrent signup error: %v", err)
		}
	}
	if successes != 4 {
		t.Errorf("successful signups = %d, want exactly capacity 4", successes)
	}
	if capacityRejections != attempts-4 {
		t.Errorf("capacity rejections = %d, want %d", capacityRejections, attempts-4)
	}

	got, err := store.GetEvent(ctx, event.ID)
	if err != nil {
		t.Fatalf("GetEvent: %v", err)
	}
	if got.SignupCount != 4 {
		t.Errorf("SignupCount = %d, want 4", got.SignupCount)
	}
}
