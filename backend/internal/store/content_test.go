package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	appdb "github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/db"
)

func newContentEmailTestStore(t *testing.T) *Store {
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

func insertContentTestUser(t *testing.T, s *Store, email string) int64 {
	t.Helper()

	result, err := s.db.Exec(
		"INSERT INTO users (email, password_hash, display_name, role) VALUES (?, ?, ?, 'admin')",
		email, "hash", "Admin User",
	)
	if err != nil {
		t.Fatalf("inserting user: %v", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		t.Fatalf("reading user id: %v", err)
	}
	return id
}

func TestUpsertContentValidatesKey(t *testing.T) {
	s := newContentEmailTestStore(t)

	for _, key := range []string{"", "   ", "\t\n"} {
		if _, err := s.UpsertContent(context.Background(), key, "markdown", "html", nil); err == nil {
			t.Errorf("UpsertContent with key %q: expected validation error", key)
		}
	}
}

func TestUpsertContentCreateUpdateAndNullableUpdatedBy(t *testing.T) {
	s := newContentEmailTestStore(t)
	ctx := context.Background()

	created, err := s.UpsertContent(ctx, "home.hero", "# Hello", "<h1>Hello</h1>", nil)
	if err != nil {
		t.Fatalf("creating content: %v", err)
	}
	if created.ID == 0 {
		t.Error("created content ID is zero")
	}
	if created.ContentKey != "home.hero" || created.ContentMD != "# Hello" || created.ContentHTML != "<h1>Hello</h1>" {
		t.Errorf("created content mismatch: %+v", created)
	}
	if created.UpdatedBy != nil {
		t.Errorf("UpdatedBy = %v, want NULL", *created.UpdatedBy)
	}
	if created.CreatedAt.IsZero() || created.UpdatedAt.IsZero() {
		t.Error("created_at and updated_at should be populated")
	}

	// Force the row's timestamp into the past so the upsert must visibly refresh it.
	if _, err := s.db.Exec("UPDATE site_content SET updated_at = '2000-01-01 00:00:00' WHERE id = ?", created.ID); err != nil {
		t.Fatalf("backdating updated_at: %v", err)
	}

	userID := insertContentTestUser(t, s, "admin@example.com")
	updated, err := s.UpsertContent(ctx, "home.hero", "# Updated", "<h1>Updated</h1>", &userID)
	if err != nil {
		t.Fatalf("updating content: %v", err)
	}
	if updated.ID != created.ID {
		t.Errorf("upsert ID = %d, want existing ID %d", updated.ID, created.ID)
	}
	if updated.ContentMD != "# Updated" || updated.ContentHTML != "<h1>Updated</h1>" {
		t.Errorf("updated content mismatch: %+v", updated)
	}
	if updated.UpdatedBy == nil || *updated.UpdatedBy != userID {
		t.Errorf("UpdatedBy = %v, want %d", updated.UpdatedBy, userID)
	}
	if updated.UpdatedAt.Year() == 2000 {
		t.Error("upsert did not refresh updated_at")
	}
	if !updated.CreatedAt.Equal(created.CreatedAt) {
		t.Errorf("CreatedAt changed from %v to %v", created.CreatedAt, updated.CreatedAt)
	}

	cleared, err := s.UpsertContent(ctx, "home.hero", "# Cleared", "<h1>Cleared</h1>", nil)
	if err != nil {
		t.Fatalf("clearing updated_by: %v", err)
	}
	if cleared.UpdatedBy != nil {
		t.Errorf("UpdatedBy after nil upsert = %v, want NULL", *cleared.UpdatedBy)
	}
}

func TestContentByKey(t *testing.T) {
	s := newContentEmailTestStore(t)
	ctx := context.Background()

	created, err := s.UpsertContent(ctx, "about.body", "About **us**", "<p>About <strong>us</strong></p>", nil)
	if err != nil {
		t.Fatalf("creating content: %v", err)
	}

	got, err := s.ContentByKey(ctx, "about.body")
	if err != nil {
		t.Fatalf("ContentByKey: %v", err)
	}
	if got.ID != created.ID || got.ContentKey != created.ContentKey || got.ContentMD != created.ContentMD || got.ContentHTML != created.ContentHTML {
		t.Errorf("ContentByKey = %+v, want %+v", got, created)
	}

	if _, err := s.ContentByKey(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing key error = %v, want ErrNotFound", err)
	}
	if _, err := s.ContentByKey(ctx, ""); err == nil {
		t.Error("empty key: expected validation error")
	}
}

func TestContentScanNullableMarkdownAndHTML(t *testing.T) {
	s := newContentEmailTestStore(t)
	ctx := context.Background()

	if _, err := s.db.Exec(`INSERT INTO site_content
		(content_key, content_md, content_html, created_at, updated_at)
		VALUES ('nullable.block', NULL, NULL, '2026-01-02 03:04:05', '2026-01-02 03:04:05')`); err != nil {
		t.Fatalf("inserting nullable content: %v", err)
	}

	got, err := s.ContentByKey(ctx, "nullable.block")
	if err != nil {
		t.Fatalf("ContentByKey nullable content: %v", err)
	}
	if got.ContentMD != "" || got.ContentHTML != "" {
		t.Errorf("NULL markdown/HTML scanned as %q/%q, want empty strings", got.ContentMD, got.ContentHTML)
	}
	if got.UpdatedBy != nil {
		t.Errorf("UpdatedBy = %v, want NULL", *got.UpdatedBy)
	}
}

func TestListContent(t *testing.T) {
	s := newContentEmailTestStore(t)
	ctx := context.Background()

	for _, key := range []string{"zeta", "alpha", "middle"} {
		if _, err := s.UpsertContent(ctx, key, key+" markdown", key+" html", nil); err != nil {
			t.Fatalf("creating %q: %v", key, err)
		}
	}

	contents, err := s.ListContent(ctx)
	if err != nil {
		t.Fatalf("ListContent: %v", err)
	}
	if len(contents) != 3 {
		t.Fatalf("ListContent length = %d, want 3", len(contents))
	}
	wantKeys := []string{"alpha", "middle", "zeta"}
	for i, want := range wantKeys {
		if contents[i].ContentKey != want {
			t.Errorf("contents[%d].ContentKey = %q, want %q", i, contents[i].ContentKey, want)
		}
		if contents[i].ContentMD != want+" markdown" || contents[i].ContentHTML != want+" html" {
			t.Errorf("contents[%d] content mismatch: %+v", i, contents[i])
		}
	}
}
