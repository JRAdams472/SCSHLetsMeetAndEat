# Lets Meet & Eat (MeetAndEat)

A community website for the **Sun City Shadow Hills** dining club. Residents can
discover upcoming dining gatherings, read event details, and sign up themselves
and their guests. Club administrators publish and manage events through a simple
admin interface — no technical knowledge required.

The site is built for a senior community: large readable text, strong contrast,
plain language, and predictable navigation are requirements, not decoration.
It is a responsive web application that works on phones as well as computers.

## Project status: launch preparation

MVP implementation is complete and merged. The public site, member accounts,
event signup/cancellation, senior-friendly admin CMS, scheduled publication,
capacity enforcement, optional email reminders, privileged-account controls,
passkeys, audit logging, encrypted backups, and production reverse proxy are
implemented.

The MVP parent ticket **MPE-327** remains open because source-code completion
is not the same as public launch. The remaining gate is the real VPS launch
checklist: production DNS/configuration, offline superuser provisioning,
administrator passkey setup, backup/restore rehearsal, SMTP-on or SMTP-off
verification, and final owner sign-off on the live deployment.

## What is implemented

### Public and member experience

- Homepage upcoming-events banner, highlighted next event, and calendar widget
- Full calendar page and individual event pages
- Scheduled future publication for events
- Member registration, email verification, sign-in, password reset, and
  operator-assisted recovery when email is disabled
- Event signup and cancellation with party size capped at 4
- Accurate capacity, signup counts, and availability
- Pacific-time event cutoff and reminder behavior
- Phone-responsive public and account screens

### Administration

- Senior-friendly event and content management
- Markdown editing with sanitized HTML rendering
- Site-hosted image uploads; external tracking images are rejected
- Member enable/disable, identity attestation, assisted reset links, and
  account deletion handling
- Superuser-only administrator appointment/removal and accountability log
- Email reminder queue visibility and failure counts

### Security and operations

- Server-side sessions, HttpOnly SameSite cookies, CSRF protection, and
  pre-session form tokens
- Passkeys required for administrators and superusers; optional for members
- Role authorization enforced server-side; no web bootstrap path to privilege
- Rate limiting, bounded login work, body-size limits, and trusted proxy IP
  resolution
- Encrypted SQLite/upload backups with restore tooling
- Internal Caddy upstream with request limits, rate limits, security headers,
  and canonical client-IP forwarding behind the public VPS-wide Caddy

## Technology stack

| Layer            | Technology                               |
| ---------------- | ---------------------------------------- |
| Backend          | Go                                       |
| Frontend         | Next.js + TypeScript                     |
| Database         | SQLite in a named Docker volume          |
| Public edge      | Separate VPS-wide Caddy with automatic HTTPS |
| Development mail | Mailpit local capture — no real email    |
| Runtime          | Docker Compose                           |

The application itself uses free and open-source software. A production SMTP
relay is optional and is an operational choice; the site can run with
`EMAIL_ENABLED=false`.

## Quickstart

Prerequisites: [Docker Desktop](https://www.docker.com/products/docker-desktop/)
running on your machine.

1. Copy the environment template and set a session secret:
   ```bash
   cp .env.example .env
   ```
   Open `.env` and replace `SESSION_SECRET` with any long random string.
   (On a machine with openssl: `openssl rand -base64 48`.)

2. Build and start everything:
   ```bash
   docker compose up --build
   ```

3. Open the local URLs below. Stop everything with `Ctrl+C`, or
   `docker compose down` from another terminal.

## Local URLs

| Service         | URL                           |
| --------------- | ----------------------------- |
| Frontend        | http://localhost:13000        |
| Backend health  | http://localhost:18080/healthz |
| Mailpit inbox   | http://localhost:8025         |

## Production deployment summary

The production overlay runs this repository's Caddy as a secondary internal
upstream behind the separate VPS-wide public Caddy:

```text
internet -> VPS-wide public Caddy -> meetandeat-caddy:80 -> frontend -> backend
```

The outer Caddy owns public ports 80/443, TLS certificates, and virtual-host
routing. MeetAndEat publishes no public application ports. Its production
containers run with bounded memory/CPU, read-only root filesystems, dropped
capabilities, and bounded logs so one service cannot starve sibling
applications on a small shared VPS. Use `deploy/outer-caddy.example.conf` as
the starting point for the outer Caddy's virtual-host block.

One-time VPS network setup:

```bash
docker network create meetandeat-edge
```

Required production `.env` decisions are documented in `docs/operations.md`.
At minimum set `SITE_DOMAIN`, `PUBLIC_URL=https://<same-domain>`,
`SESSION_SECRET`, and either complete SMTP settings or `EMAIL_ENABLED=false`.
Then deploy:

```bash
docker compose -f docker-compose.yml -f docker-compose.prod.yml up -d --build
```

Do not expose the backend, frontend, or internal Caddy ports publicly in
production. The only public entrypoint should be the separate VPS-wide Caddy
on ports 80/443. Read the full operations
guide before opening registration; it includes superuser provisioning,
backup/restore, firewall, email, and launch-checklist instructions.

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

- **Minimum coverage: 80%**
- **Target coverage: 90%**

CI enforces the backend floor and validates dependency vulnerability scans,
tests, lint, production build, Compose configuration, and the internal Caddy
configuration. The frontend Vitest configuration currently enforces an 85%
minimum for lines, statements, functions, and branches. Coverage is a floor,
not proof of security; launch proof is recorded separately.

## Project structure

```
├── docker-compose.yml       # Development stack: backend, frontend, Mailpit
├── docker-compose.prod.yml  # Production overlay: internal upstream behind outer Caddy
├── deploy/                  # Internal Caddy build/config plus outer-Caddy example
├── .env.example             # Environment variable template (copy to .env)
├── backend/                 # Go backend service and operational commands
├── frontend/                # Next.js + TypeScript frontend
├── scripts/                 # Local verification helpers
├── docs/                    # Operations guide, plans, proof, screenshots
├── .github/workflows/       # CI pipeline
├── PRODUCT.md               # Product definition
├── DESIGN.md                # Design definition
└── AGENTS.md                # Contribution/workflow rules
```

## Security notes

- **Never commit secrets.** `.env`, `.devin/*.local.json`, and credential files
  are excluded via `.gitignore`. `.env.example` contains placeholders only.
- `SESSION_SECRET` must be a long random string in every deployment. It is the
  backup encryption passphrase; production startup rejects missing/short values.
- Email in development is captured by Mailpit and **never leaves your machine**.
- The SQLite database and uploads live in the named Docker volume
  (`meetandeat-sqlite-data`); they are not committed to git.
- Application security controls are implemented, but the live VPS TLS,
  firewall, volume permissions, backup storage, and operator procedures must
  still be verified before public launch.

## Project links

- Linear team/project: **MPE / MeetAndEat** — MVP parent ticket **MPE-327**
- GitHub: this repository — use pull requests against `main`; never push
  implementation commits directly to `main`.

## Documentation

- `docs/api.md` — versioned backend API contract
- `docs/operations.md` — environment, production deployment, backups, recovery,
  security baseline, and launch operations
- `docs/megaplan.md` — original MVP phase plan
- `docs/security-megaplan.md` — security release-gate plan and pre-public checklist
- `docs/phase-1-proof.md` through `docs/phase-5-proof.md` — MVP phase evidence
- `docs/security-p1-proof.md` through `docs/security-p5-proof.md` — security-phase evidence
- `docs/launch-readiness-proof.md` — final post-remediation launch-review evidence
