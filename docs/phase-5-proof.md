# Phase 5 proof — email reminders, hardening, and release preparation

Ticket: MPE-332. Branch: `MPE-332-phase-5-hardening-release`.

## What was delivered

### Email reminders with a disable flag (the key user requirement)

- **Background worker** (`backend/internal/emailworker`) polls the email job
  queue every minute and delivers due reminders over SMTP
  (`backend/internal/mailer`, standard library only — no dependencies).
- **`EMAIL_ENABLED` master switch.** Many VPS providers block outbound SMTP
  ports; when email is off the site works fully — signups, capacity, every
  feature — and no worker starts. Verified live:
  - `EMAIL_ENABLED=true`: log line `email reminders enabled`, worker running.
  - `EMAIL_ENABLED=false docker compose up -d backend`: log line
    `email reminders disabled`, no worker, site unaffected.
- **Admin dashboard visibility.** A new "Email reminders" card shows the state
  in plain language: on/off, waiting/sent/failed counts, recovery steps when
  off, and a warning when deliveries are failing — nothing fails silently.
  Backed by a new `GET /api/v1/admin/email-status` endpoint.
- **Retry semantics.** Failed deliveries retry on later passes; after 3
  attempts the job is marked failed with the error recorded
  (`FailEmailJobAttempt` is one atomic SQL update).

### End-to-end delivery proof (live Docker stack)

1. Inserted a due reminder job into the database.
2. Worker log within one minute:
   `INFO reminder email sent job=5 to=member@example.com subject="Reminder: Holiday Potluck Dinner is in three days"`
3. Database: job 5 `status=sent`, `sent_at` set.
4. Mailpit inbox (http://localhost:18025) shows the delivered message —
   screenshot `docs/screenshots/phase5-mailpit-inbox.png`.
5. Dashboard card verified in both states — "turned on, Waiting: 4 · Sent: 1"
   and "turned off — members are not receiving reminder emails…" with the
   queued-count note. Screenshot `docs/screenshots/phase5-admin-email-status.png`.

### Trusted-proxy / XFF rate-limit hardening (forwarded from Phase 3)

- The frontend dev proxy and production Caddy forward the real client IP in
  `X-Forwarded-For`. Before this phase every visitor shared the proxy's
  rate-limit bucket.
- New `TRUSTED_PROXIES` config (exact IPs or CIDR ranges, default
  `172.16.0.0/12` for Docker networks). `ResolveClientIP` middleware rewrites
  the client identity **only** when the direct peer is trusted — direct
  internet clients cannot spoof their rate-limit identity.
- Unit tests cover exact-IP and CIDR matching, XFF spoofing from untrusted
  peers, malformed XFF, and the middleware rewrite.

### Caddy production front service

- `docker-compose.prod.yml` overlay + `deploy/Caddyfile`: automatic HTTPS via
  Let's Encrypt (no certbot/cron), HSTS at the edge, backend/frontend ports no
  longer published publicly, Mailpit removed. Deploy with:
  `docker compose -f docker-compose.yml -f docker-compose.prod.yml up -d`
- `SITE_DOMAIN` is a required variable — the overlay refuses to boot without it.
- CI now validates both the base compose file and the production overlay.

### Documentation

- `docs/operations.md`: email reminder operations (including exactly how to
  run with email disabled), production Caddy deployment, verification commands.
- `.env.example`: every new variable documented with the port-25-blocked
  guidance inline.

## Verification

- Backend: all tests pass; gofmt clean; vet clean. **Total coverage 89.5%**
  (minimum 85%); new packages: emailworker 91.3%, middleware 97.3%,
  mailer 76.7% (uncovered portions are implicit-TLS dial paths).
- Frontend: **153/153 tests pass**, coverage **94.15% statements**; lint clean.
- Docker production images build and boot; full stack healthy.
- Live browser verification of the dashboard in both email states.
- Compose config validation passes for base and production overlay.

## Remaining known limits

- Multi-instance deployments would need a shared rate-limit backing store
  (documented since Phase 1); single-instance is the deployment target.
- Mailer's implicit-TLS (`tls` mode) dial path is unit-tested only for its
  error case; the starttls path is covered against a plain server, and the
  full plain path is covered end-to-end against a fake SMTP server.
