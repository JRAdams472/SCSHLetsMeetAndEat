package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/db"
)

func newAuthTestStore(t *testing.T) *Store {
	t.Helper()

	path := filepath.Join(t.TempDir(), "test.db")
	sqlDB, err := db.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { sqlDB.Close() })

	if err := db.Migrate(sqlDB); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return New(sqlDB)
}

func TestCreateUserNormalizesEmailAndRoundTrips(t *testing.T) {
	store := newAuthTestStore(t)
	ctx := context.Background()

	created, err := store.CreateUser(ctx, "  User@Example.COM  ", "hash-1", "Test User", "host")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if created.ID == 0 {
		t.Error("created user ID should be nonzero")
	}
	if created.Email != "user@example.com" {
		t.Errorf("Email = %q, want normalized user@example.com", created.Email)
	}
	if created.PasswordHash != "hash-1" {
		t.Errorf("PasswordHash = %q, want hash-1", created.PasswordHash)
	}
	if created.DisplayName != "Test User" {
		t.Errorf("DisplayName = %q, want Test User", created.DisplayName)
	}
	if created.Role != "host" {
		t.Errorf("Role = %q, want host", created.Role)
	}
	if created.Disabled {
		t.Error("new user should not be disabled")
	}
	if created.EmailVerifiedAt != nil {
		t.Errorf("EmailVerifiedAt = %v, want nil", created.EmailVerifiedAt)
	}
	if created.CreatedAt.IsZero() || created.UpdatedAt.IsZero() {
		t.Errorf("CreatedAt/UpdatedAt should be populated: %v / %v", created.CreatedAt, created.UpdatedAt)
	}

	byEmail, err := store.UserByEmail(ctx, " USER@example.com ")
	if err != nil {
		t.Fatalf("UserByEmail with unnormalized input: %v", err)
	}
	if byEmail.ID != created.ID {
		t.Errorf("UserByEmail ID = %d, want %d", byEmail.ID, created.ID)
	}

	byID, err := store.UserByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("UserByID: %v", err)
	}
	if byID.Email != created.Email || byID.PasswordHash != created.PasswordHash {
		t.Errorf("UserByID roundtrip = %+v, want email/hash from %+v", byID, created)
	}
}

func TestCreateUserValidation(t *testing.T) {
	store := newAuthTestStore(t)
	ctx := context.Background()

	tests := []struct {
		name         string
		email        string
		passwordHash string
		displayName  string
		role         string
	}{
		{"empty email", " ", "hash", "Name", "member"},
		{"empty password hash", "user@example.com", "", "Name", "member"},
		{"empty display name", "user@example.com", "hash", " ", "member"},
		{"empty role", "user@example.com", "hash", "Name", ""},
		{"invalid role", "user@example.com", "hash", "Name", "owner"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := store.CreateUser(ctx, tt.email, tt.passwordHash, tt.displayName, tt.role); err == nil {
				t.Error("expected validation error")
			}
		})
	}
}

func TestCreateUserDuplicateEmail(t *testing.T) {
	store := newAuthTestStore(t)
	ctx := context.Background()

	if _, err := store.CreateUser(ctx, "duplicate@example.com", "hash", "One", "member"); err != nil {
		t.Fatalf("CreateUser first user: %v", err)
	}
	_, err := store.CreateUser(ctx, " DUPLICATE@example.com ", "other-hash", "Two", "member")
	if !errors.Is(err, ErrDuplicateEmail) {
		t.Fatalf("duplicate CreateUser error = %v, want ErrDuplicateEmail", err)
	}
}

func TestUserNotFound(t *testing.T) {
	store := newAuthTestStore(t)
	ctx := context.Background()

	if _, err := store.UserByEmail(ctx, "missing@example.com"); !errors.Is(err, ErrNotFound) {
		t.Errorf("UserByEmail missing error = %v, want ErrNotFound", err)
	}
	if _, err := store.UserByID(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Errorf("UserByID missing error = %v, want ErrNotFound", err)
	}
}

