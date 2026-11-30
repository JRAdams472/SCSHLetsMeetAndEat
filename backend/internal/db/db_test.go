package db

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func openMigrated(t *testing.T) *sql.DB {
	t.Helper()

	path := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	if err := Migrate(db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return db
}

func tableExists(t *testing.T, db *sql.DB, table string) bool {
	t.Helper()
	var count int
	err := db.QueryRow(
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table,
	).Scan(&count)
	if err != nil {
		t.Fatalf("checking table %q: %v", table, err)
	}
	return count > 0
}

func TestOpenAndMigrateCreatesTables(t *testing.T) {
	db := openMigrated(t)

	for _, table := range []string{
		"schema_migrations",
		"users",
		"sessions",
		"email_login_tokens",
		"events",
		"event_signups",
		"site_content",
		"email_jobs",
	} {
		if !tableExists(t, db, table) {
			t.Errorf("table %q does not exist after migration", table)
		}
	}
}

func TestMigrateIsIdempotent(t *testing.T) {
	db := openMigrated(t)

	if err := Migrate(db); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}

	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&count); err != nil {
		t.Fatalf("counting migrations: %v", err)
	}
	names, err := migrationNames()
	if err != nil {
		t.Fatalf("listing migrations: %v", err)
	}
	if count != len(names) {
		t.Errorf("schema_migrations count = %d, want %d (one per embedded migration, no duplicates)", count, len(names))
	}
}

func TestEventsSchemaShape(t *testing.T) {
	db := openMigrated(t)

	// Insert an event exercising the required columns, including a NULL
	// publish_at for unscheduled publication.
	_, err := db.Exec(`INSERT INTO events
		(title, banner_image, event_date, start_time, end_time,
		 description_md, description_html, location, host_name, host_contact,
		 capacity, published, publish_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL)`,
		"Test Dinner", "/images/banner.png", "2026-03-15", "18:00", "21:00",
		"# Menu\nPot luck", "<h1>Menu</h1><p>Pot luck</p>", "Clubhouse",
		"Jane Host", "jane@example.com", 40, 1)
	if err != nil {
		t.Fatalf("inserting event: %v", err)
	}

	var (
		title     string
		published int
		publishAt sql.NullTime
		capacity  sql.NullInt64
	)
	err = db.QueryRow("SELECT title, published, publish_at, capacity FROM events WHERE id = 1").
		Scan(&title, &published, &publishAt, &capacity)
	if err != nil {
		t.Fatalf("reading event: %v", err)
	}
	if title != "Test Dinner" {
		t.Errorf("title = %q, want %q", title, "Test Dinner")
	}
	if published != 1 {
		t.Errorf("published = %d, want 1", published)
	}
	if publishAt.Valid {
		t.Error("publish_at should be NULL when not scheduled")
	}
	if !capacity.Valid || capacity.Int64 != 40 {
		t.Errorf("capacity = %v, want 40", capacity)
	}

	// publish_at must accept a scheduled timestamp.
	_, err = db.Exec(`INSERT INTO events (title, event_date, capacity, published, publish_at)
		VALUES (?, ?, 20, 0, '2026-04-01 09:00:00')`, "Future Dinner", "2026-04-15")
	if err != nil {
		t.Fatalf("inserting scheduled event: %v", err)
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM events WHERE publish_at IS NOT NULL").Scan(&count); err != nil {
		t.Fatalf("counting scheduled events: %v", err)
	}
	if count != 1 {
		t.Errorf("events with publish_at = %d, want 1", count)
	}
}

