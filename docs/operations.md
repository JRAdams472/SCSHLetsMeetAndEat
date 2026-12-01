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
| `RATE_LIMIT_GLOBAL_RPS` / `RATE_LIMIT_GLOBAL_BURST` | `20` / `40` | Per-client-IP token bucket applied to every request. |
| `RATE_LIMIT_AUTH_RPS` / `RATE_LIMIT_AUTH_BURST` | `0.1` / `5` | Strictest bucket, applied to `/api/v1/auth/*` to slow password guessing. One try per 10 seconds sustained. |
| `RATE_LIMIT_MUTATION_RPS` / `RATE_LIMIT_MUTATION_BURST` | `1` / `10` | Bucket for non-auth API mutations (event edits, signups, content). |
| `EMAIL_ENABLED`      | `true` (local)               | Master switch for reminder delivery. Set `false` when the host blocks outbound SMTP — the site works fully without it. |
| `SMTP_HOST`          | `mailpit`                    | SMTP server the backend sends mail through.                    |
| `SMTP_PORT`          | `1025`                       | SMTP port (`587` typical for real relays, `465` for implicit TLS). |
| `SMTP_TLS_MODE`      | `none` (local)               | `none` for Mailpit, `starttls` for port 587, `tls` for port 465. |
| `SMTP_USERNAME` / `SMTP_PASSWORD` | empty      | Optional SMTP auth for real relays.                            |
| `SMTP_FROM`          | `no-reply@meetandeat.local`  | Sender address for outgoing mail.                              |
| `EMAIL_WORKER_INTERVAL_SECONDS` | `60`          | How often the queue is polled.                                 |
| `TRUSTED_PROXIES`    | `172.16.0.0/12`              | Proxy IPs/CIDRs whose X-Forwarded-For is trusted for rate limiting. |
| `SITE_DOMAIN`        | _(production only)_          | Public domain Caddy serves and certificates are issued for.    |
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

## Encrypted backups

Backups are encrypted at rest with age in passphrase mode, keyed by
`SESSION_SECRET` — that variable's documented purpose. (Login sessions are
random server-side tokens stored hashed and need no signing key.) SQLite
itself is not encrypted; the backup file is the encrypted artifact, safe to
copy off-site. Without `SESSION_SECRET` it is unrecoverable noise.

Create a backup against the live container — SQLite's online snapshot means
no downtime:

```bash
docker compose exec backend backup
```

Backups land in `backups/` inside the data volume as
`backup-<timestamp>.tar.gz.age`, each containing the database snapshot and
all uploaded images. Retention is enforced automatically: only the newest
7 backups are kept (a week of daily runs). Schedule daily with host cron:

```
0 3 * * * cd /opt/meetandeat && docker compose exec -T backend backup
```

Copy the encrypted files off-site with whatever you already trust (rsync,
object storage) — they are ciphertext.

### Restore testing and disaster recovery

Always test restores in an isolated environment, never over the live volume:

```bash
# inside a throwaway container or local checkout with SESSION_SECRET set
restore -backup backup-20240101-030000.tar.gz.age -dest /tmp/restore-test
```

The restore produces `meetandeat.db` and `uploads/` in the destination.
Point a test compose stack at the restored directory and confirm sign-in,
events, and images before trusting the backup. After a suspected compromise,
rotate `SESSION_SECRET`, force sign-out-everywhere for privileged accounts,
and reset admin passwords — a restored backup contains the old password
hashes and is only as safe as the passphrase protecting it.

## Privacy and data retention

- **Account deletion:** members can delete their own account at
  Account security → Delete your account (password required). Administrators
  can delete member accounts from the Members list; only a superuser can
  delete an administrator. Deletion cancels the member's upcoming signups so
  the spots free up, removes their sessions, passkeys, and personal details,
  and leaves past-event signups only as anonymous counts.
- **Reminder emails:** purged 90 days after sending by the hourly janitor.
- **Session IP/browser records:** deleted with the session itself — at
  expiry, sign-out, or the hourly expired-session sweep.
- **Audit records** of role changes, account deletions, and password-reset
  issuance are kept indefinitely: they are the security log and contain no
  content data. The superuser reviews them in the admin area under
  **Accountability log** (also at `GET /api/v1/admin/audit`). Records are
  written *before* the action they describe, so an unaudited privileged
  action can never happen silently — if the audit write fails, the action
  fails too.

## Scaling constraint: one replica only

The deployment is deliberately a **single container replica**. Several
controls live in process memory — the per-IP rate limiter buckets and
authentication counters — and reminder scheduling assumes one email worker.
Running more than one replica behind a load balancer would silently weaken
rate limits (each replica would enforce its own budget) and duplicate
reminder emails. The site is small enough that this is the correct trade-off;
if growth ever demands horizontal scaling, the rate limiter and email worker
must first move to shared state.

