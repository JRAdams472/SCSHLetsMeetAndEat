// Command provision-superuser creates the first superuser account by writing
// directly to the target SQLite database. It is the ONLY way a superuser can
// come into existence: no HTTP endpoint can grant the role, and registration
// always creates members.
//
// Operational contract (see docs/operations.md):
//   - Run it locally on the deployment host, attached to the target
//     deployment's persistent database volume, while the public site is
//     closed (Caddy/frontend stopped or unreachable).
//   - Never copy a development database into production instead.
//   - Enter the password at the hidden interactive prompt. It is never
//     accepted as a flag or environment variable, so it cannot end up in
//     shell history, process listings, or .env files.
//   - The command is one-shot: it refuses to run when a superuser already
//     exists or the email address is already registered.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/term"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/auth"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/db"
	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/store"
)

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// run is the testable body of the command. stdin/stdout/stderr are injected
// so tests can drive the interactive prompt without a terminal.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("provision-superuser", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dbPath := fs.String("db", envOr("DATABASE_PATH", "./data/meetandeat.db"), "path to the target SQLite database")
	email := fs.String("email", "", "email address for the superuser account (required)")
	displayName := fs.String("name", "", "display name for the superuser account (required)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	emailAddr := strings.ToLower(strings.TrimSpace(*email))
	name := strings.TrimSpace(*displayName)
	if emailAddr == "" || !strings.Contains(emailAddr, "@") {
		return errors.New("-email is required and must be a valid email address")
	}
	if name == "" || len(name) > 120 {
		return errors.New("-name is required (up to 120 characters)")
	}

	if dir := filepath.Dir(*dbPath); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("creating database directory: %w", err)
		}
	}
	database, err := db.Open(*dbPath)
	if err != nil {
		return err
	}
	defer database.Close()
	if err := db.Migrate(database); err != nil {
		return fmt.Errorf("migrating database: %w", err)
	}

	st := store.New(database)
	ctx := context.Background()

	if count, err := st.CountActiveSuperusers(ctx); err != nil {
		return err
	} else if count > 0 {
		return errors.New("a superuser already exists — use the admin interface to manage roles instead")
	}
	if _, err := st.UserByEmail(ctx, emailAddr); err == nil {
		return errors.New("an account with this email already exists — sign in as a superuser and promote it through the admin interface instead")
	} else if !errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("checking existing account: %w", err)
	}

	password, err := readPasswordTwice(stdin, stdout)
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}

	user, err := st.CreateUser(ctx, emailAddr, hash, name, "superuser")
	if err != nil {
		return fmt.Errorf("creating superuser: %w", err)
	}
	// Provisioning is itself the identity verification: the operator runs
	// this command in person on the deployment host and chooses the email
	// address. Without this attestation the brand-new superuser could never
	// sign in — sign-in requires a verified mailbox or an attestation, the
	// verification email may not exist yet, and nobody else holds privileges
	// to attest. This is the bootstrap escape hatch, and it only exists
	// because the command is deliberately offline and one-shot.
	if err := st.CreateIdentityAttestation(ctx, store.IdentityAttestation{
		UserID:     user.ID,
		AttestedBy: user.ID,
		Method:     "in-person",
		Note:       "offline superuser provisioning on the deployment host",
	}); err != nil {
		return fmt.Errorf("recording provisioning attestation: %w", err)
	}
	_ = st.CreateRoleAuditEvent(ctx, store.RoleAuditEvent{
		ActorID:  user.ID,
		TargetID: user.ID,
		Action:   "provision",
		NewRole:  "superuser",
	})

	fmt.Fprintf(stdout, "\nSuperuser created for %s.\n", user.Email)
	fmt.Fprintln(stdout, "The account can sign in immediately: provisioning itself is the identity verification.")
	fmt.Fprintln(stdout, "Next steps before opening the site to the public:")
	fmt.Fprintln(stdout, "  1. Remove BOOTSTRAP_ADMIN_EMAIL from the deployment .env (it is no longer supported).")
	fmt.Fprintln(stdout, "  2. Sign in and use Members administration to appoint administrators.")
	fmt.Fprintln(stdout, "  3. Store the password in the club's credential safe — it is not recoverable from the database.")
	return nil
}

// readPasswordTwice prompts for the password twice with echo disabled when
// stdin is a terminal, or reads two plain lines when stdin is a pipe (used by
// tests and scripted first-boot automation on a trusted, offline machine).
func readPasswordTwice(stdin io.Reader, stdout io.Writer) (string, error) {
	if file, ok := stdin.(*os.File); ok && term.IsTerminal(int(file.Fd())) {
		fmt.Fprint(stdout, "Superuser password (hidden, at least 10 characters): ")
		first, err := term.ReadPassword(int(file.Fd()))
		if err != nil {
			return "", fmt.Errorf("reading password: %w", err)
		}
		fmt.Fprint(stdout, "\nRepeat the password: ")
		second, err := term.ReadPassword(int(file.Fd()))
		fmt.Fprintln(stdout)
		if err != nil {
			return "", fmt.Errorf("reading password confirmation: %w", err)
		}
		if string(first) != string(second) {
			return "", errors.New("the two passwords did not match")
		}
		return string(first), nil
	}

	fmt.Fprintln(stdout, "Reading the password from standard input (two lines: password, then repeat).")
	reader := bufio.NewReader(stdin)
	first, err := readLine(reader)
	if err != nil {
		return "", fmt.Errorf("reading password: %w", err)
	}
	second, err := readLine(reader)
	if err != nil {
		return "", fmt.Errorf("reading password confirmation: %w", err)
	}
	if first != second {
		return "", errors.New("the two passwords did not match")
	}
	return first, nil
}

func readLine(reader *bufio.Reader) (string, error) {
	line, err := reader.ReadString('\n')
	if err != nil && line == "" {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
