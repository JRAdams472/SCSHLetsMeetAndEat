# Operations Guide

Operational reference for running MeetAndEat locally. Everything is free and
open-source; there are no paid services or external dependencies beyond Docker.

## Environment variables

All variables are documented in `.env.example`. Copy it to `.env` (never commit
`.env`) and adjust as needed.

| Variable             | Default (example)            | Purpose                                                        |
| -------------------- | ---------------------------- | -------------------------------------------------------------- |
| `ENVIRONMENT`        | `development`                | Runtime mode (`development` / `production`).                   |
| `BACKEND_PORT`       | `8080`                       | Host port that maps to the backend container's port 8080.      |
| `FRONTEND_PORT`      | `3000`                       | Host port for the Next.js frontend.                            |
| `MAILPIT_UI_PORT`    | `8025`                       | Host port for the Mailpit web inbox.                           |
| `MAILPIT_SMTP_PORT`  | `1025`                       | Host port for Mailpit's SMTP listener (manual testing only).   |
| `DATABASE_PATH`      | `/data/meetandeat.db`        | SQLite file path **inside** the backend container.             |
| `SESSION_SECRET`     | _(placeholder — must set)_   | Reserved for signing login sessions. Must be a long random string; production startup rejects missing values under 32 characters.     |
| `BOOTSTRAP_ADMIN_EMAIL` | empty | Initial setup only: registration with this exact email receives the admin role. Remove after creating the admin. |
| `RATE_LIMIT_GLOBAL_RPS` / `RATE_LIMIT_GLOBAL_BURST` | `20` / `40` | Per-client-IP token bucket applied to every request. |
| `RATE_LIMIT_AUTH_RPS` / `RATE_LIMIT_AUTH_BURST` | `0.1` / `5` | Strictest bucket, applied to `/api/v1/auth/*` to slow password guessing. One try per 10 seconds sustained. |
| `RATE_LIMIT_MUTATION_RPS` / `RATE_LIMIT_MUTATION_BURST` | `1` / `10` | Bucket for non-auth API mutations (event edits, signups, content). |
| `SMTP_HOST`          | `mailpit`                    | SMTP server the backend sends mail through.                    |
| `SMTP_PORT`          | `1025`                       | SMTP port.                                                     |
| `SMTP_FROM`          | `no-reply@meetandeat.local`  | Sender address for outgoing mail.                              |
| `NEXT_PUBLIC_API_URL`| `http://localhost:8080`      | Browser-facing backend URL, used by the frontend in later phases. |

Compose-required variables: `SESSION_SECRET` is **required** — compose will fail
with a clear error if it is missing. Everything else has a safe default.

Inside the frontend container, `API_INTERNAL_URL=http://backend:8080` is set
automatically by compose for server-side container-to-container calls in later
phases; it is not user-configurable.

## Ports

| Host port | Service          | Notes                                        |
| --------- | ---------------- | -------------------------------------------- |
| 3000      | Frontend         | Next.js web UI.                              |
| 8080      | Backend          | Go API; health at `GET /healthz`.             |
| 8025      | Mailpit web UI   | Inspect captured email here.                 |
| 1025      | Mailpit SMTP     | Mostly internal; exposed for manual testing. |

## Mailpit (local email)

[Mailpit](https://mailpit.axllent.com/) captures all outgoing email so nothing
is ever really sent in development. Open http://localhost:8025 to read mail the
backend sends (signup confirmations, reminders in later phases). No
authentication is needed locally. The API endpoint
`http://localhost:8025/api/v1/info` backs the container healthcheck.

## Data volume and SQLite

SQLite data lives in the named Docker volume `meetandeat-sqlite-data`, mounted
at `/data` inside the backend container. The database file is
`/data/meetandeat.db` (i.e. `DATABASE_PATH`).

- The volume survives `docker compose down` and container rebuilds.
- `docker compose down -v` **deletes the volume and all data** — avoid unless a
  reset is intended.
- `*.db` files are gitignored; no database file should ever be committed.

### Backup note

Because the database is a single file, backup is a file copy — but never copy
the file while it is being written. Safe options:

```bash
# Option 1: stop the backend, then copy out of the volume
docker compose stop backend
docker run --rm -v meetandeat-sqlite-data:/data -v "$PWD/backups:/backup" \
  alpine cp /data/meetandeat.db "/backup/meetandeat-$(date +%Y%m%d-%H%M%S).db"
docker compose start backend
```

```bash
# Option 2 (preferred once implemented): use SQLite's online backup
# or `.backup` command via the sqlite3 CLI inside the backend container.
```

Restore is the reverse: stop the backend, copy the backup file into the volume
as `meetandeat.db`, restart.

## Security baseline

- **Secrets**: `.env`, `.devin/*.local.json`, and credential files are
  gitignored. `.env.example` ships placeholders only. CI requires no secrets.
- **SESSION_SECRET**: long random string per environment; never shared or
  committed. Production startup rejects missing values under 32 characters.
  Rotate if ever exposed.
- **Email**: in development all mail is captured locally by Mailpit; nothing
  leaves the machine. A real SMTP provider is a later deployment decision.
- **Database**: file-backed SQLite inside a container volume, not network
  exposed. No database port is published.
- **Application controls** include security headers, a conservative in-memory
  per-IP rate limiter, stricter per-IP buckets for authentication and API
  mutations, bcrypt password hashing, server-side expiring sessions, HttpOnly
  SameSite cookies, per-session CSRF tokens, disabled-user checks on every
  authenticated request, role checks server-side, parameterized SQL, input
  validation, and sanitized Markdown rendering. SMTP sending/background email
  delivery remains Phase 5 work.
- **Dependencies**: backend and frontend images should run as non-root users
  and be rebuilt regularly to pick up base-image security fixes.

## Verification (phase 1 acceptance)

This section is the small verification addendum for phase 1. Full proof results
belong in `docs/phase-1-proof.md` (populated when verification actually runs —
no fabricated results).

Acceptance criteria for phase 1:

1. `docker compose config` validates cleanly. _(Validated during scaffold; see
   phase-1-proof.md.)_
2. `docker compose up --build` starts all services (backend, frontend, mailpit)
   once `backend/Dockerfile` and `frontend/Dockerfile` exist.
3. `curl http://localhost:8080/healthz` succeeds.
4. `http://localhost:3000` renders a styled shell page.
5. No secrets are committed to git.

Quick local check: `scripts/verify.sh` (Git Bash/macOS/Linux) or
`scripts\verify.cmd` (Windows).