## Host perimeter

- The production overlay publishes only Caddy on 80/443; backend and
  frontend ports are container-internal. Confirm with
  `docker compose -f docker-compose.yml -f docker-compose.prod.yml config`.
- Firewall: allow inbound 80/443 only (plus your SSH port, ideally
  key-only). Everything outbound is fine to allow apart from SMTP if email
  is disabled.
- Patch cadence: apply OS security updates weekly; rebuild application
  images when Dependabot opens dependency PRs — CI runs govulncheck and
  npm audit on every change and fails on known-vulnerable dependencies.
- Secret rotation: rotate `SESSION_SECRET` and SMTP credentials after any
  suspected compromise or operator change. Rotating `SESSION_SECRET` makes
  older backups undecryptable — keep the previous passphrase archived
  offline until those backups age out.

## Superuser provisioning and administrator appointments

There is no web path to any privileged role. Registration always creates an
ordinary member, and the application **refuses to start** if the retired
`BOOTSTRAP_ADMIN_EMAIL` variable is still present in the environment.

## Account verification and password recovery

**Email verification.** New members receive a verification email when email
delivery is enabled; sign-in is blocked until the address is verified. When
email is disabled, verification happens in person instead: an administrator
or the superuser opens Members in the admin area and uses **Confirm identity**
on the member's row after verifying them face to face. This never marks the
mailbox itself as verified — it records that the person is who they say they
are, which is what sign-in requires when email cannot.

**Password reset.** With email enabled, members use "Forgot your password?"
on the sign-in page; the link works once and expires after one hour, and a
successful reset signs out every device. When email is disabled — or the
member simply cannot find the email — use operator-assisted recovery:

1. Meet the member in person (or verify them another way you trust) and
   press **Confirm identity** on their row. This is required: the site will
   not issue a reset link for a member whose identity has never been
   confirmed, and the button stays disabled until you do.
2. Press **Reset link** on their row.
3. Copy the one-time link shown and hand it to the member directly — read it
   out, write it down for them, or type it into their device together.
4. The link works exactly once within 24 hours. Never send it through a
   channel someone else might read.

Every reset link issued is recorded in the audit log with the operator and
the member. Reset links only exist for ordinary members: an administrator or
superuser who loses access recovers through the offline path below, never
through a link another person can see.

**Passkeys for administrators.** Admin and superuser accounts must set up a
passkey (fingerprint, face, or device PIN) before the admin area opens, and
verify it once per sign-in. They manage passkeys at **Account security**
(`/account/security`). A privileged account cannot delete its last passkey.

Adding a passkey beyond the first requires verifying one of the existing
passkeys first. This is what stops someone who merely knows the password
from adding their own device. If every passkey device is lost, the recovery
path is: an administrator or the superuser confirms the member's identity in
person (**Confirm identity**), after which the member can enroll a
replacement within 30 days.

### Roles

| Role | What they can do |
| ---- | ---------------- |
| `member` | Sign in, browse and sign up for events. |
| `admin` | Everything a member can do, plus manage events, pages, and members (enable/disable ordinary members). |
| `superuser` | Everything an admin can do, plus appoint and remove administrators. The only role that can disable an administrator account. |

### Provisioning the first superuser (one-time, offline)

Run this while the public site is closed — during initial deployment, before
opening registration. The command writes directly to the target deployment's
database volume; never copy a development database into production instead.

```bash
# Build the provisioner (on the deployment host or in the backend image context)
cd backend && go build -o provision-superuser ./cmd/provision-superuser

# Run it against the deployment's persistent database file.
# The password is entered at a hidden prompt — never as a flag or in the
# environment, so it cannot end up in shell history or .env files.
./provision-superuser   -db /path/to/sqlite-volume/meetandeat.db   -email you@example.org   -name "Your Name"
```

Inside Docker, run it in a temporary container attached to the data volume
while the backend is stopped:

```bash
docker compose stop backend frontend caddy 2>/dev/null
docker run --rm -it   -v scshletsmeetandeat_sqlite-data:/data   --entrypoint provision-superuser   meetandeat-backend   -db /data/meetandeat.db -email you@example.org -name "Your Name"
```

The command is one-shot: it refuses to run when a superuser already exists or
the email address is already registered. Afterwards:

1. Sign in as the superuser and appoint administrators from **Members**
   administration. Each appointment requires recording how the member's
   identity was verified out of band (in person, phone, or video call).
2. Store the superuser password in the club's credential safe. It is not
   recoverable from the database — only replaceable by direct database
   surgery while the site is offline.

### Rules enforced by the application

- Only the superuser can promote a member to administrator or demote one,
  and every change is written to an append-only audit log with the
  attestation method. Role changes require the superuser's second factor
  just like every other privileged operation.
