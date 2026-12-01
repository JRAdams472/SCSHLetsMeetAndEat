package main

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/auth"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/db"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/store"
)

// provision runs the command against a fresh database in a temp directory,
// feeding password lines through stdin.
func provision(t *testing.T, dbPath, email, name, stdin string) (string, string, error) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	args := []string{"-db", dbPath}
	if email != "" {
		args = append(args, "-email", email)
	}
	if name != "" {
		args = append(args, "-name", name)
	}
	err := run(args, strings.NewReader(stdin), &stdout, &stderr)
	return stdout.String(), stderr.String(), err
}

func tempDBPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "data", "meetandeat.db")
}

func openStore(t *testing.T, dbPath string) (*store.Store, func()) {
	t.Helper()
	database, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.Migrate(database); err != nil {
		t.Fatalf("migrate db: %v", err)
	}
	return store.New(database), func() { database.Close() }
}

func TestProvisionCreatesSuperuserWithUsablePassword(t *testing.T) {
	dbPath := tempDBPath(t)
	stdout, _, err := provision(t, dbPath, "Root@Example.com ", "Root User", "correct horse battery\ncorrect horse battery\n")
	if err != nil {
		t.Fatalf("provision failed: %v", err)
	}
	if !strings.Contains(stdout, "Superuser created") {
		t.Fatalf("stdout missing confirmation: %q", stdout)
	}
	// Operational guidance must follow creation — the operator should never
	// be left unsure what to do next.
	if !strings.Contains(stdout, "BOOTSTRAP_ADMIN_EMAIL") {
		t.Fatalf("stdout missing bootstrap removal guidance: %q", stdout)
	}

	st, closeFn := openStore(t, dbPath)
	defer closeFn()

	user, err := st.UserByEmail(context.Background(), "root@example.com")
	if err != nil {
		t.Fatalf("superuser not found: %v", err)
	}
	if user.Role != "superuser" {
		t.Fatalf("role = %q, want superuser", user.Role)
	}
	if !auth.VerifyPassword(user.PasswordHash, "correct horse battery") {
		t.Fatal("stored password hash does not verify against the entered password")
	}

	count, err := st.CountActiveSuperusers(context.Background())
	if err != nil || count != 1 {
		t.Fatalf("active superuser count = %d, %v; want 1", count, err)
	}
}

func TestProvisionRefusesSecondSuperuser(t *testing.T) {
	dbPath := tempDBPath(t)
	if _, _, err := provision(t, dbPath, "root@example.com", "Root", "correct horse battery\ncorrect horse battery\n"); err != nil {
		t.Fatalf("first provision failed: %v", err)
	}
	_, _, err := provision(t, dbPath, "other@example.com", "Other", "correct horse battery\ncorrect horse battery\n")
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("second provision error = %v, want already-exists refusal", err)
	}
}

func TestProvisionRefusesExistingEmail(t *testing.T) {
	dbPath := tempDBPath(t)
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		t.Fatalf("create db dir: %v", err)
	}
	st, closeFn := openStore(t, dbPath)
	hash, err := auth.HashPassword("correct horse battery")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if _, err := st.CreateUser(context.Background(), "member@example.com", hash, "Member", "member"); err != nil {
		t.Fatalf("seed member: %v", err)
	}
	closeFn()

	_, _, err = provision(t, dbPath, "member@example.com", "Root", "correct horse battery\ncorrect horse battery\n")
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("existing-email error = %v, want already-exists refusal", err)
	}
}

func TestProvisionRejectsMismatchedAndShortPasswords(t *testing.T) {
	dbPath := tempDBPath(t)
	if _, _, err := provision(t, dbPath, "root@example.com", "Root", "correct horse battery\ndifferent password\n"); err == nil {
		t.Fatal("mismatched passwords accepted")
	}
	if _, _, err := provision(t, dbPath, "root@example.com", "Root", "short\nshort\n"); err == nil {
		t.Fatal("short password accepted")
	}
}

func TestProvisionValidatesArgs(t *testing.T) {
	dbPath := tempDBPath(t)
	if _, _, err := provision(t, dbPath, "", "Root", "correct horse battery\ncorrect horse battery\n"); err == nil {
		t.Fatal("missing email accepted")
	}
	if _, _, err := provision(t, dbPath, "not-an-email", "Root", "correct horse battery\ncorrect horse battery\n"); err == nil {
		t.Fatal("invalid email accepted")
	}
	if _, _, err := provision(t, dbPath, "root@example.com", "", "correct horse battery\ncorrect horse battery\n"); err == nil {
		t.Fatal("missing name accepted")
	}
}

func TestEnvOr(t *testing.T) {
	t.Setenv("PROVISION_TEST_KEY", "")
	if got := envOr("PROVISION_TEST_KEY", "fallback"); got != "fallback" {
		t.Errorf("envOr with empty env = %q, want fallback", got)
	}
	t.Setenv("PROVISION_TEST_KEY", "set")
	if got := envOr("PROVISION_TEST_KEY", "fallback"); got != "set" {
		t.Errorf("envOr with set env = %q, want set", got)
	}
}

func TestReadLineEOF(t *testing.T) {
	reader := bufio.NewReader(strings.NewReader(""))
	if _, err := readLine(reader); err == nil {
		t.Error("readLine on empty input should fail")
	}
	// A final line without a trailing newline is still a valid line.
	reader = bufio.NewReader(strings.NewReader("no-newline"))
	line, err := readLine(reader)
	if err != nil || line != "no-newline" {
		t.Errorf("readLine without trailing newline = %q, %v", line, err)
	}
}

func TestProvisionEmptyPasswordInput(t *testing.T) {
	dbPath := tempDBPath(t)
	if _, _, err := provision(t, dbPath, "root@example.com", "Root", ""); err == nil {
		t.Fatal("empty stdin accepted as a password")
	}
}

// TestProvisionedSuperuserCanSignIn is the regression test for the bootstrap
// deadlock: provisioning must leave the account in a state where sign-in is
// actually possible. Sign-in requires a verified mailbox or an operator
// attestation; on a fresh deployment neither the verification email nor any
// other operator exists, so provisioning itself must record the attestation.
func TestProvisionedSuperuserCanSignIn(t *testing.T) {
	dbPath := tempDBPath(t)
	if _, _, err := provision(t, dbPath, "root@example.com", "Root User", "correct horse battery\ncorrect horse battery\n"); err != nil {
		t.Fatalf("provision failed: %v", err)
	}

	st, closeFn := openStore(t, dbPath)
	defer closeFn()

	user, err := st.UserByEmail(context.Background(), "root@example.com")
	if err != nil {
		t.Fatalf("superuser not found: %v", err)
	}
	verified, err := st.IdentityVerifiedForSignIn(context.Background(), user)
	if err != nil {
		t.Fatalf("sign-in verification check: %v", err)
	}
	if !verified {
		t.Fatal("provisioned superuser cannot sign in — bootstrap deadlock regression")
	}
	// The attestation is the provisioning record itself, not mailbox proof:
	// email_verified_at must stay NULL until the mailbox is actually verified.
	if user.EmailVerifiedAt != nil {
		t.Fatal("provisioning must not mark the mailbox verified")
	}
}