func TestListUsers(t *testing.T) {
	store := newAuthTestStore(t)
	ctx := context.Background()

	for _, user := range []struct {
		email string
		name  string
		role  string
	}{
		{"zeta@example.com", "Zeta", "member"},
		{"alpha@example.com", "Alpha", "admin"},
	} {
		if _, err := store.CreateUser(ctx, user.email, "hash", user.name, user.role); err != nil {
			t.Fatalf("CreateUser %s: %v", user.email, err)
		}
	}

	users, err := store.ListUsers(ctx)
	if err != nil {
		t.Fatalf("ListUsers: %v", err)
	}
	if len(users) != 2 {
		t.Fatalf("len(users) = %d, want 2", len(users))
	}
	if users[0].Email != "alpha@example.com" || users[1].Email != "zeta@example.com" {
		t.Errorf("users ordered as %q, %q; want alpha then zeta", users[0].Email, users[1].Email)
	}
	if users[0].PasswordHash != "hash" || users[1].PasswordHash != "hash" {
		t.Error("ListUsers should include password hashes needed by auth")
	}
}

func TestSetUserDisabled(t *testing.T) {
	store := newAuthTestStore(t)
	ctx := context.Background()

	created, err := store.CreateUser(ctx, "disable@example.com", "hash", "Disable Me", "member")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	oldUpdatedAt := "2020-01-01 00:00:00"
	if _, err := store.DB().ExecContext(ctx,
		"UPDATE users SET updated_at = ? WHERE id = ?", oldUpdatedAt, created.ID); err != nil {
		t.Fatalf("aging updated_at: %v", err)
	}

	disabled, err := store.SetUserDisabled(ctx, created.ID, true)
	if err != nil {
		t.Fatalf("SetUserDisabled(true): %v", err)
	}
	if !disabled.Disabled {
		t.Error("SetUserDisabled(true) returned user with Disabled = false")
	}
	if disabled.UpdatedAt.IsZero() {
		t.Error("UpdatedAt should remain populated after disabled update")
	}
	if !disabled.UpdatedAt.After(time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("UpdatedAt = %v, want CURRENT_TIMESTAMP newer than aged value", disabled.UpdatedAt)
	}

	enabled, err := store.SetUserDisabled(ctx, created.ID, false)
	if err != nil {
		t.Fatalf("SetUserDisabled(false): %v", err)
	}
	if enabled.Disabled {
		t.Error("SetUserDisabled(false) returned user with Disabled = true")
	}

	if _, err := store.SetUserDisabled(ctx, 999, true); !errors.Is(err, ErrNotFound) {
		t.Errorf("SetUserDisabled missing error = %v, want ErrNotFound", err)
	}
}

func TestSetUserPasswordHash(t *testing.T) {
	store := newAuthTestStore(t)
	ctx := context.Background()

	created, err := store.CreateUser(ctx, "password@example.com", "old-hash", "Password User", "member")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if err := store.SetUserPasswordHash(ctx, created.ID, "new-hash"); err != nil {
		t.Fatalf("SetUserPasswordHash: %v", err)
	}

	updated, err := store.UserByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("UserByID after password update: %v", err)
	}
	if updated.PasswordHash != "new-hash" {
		t.Errorf("PasswordHash = %q, want new-hash", updated.PasswordHash)
	}

	if err := store.SetUserPasswordHash(ctx, created.ID, ""); err == nil {
		t.Error("expected validation error for empty password hash")
	}
	if err := store.SetUserPasswordHash(ctx, 999, "hash"); !errors.Is(err, ErrNotFound) {
		t.Errorf("SetUserPasswordHash missing error = %v, want ErrNotFound", err)
	}
}

func TestUserScanNullableEmailVerifiedAt(t *testing.T) {
	store := newAuthTestStore(t)
	ctx := context.Background()

	created, err := store.CreateUser(ctx, "verified@example.com", "hash", "Verified User", "member")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	verifiedAt := "2026-01-02 03:04:05"
	if _, err := store.DB().ExecContext(ctx,
		"UPDATE users SET email_verified_at = ? WHERE id = ?", verifiedAt, created.ID); err != nil {
		t.Fatalf("setting email_verified_at: %v", err)
	}

	user, err := store.UserByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("UserByID: %v", err)
	}
	if user.EmailVerifiedAt == nil {
		t.Fatal("EmailVerifiedAt should not be nil")
	}
	want := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if !user.EmailVerifiedAt.Equal(want) {
		t.Errorf("EmailVerifiedAt = %v, want %v", user.EmailVerifiedAt, want)
	}
}