- Promoting or demoting immediately revokes all of the affected account's
  sessions on every device.
- The last active superuser can never be demoted or disabled — the site can
  never be left without a way to appoint administrators.
- Ordinary admins cannot disable or re-enable administrator accounts.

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


## Email reminders (Phase 5)

Signed-up members receive two reminders per event: one three days before and
one on the morning of the event. Reminders are queued in the database when a
member signs up (and reconciled when they cancel), then delivered by a
background worker that polls the queue once a minute.

**Email is opt-in and degrades gracefully.** Many VPS providers block outbound
SMTP ports (25/587/465) by default — often you must open a support ticket to
unblock them. If the host cannot send mail:

```
EMAIL_ENABLED=false
```

The site then works fully without reminders: signups, capacity, and every
other feature are unaffected. The admin dashboard shows the email state either
way — on or off, how many reminders are waiting, sent, or failed — so nothing
fails silently. If reminders are queued while email is off, they are still
delivered when email is later turned on (unless their time has long passed;
workers only send jobs as they come due).

For production with a real relay, configure for example:

```
EMAIL_ENABLED=true
SMTP_HOST=smtp-relay.example.com
SMTP_PORT=587
SMTP_TLS_MODE=starttls
SMTP_USERNAME=your-username
SMTP_PASSWORD=your-password
SMTP_FROM=club@your-domain.org
```

Use `SMTP_TLS_MODE=tls` with port 465 for implicit-TLS providers. Locally,
Mailpit captures everything at http://localhost:8025 — no real mail is sent.

**Retry behavior.** A failed delivery is retried on later passes; after 3
attempts the job is marked failed with the error visible in the database and
counted on the dashboard. Repeated failures almost always mean the host blocks
outbound SMTP or the relay credentials are wrong.

## Production deployment with Caddy (Phase 5)

`docker-compose.prod.yml` overlays the development stack with a Caddy reverse
proxy that provides automatic HTTPS (Let's Encrypt certificates are provisioned
and renewed by Caddy itself — no certbot, no cron):

```
docker compose -f docker-compose.yml -f docker-compose.prod.yml up -d
```

Required `.env` additions for production:

- `SITE_DOMAIN` — the public domain, e.g. `meetandeat.example.org`. DNS must
  point at the host before certificates can be issued.
- `SESSION_SECRET` — a long random string (required everywhere).
- Working SMTP settings, or `EMAIL_ENABLED=false`.

The production overlay removes the public backend/frontend port mappings and
Mailpit: the only public entrypoint is Caddy on ports 80/443.

## Edge protection and client identity (security phase 3)

The production Caddy is a custom build (`deploy/Dockerfile.caddy`) adding the
`caddy-ratelimit` module, pinned to an exact commit. At the edge it enforces:

- **Body size**: requests over 10 MB are rejected with 413 before the
  application ever reads them.
- **Rate limits**: a generous per-visitor zone (300 requests/minute) plus a
  strict zone for authentication POSTs (12/minute), keyed on the real visitor
  address, so floods are absorbed before they reach the application.

Client-IP identity is canonical end to end. Caddy **overwrites** `X-Real-IP`
with the address it observes on every request — a visitor cannot inject or
influence it. The Next.js proxy and server-side rendering forward only that
header's value to the backend as `X-Forwarded-For` and never copy
visitor-supplied forwarding headers. The backend walks the chain
right-to-left skipping trusted proxy entries, so injected entries to the left
are never reached. Directly exposing the frontend or backend ports to the
internet in production is **unsupported**: it bypasses the edge entirely and
lets visitors supply their own rate-limit identity.

Application-layer abuse controls in the backend itself:

- **Bounded rate-limit buckets**: per-IP limiter memory is capped and idle
  entries are swept, so spraying distinct source addresses cannot exhaust
  memory.
- **Per-account login throttling**: after 5 failed password attempts against
  one address within 10 minutes, attempts are spaced at least 30 seconds
  apart — distributed guessing is bounded even when no single IP trips a
  limit. A correct sign-in clears the slate; it is a slowdown, never a
  lockout.
- **Bounded bcrypt concurrency**: at most 4 simultaneous password hash/verify
  operations; login attempts beyond that fail fast with 503 instead of
  queueing CPU work.
- **Session hygiene**: at most 10 concurrent sessions per account (oldest are
  evicted, never the newest), members can review and revoke their sessions at
  `/account/security`, "sign out all other devices" is one click, and expired
  sessions are swept hourly.

## Verification commands

Backend:

```
cd backend
go test ./... -cover
go vet ./...
```

Frontend:

```
cd frontend
npm test
npm run lint
npm run build
```

Full stack: `docker compose up -d --build` then browse http://localhost:13000
(or whichever `FRONTEND_PORT` is configured).