func TestEventSignupsCapacitySupport(t *testing.T) {
	db := openMigrated(t)

	if _, err := db.Exec(`INSERT INTO events (title, event_date, capacity, published)
		VALUES ('Dinner', '2026-03-15', 5, 1)`); err != nil {
		t.Fatalf("inserting event: %v", err)
	}

	// Confirmed signup of party 3, waitlisted party of 2, cancelled party of 4.
	for _, s := range []struct {
		party  int
		status string
	}{
		{3, "confirmed"},
		{2, "waitlist"},
		{4, "cancelled"},
	} {
		_, err := db.Exec(
			"INSERT INTO event_signups (event_id, guest_name, party_size, status) VALUES (1, ?, ?, ?)",
			"Guest", s.party, s.status)
		if err != nil {
			t.Fatalf("inserting signup (%s): %v", s.status, err)
		}
	}

	// Capacity counting pattern: sum confirmed party sizes only.
	var confirmed int
	err := db.QueryRow(
		"SELECT COALESCE(SUM(party_size), 0) FROM event_signups WHERE event_id = 1 AND status = 'confirmed'",
	).Scan(&confirmed)
	if err != nil {
		t.Fatalf("summing confirmed party sizes: %v", err)
	}
	if confirmed != 3 {
		t.Errorf("confirmed seats = %d, want 3", confirmed)
	}
}

func TestSignupPartySizeCapAndUserDisabledFlag(t *testing.T) {
	db := openMigrated(t)

	if _, err := db.Exec(`INSERT INTO events (title, event_date, capacity, published)
		VALUES ('Dinner', '2026-03-15', 10, 1)`); err != nil {
		t.Fatalf("inserting event: %v", err)
	}

	if _, err := db.Exec("INSERT INTO event_signups (event_id, party_size, status) VALUES (1, 5, 'confirmed')"); err == nil {
		t.Error("expected party_size greater than 4 to be rejected")
	}

	if _, err := db.Exec("INSERT INTO users (email, password_hash, display_name, role, disabled) VALUES ('member@example.com', 'hash', 'Member', 'member', 1)"); err != nil {
		t.Fatalf("inserting disabled user: %v", err)
	}
	var disabled int
	if err := db.QueryRow("SELECT disabled FROM users WHERE email = 'member@example.com'").Scan(&disabled); err != nil {
		t.Fatalf("reading disabled flag: %v", err)
	}
	if disabled != 1 {
		t.Errorf("disabled = %d, want 1", disabled)
	}
}

func TestForeignKeysEnforced(t *testing.T) {
	db := openMigrated(t)

	var fk int
	if err := db.QueryRow("PRAGMA foreign_keys").Scan(&fk); err != nil {
		t.Fatalf("reading foreign_keys pragma: %v", err)
	}
	if fk != 1 {
		t.Errorf("foreign_keys pragma = %d, want 1", fk)
	}

	// A signup referencing a nonexistent event must be rejected.
	_, err := db.Exec(
		"INSERT INTO event_signups (event_id, party_size, status) VALUES (999, 1, 'confirmed')")
	if err == nil {
		t.Error("expected foreign key violation for signup referencing missing event")
	}
}

func TestMigrationMetadataRecorded(t *testing.T) {
	db := openMigrated(t)

	var version string
	var appliedAt string
	err := db.QueryRow("SELECT version, applied_at FROM schema_migrations").Scan(&version, &appliedAt)
	if err != nil {
		t.Fatalf("reading schema_migrations: %v", err)
	}
	if version != "0001_init" {
		t.Errorf("version = %q, want %q", version, "0001_init")
	}
	if appliedAt == "" {
		t.Error("applied_at should not be empty")
	}
}

func TestOpenInvalidPath(t *testing.T) {
	// A path inside a nonexistent directory chain that cannot be created
	// should surface an error on first use rather than silently succeeding.
	path := filepath.Join(t.TempDir(), "missing-dir", "sub", "test.db")
	db, err := Open(path)
	if err != nil {
		// Erroring at Open time is acceptable.
		return
	}
	defer db.Close()
	if err := Migrate(db); err == nil {
		t.Error("expected error migrating a database in a nonexistent directory")
	}
}

