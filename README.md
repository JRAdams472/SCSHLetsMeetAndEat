# Lets Meet & Eat (MeetAndEat)

A community website for the **Sun City Shadow Hills** dining club. Residents can
discover upcoming dining gatherings, read event details, and sign up themselves
and their guests. Club administrators publish and manage events through a simple
admin interface — no technical knowledge required.

The site is built for a senior community: large readable text, strong contrast,
plain language, and predictable navigation are requirements, not decoration.
It is a responsive web application that works on phones as well as computers.

## Project status: Phase 3 — Public frontend experience

Phase 1 delivered the project skeleton: a Go backend, a Next.js frontend shell,
local email capture, and Docker Compose orchestration. Phase 2 added the backend
domain API: password-based accounts, server-side sessions, CSRF protection,
admin user management, event CRUD, scheduled publication, capacity-enforced
signups, sanitized Markdown rendering, CMS content storage, and reminder email
queueing. Phase 3 wires the public site to that API: the homepage banner,
next-event highlight, and calendar widgets render live events; the full
calendar page navigates month to month; event pages show rendered descriptions
and live availability; visitors can register, sign in, sign up for events with
a party of up to 4, and cancel reservations.

The senior-friendly admin interface is Phase 4. SMTP sending for queued
reminders is Phase 5.

## Technology stack

| Layer    | Technology                              |
| -------- | --------------------------------------- |
| Backend  | Go                                      |
| Frontend | Next.js + TypeScript                    |
| Database | SQLite (file-backed, in a Docker volume)|
| Email    | Mailpit (local capture — no real email) |
| Runtime  | Docker Compose                          |

Everything runs locally with free and open-source software. No paid services.

## Quickstart

Prerequisites: [Docker Desktop](https://www.docker.com/products/docker-desktop/)
running on your machine.

1. Copy the environment template and set a session secret:
   ```bash
   cp .env.example .env
   ```
   Open `.env` and replace `SESSION_SECRET` with any long random string.
   (On a machine with openssl: `openssl rand -base64 48`.) For first-time
   setup, optionally set `BOOTSTRAP_ADMIN_EMAIL` to the email address that
   should become the first administrator, then remove it after registering.

2. Build and start everything:
   ```bash
   docker compose up --build
   ```

3. Open the local URLs below. Stop everything with `Ctrl+C`, or
   `docker compose down` from another terminal.

## Local URLs

| Service         | URL                        |
| --------------- | -------------------------- |
| Frontend        | http://localhost:3000      |
| Backend health  | http://localhost:8080/healthz |
| Mailpit inbox   | http://localhost:8025      |

## Docker Compose commands

```bash
docker compose config          # validate compose file syntax
docker compose up --build      # build images and start all services
docker compose up -d --build   # same, but in the background
docker compose ps              # show service status/health
docker compose logs -f backend # follow backend logs
docker compose down            # stop and remove containers
docker compose down -v         # also delete the SQLite data volume (DATA LOSS)
```

A convenience wrapper is also provided: `scripts/verify.sh` (macOS/Linux/Git Bash)
or `scripts\verify.cmd` (Windows). These run quick local checks plus
`docker compose config` validation.

## Running tests

Backend (from the `backend/` directory):

```bash
gofmt -l .                  # formatting check (should print nothing)
go vet ./...                # static analysis
go test ./... -cover        # tests with coverage
```

Frontend (from the `frontend/` directory):

```bash
npm ci                      # install dependencies (first time)
npm run lint                # linting
npm run test:coverage      # tests with enforced coverage thresholds
npm run build               # production build
```

### Coverage requirements

- **Minimum coverage: 85%**
- **Target coverage: 90%**

Coverage enforcement is wired into CI. The backend job fails below 85%, and the
frontend Vitest configuration enforces 85% minimums for lines, statements,
functions, and branches. The project target is 90%; phase-1 verification results
are recorded in `docs/phase-1-proof.md`.

## Project structure

```
├── docker-compose.yml      # Orchestrates backend, frontend, Mailpit, SQLite volume
├── .env.example            # Environment variable template (copy to .env)
├── backend/                # Go backend service
├── frontend/               # Next.js + TypeScript frontend
├── scripts/                # Local verification helpers
├── docs/                   # Operations guide, megaplan, phase proof
├── .github/workflows/      # CI pipeline
├── PRODUCT.md              # Product definition
├── DESIGN.md               # Design definition
└── AGENTS.md               # Contribution/workflow rules
```

## Security notes

- **Never commit secrets.** `.env`, `.devin/*.local.json`, and credential files
  are excluded via `.gitignore`. `.env.example` contains placeholders only.
- `SESSION_SECRET` must be a long random string in any real deployment.
- Email in development is captured by Mailpit and **never leaves your machine**.
- The SQLite database lives in a named Docker volume (`meetandeat-sqlite-data`);
  it is not committed to git. See `docs/operations.md` for backup guidance.
- OWASP-oriented controls (rate limiting, input validation, safe HTML rendering)
  are requirements for later implementation phases.

## Project links

- Linear team/project: **MPE / MeetAndEat** — MVP parent ticket **MPE-327**
- Current phase: **MPE-329 — Phase 2 backend domain and API** (branch `MPE-329-phase-2-backend-api`)
- GitHub: this repository — use pull requests against `main`; never push
  implementation commits directly to `main`.

## Documentation

- `docs/api.md` — versioned backend API contract, auth, CSRF, events, signups, CMS content
- `docs/operations.md` — environment variables, ports, data volume, backups, security baseline
- `docs/megaplan.md` — full MVP plan
- `docs/phase-1-proof.md` — phase 1 verification evidence template
