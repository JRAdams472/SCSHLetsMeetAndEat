# Phase 2 proof — backend domain and API (MPE-329)

Date: 2026-11-29
Branch: `MPE-329-phase-2-backend-api`

## Scope delivered

- **Auth** (`backend/internal/auth`): bcrypt password hashing, secure random
  session tokens (SHA-256 hashed at rest), CSRF tokens, session expiry.
- **Markdown** (`backend/internal/markdown`): goldmark rendering + bluemonday
  UGC sanitization; links get `rel="nofollow noopener"` and external links open
  in a new tab.
- **Reminders** (`backend/internal/reminder`): three-day and morning-of
  reminder scheduling with senior-friendly message generation.
- **Store** (`backend/internal/store`): users, sessions, events, signups,
  content, email jobs over SQLite; migration `0002_phase2.sql`.
- **API** (`backend/internal/api`): versioned `/api/v1` surface —
  auth (register/login/logout/me), public events + content, signups with
  capacity enforcement, admin event/user/content/email-job management.
- Configurable rate limits (`RATE_LIMIT_*` env vars) — strict auth defaults,
  tunable for operations and verification.
- `BOOTSTRAP_ADMIN_EMAIL` first-admin bootstrap; docs updated
  (`docs/api.md`, `docs/operations.md`, `README.md`, `.env.example`).

## Verification results

### Backend

- `gofmt`: clean
- `go vet ./...`: pass
- `go build ./...`: pass
- `go test ./... -count=1`: all packages pass
- **Total coverage: 95.1%** (minimum 85%, target 90% — exceeded)

| Package | Coverage |
| --- | --- |
| cmd/server | 92.6% |
| internal/api | 93.1% |
| internal/auth | 89.5% |
| internal/config | 100% |
| internal/db | 84.6% |
| internal/health | 100% |
| internal/markdown | 87.5% |
| internal/middleware | 100% |
| internal/reminder | 100% |
| internal/server | 95.5% |
| internal/store | 96.7% |

### Frontend (unchanged this phase, re-verified)

- lint: pass; 8 test files / 50 tests pass
- coverage: 100% statements/functions/lines, 97.72% branches
- production build: pass

### Docker Compose end-to-end smoke (live container, real SQLite volume)

All containers healthy (backend :18080, frontend :13000, Mailpit :18025).
33/33 checks passed against the running backend:

```
PASS - bootstrap admin registration | status=201 role=admin
PASS - public events list reachable | status=200
PASS - admin create event | status=201
PASS - markdown rendered to html | <h2>Welcome</h2><p>Bring <strong>friends</strong>.</p>
PASS - xss script stripped from html
PASS - admin create future-scheduled event | status=201
PASS - published event visible publicly | ids=[1]
PASS - future-scheduled event hidden publicly | ids=[1]
PASS - future event page not public (404/403) | status=404
PASS - member registration | status=201 role=member
PASS - member signup party of 2 | status=201
PASS - duplicate signup rejected | status=409
PASS - party size >4 rejected | status=400
PASS - over-capacity signup rejected | status=409 err=event_full
PASS - signup filling last seat | status=201
PASS - full event rejects signup | status=409 err=event_full
PASS - public event shows signup count 3/3 | count=3 remaining=0
PASS - member cancels signup | status=200
PASS - spots freed after cancel | count=1 remaining=2
PASS - pending reminder jobs exist | pending=2
PASS - reminder subjects reference event | Reminder: Smoke Test Potluck is coming up in 3 days; Today: Smoke Test Potluck
PASS - admin lists event signups | status=200 count=2
PASS - admin upsert content | status=200
PASS - content markdown rendered | <h1>Hello</h1><p><a href="https://example.com" rel="nofollo...
PASS - content xss stripped
PASS - mutation without CSRF rejected | status=403
PASS - anonymous admin access -> 401 | status=401
PASS - member admin access -> 403 | status=403
PASS - admin disables user | status=200
PASS - disabled user session blocked | status=401
PASS - disabled user login blocked | status=403
PASS - logout | status=200
PASS - me after logout -> 401 | status=401

SMOKE RESULT: 33/33 passed
```

## Notable issues found and fixed during verification

1. **Stale local dev volume**: the pre-existing Phase 1 SQLite volume had been
   created before `email_verified_at` was added to the `0001` migration, so
   user scans failed with a 500. This is a local dev artifact only — the
   released `0001` schema (from merged Phase 1) already includes the column,
   and a fresh database migrates cleanly. Verified against a fresh database
   file. Also fixed `docker-compose.yml` so `DATABASE_PATH` is actually
   configurable via env (it was previously hardcoded despite being documented).
2. **Rate limits too strict for automated verification**: auth endpoints were
   hardcoded at 0.1 rps/IP. Made all three buckets configurable via
   `RATE_LIMIT_*` env vars with the secure values as defaults; documented in
   `.env.example` and `docs/operations.md`.

## Out of scope (later phases)

- SMTP sending / background email worker — Phase 5 (jobs are queued and
  inspectable via the admin API now).
- Caddy TLS front proxy — Phase 5 (recorded in megaplan).
- Frontend UI for these endpoints — Phases 3–4.