func TestMigrationErrorBranches(t *testing.T) {
	t.Run("isApplied reports query errors", func(t *testing.T) {
		db := openMigrated(t)
		db.Close()
		if _, err := isApplied(db, "0001_init"); err == nil {
			t.Error("expected error querying migrations on a closed database")
		}
	})

	t.Run("applyMigration reports invalid SQL", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "invalid.db")
		db, err := Open(path)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		defer db.Close()
		if err := applyMigration(db, "bad_sql", "THIS IS NOT SQL"); err == nil {
			t.Error("expected invalid migration SQL to return an error")
		}
	})

	t.Run("applyMigration reports duplicate version records", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "duplicate.db")
		db, err := Open(path)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		defer db.Close()
		if _, err := db.Exec(`CREATE TABLE schema_migrations (
			version TEXT PRIMARY KEY,
			applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`); err != nil {
			t.Fatalf("creating schema_migrations: %v", err)
		}
		if err := applyMigration(db, "duplicate", "SELECT 1"); err != nil {
			t.Fatalf("first applyMigration: %v", err)
		}
		if err := applyMigration(db, "duplicate", "SELECT 1"); err == nil {
			t.Error("expected duplicate migration version to return an error")
		}
	})
}

// TestSuperuserMigrationPreservesExistingData applies the pre-superuser
// schema first, seeds an admin with dependent rows, then runs the remaining
// migrations and checks that nothing was lost — the users-table rebuild in
// 0003 must not cascade-delete dependent data.
func TestSuperuserMigrationPreservesExistingData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	// Apply only the first two migrations manually, as an existing
	// production database would have them.
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version    TEXT PRIMARY KEY,
		applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		t.Fatalf("creating schema_migrations: %v", err)
	}
	for _, name := range []string{"migrations/0001_init.sql", "migrations/0002_phase2.sql"} {
		body, err := migrationFS.ReadFile(name)
		if err != nil {
			t.Fatalf("reading %q: %v", name, err)
		}
		version := name[len("migrations/") : len(name)-len(".sql")]
		if err := applyMigration(db, version, string(body)); err != nil {
			t.Fatalf("applying %q: %v", name, err)
		}
	}

	// Seed an admin account with a session and an event signup — dependent
	// rows the rebuild must not lose.
	if _, err := db.Exec(`INSERT INTO users (email, password_hash, display_name, role)
		VALUES ('admin@example.com', 'hash', 'Admin', 'admin')`); err != nil {
		t.Fatalf("seeding admin: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO sessions (id, user_id, expires_at)
		VALUES ('tok', 1, '2099-01-01 00:00:00')`); err != nil {
		t.Fatalf("seeding session: %v", err)
	}

	// Run the full migration path — this applies 0003.
	if err := Migrate(db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	var role, email string
	if err := db.QueryRow("SELECT email, role FROM users WHERE id = 1").Scan(&email, &role); err != nil {
		t.Fatalf("admin row missing after migration: %v", err)
	}
	if role != "admin" || email != "admin@example.com" {
		t.Errorf("admin row corrupted: email=%q role=%q", email, role)
	}

	var sessions int
	if err := db.QueryRow("SELECT COUNT(*) FROM sessions WHERE user_id = 1").Scan(&sessions); err != nil {
		t.Fatalf("reading sessions: %v", err)
	}
	if sessions != 1 {
		t.Errorf("session count = %d, want 1 — dependent rows lost in rebuild", sessions)
	}

	// The new role must be accepted, and garbage roles still rejected.
	if _, err := db.Exec(`INSERT INTO users (email, password_hash, display_name, role)
		VALUES ('root@example.com', 'hash', 'Root', 'superuser')`); err != nil {
		t.Errorf("superuser role rejected after migration: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO users (email, password_hash, display_name, role)
		VALUES ('evil@example.com', 'hash', 'Evil', 'overlord')`); err == nil {
		t.Error("invalid role accepted after migration — CHECK constraint missing")
	}

	for _, table := range []string{"identity_attestations", "role_audit_events"} {
		if !tableExists(t, db, table) {
			t.Errorf("table %q missing after migration", table)
		}
	}

	// Foreign-key enforcement must be back on after migrations complete.
	var fk int
	if err := db.QueryRow("PRAGMA foreign_keys").Scan(&fk); err != nil {
		t.Fatalf("reading foreign_keys pragma: %v", err)
	}
	if fk != 1 {
		t.Error("foreign-key enforcement not re-enabled after migrations")
	}
}
