# Operations Guide

Operational reference for running MeetAndEat locally and deploying it on a VPS.
The application uses free and open-source infrastructure. A production SMTP
relay is optional; the site can run with reminders disabled.

## Architecture

Local development uses Docker Compose with three services:

```text
browser -> frontend:13000 -> backend:8080
                         -> Mailpit for captured email
```

Production uses a separate VPS-wide public Caddy plus this application's
internal Caddy upstream:

```text
internet
  -> VPS-wide public Caddy (public 80/443, TLS, virtual hosts)
  -> meetandeat-caddy:80 on the private meetandeat-edge network
  -> meetandeat-frontend:3000
  -> meetandeat-backend:8080
```

MeetAndEat's internal Caddy is deliberately **not** the public edge. It does
not publish host ports and does not terminate public TLS. It exists to keep
application-specific request-size limits, rate limits, security headers, and
client-IP forwarding packaged with the application.

The outer VPS-wide Caddy is managed outside this repository. Its standard
`reverse_proxy` behavior strips spoofed `X-Forwarded-*` input and appends the
visitor address it observes. The internal Caddy trusts private edge-network peers only because the
dedicated network is restricted to the outer Caddy and this internal upstream.
It derives Caddy's canonical client IP and forwards it downstream as
`X-Real-IP`.

## Environment variables

All variables are documented in `.env.example`. Copy it to `.env` and never
commit `.env`.

| Variable | Default/example | Purpose |
| -------- | --------------- | ------- |
| `ENVIRONMENT` | `development` | Runtime mode: `development` or `production`. |
| `BACKEND_PORT` | `18080` | Local host port for the backend container. Not published in production. |
| `FRONTEND_PORT` | `13000` | Local host port for the frontend. Not published in production. |
| `MAILPIT_UI_PORT` | `8025` | Local Mailpit web inbox port. |
| `MAILPIT_SMTP_PORT` | `1025` | Local Mailpit SMTP port. |
| `DATABASE_PATH` | `/data/meetandeat.db` | SQLite file path inside the backend container. |
| `UPLOADS_DIR` | `/data/uploads` default | Uploaded-image directory inside the data volume. |
| `SESSION_SECRET` | placeholder | Backup encryption passphrase. Required; production rejects values under 32 characters. |
| `RATE_LIMIT_GLOBAL_RPS` / `RATE_LIMIT_GLOBAL_BURST` | `20` / `40` | Backend per-client-IP token bucket for every request. |
| `RATE_LIMIT_AUTH_RPS` / `RATE_LIMIT_AUTH_BURST` | `0.1` / `5` | Strict backend bucket for credential-bearing auth endpoints. |
| `RATE_LIMIT_MUTATION_RPS` / `RATE_LIMIT_MUTATION_BURST` | `1` / `10` | Backend bucket for non-auth API mutations. |
| `EMAIL_ENABLED` | `true` locally | Master switch for verification/recovery/reminder delivery. Set `false` when SMTP is unavailable. |
| `PUBLIC_URL` | `http://localhost:13000` | Public site origin used in email links. Production requires HTTPS and must match `SITE_DOMAIN`. |
| `SITE_DOMAIN` | empty locally | Public virtual host, for example `meetandeat.example.org`. Required in production. |
| `SMTP_HOST` | `mailpit` locally | SMTP server. Required in production when `EMAIL_ENABLED=true`. |
| `SMTP_PORT` | `1025` locally | SMTP port (`587` for submission, `465` for implicit TLS). |
| `SMTP_TLS_MODE` | `none` locally | `none`, `starttls`, or `tls`. |
| `SMTP_USERNAME` / `SMTP_PASSWORD` | empty | Optional SMTP relay credentials. |
| `SMTP_FROM` | `no-reply@meetandeat.local` | Sender address. Required in production when email is enabled. |
| `EMAIL_WORKER_INTERVAL_SECONDS` | `60` | Email queue polling interval. |
| `TRUSTED_PROXIES` | `172.16.0.0/12` | Proxy IPs/CIDRs whose forwarded client identity is trusted. Required and validated in production. |

Production startup fails closed when required configuration is missing or
contradictory: short `SESSION_SECRET`, insecure/local `PUBLIC_URL`, mismatched
`SITE_DOMAIN`, missing/invalid trusted proxies, leftover
`BOOTSTRAP_ADMIN_EMAIL`, or incomplete SMTP settings while email is enabled.

## Local development

```bash
cp .env.example .env
# edit SESSION_SECRET
docker compose up --build
```

Local URLs:

| Service | URL |
| ------- | --- |
| Frontend | http://localhost:13000 |
| Backend health | http://localhost:18080/healthz |
| Mailpit inbox | http://localhost:8025 |

Mailpit captures all local outgoing email. Nothing leaves the machine.

Useful commands:

```bash
docker compose config
docker compose up -d --build
docker compose ps
docker compose logs -f backend
docker compose down
docker compose down -v   # deletes the SQLite data volume — DATA LOSS
```

## Data volume and SQLite

SQLite data lives in the named Docker volume `meetandeat-sqlite-data`, mounted
at `/data` inside the backend container. Uploads live beside the database in
`/data/uploads` unless `UPLOADS_DIR` is set otherwise.

- The volume survives `docker compose down` and container rebuilds.
- `docker compose down -v` deletes the volume and all data.
- Database files are gitignored and must never be committed.
- The deployment is single-replica; do not copy a development database into
  production.
- Uploaded images are copied into every backup, so image growth increases both
  volume usage and backup size. The current product decision is
  operator-monitored growth: no total upload quota or automatic
  retention/pruning policy, so operators must monitor volume and backup disk
  use and revisit quotas if growth becomes a problem.

## Production container hardening and capacity

The production overlay bounds every long-running container so one leaking or
busy service is killed/restarted instead of starving sibling applications on a
small shared VPS:

| Service | Memory limit | CPU limit |
| ------- | ------------ | --------- |
| `backend` | 128M | 1.0 |
| `frontend` | 256M | 1.5 |
| `caddy` | 64M | 0.5 |

The same overlay also gives each service a read-only root filesystem, drops
all Linux capabilities, sets `no-new-privileges`, and uses tmpfs only for the
scratch paths each runtime needs. The internal Caddy receives back only
`NET_BIND_SERVICE` so it can bind container port 80. Container logs use bounded
JSON files: 10 MB per file, three files per service.

These are steady-state serving limits. Do not raise them merely to run backups:
age passphrase encryption uses scrypt and needs a short-lived higher memory
allowance. Use the separately bounded one-off backup/restore containers below.

## Encrypted backups

Backups are encrypted at rest with age in passphrase mode, keyed by
`SESSION_SECRET`. SQLite itself is not encrypted; the backup file is the
encrypted artifact and is safe to copy off-site. Without `SESSION_SECRET`, the
backup is unrecoverable noise.

Create a backup against the live database with a separately bounded one-off
container. Do not use `docker compose exec backend backup`: the serving
container's 128 MB cap is below the memory age/scrypt encryption requires.

```bash
docker run --rm \
  --memory 384m --cpus 1.0 \
  --network none \
  --read-only \
  --cap-drop ALL \
  --security-opt no-new-privileges:true \
  --tmpfs /tmp \
  -v meetandeat-sqlite-data:/data \
  --env-file .env \
  --entrypoint backup \
  meetandeat-backend:local
```

The live server can keep running; the backup uses SQLite's online snapshot
support. If this job is ever killed at the higher allowance on a much larger
future dataset, raise the one-off job's `--memory` value rather than weakening
the always-on serving limit.

Backups are written inside the data volume under `backups/` as
`backup-<timestamp>.tar.gz.age`. Each archive contains a consistent SQLite
online snapshot plus uploaded images. Seven backups are retained, suitable for
a week of daily runs.

Example host cron entry:

```cron
0 3 * * * cd /opt/meetandeat && docker run --rm --memory 384m --cpus 1.0 --network none --read-only --cap-drop ALL --security-opt no-new-privileges:true --tmpfs /tmp -v meetandeat-sqlite-data:/data --env-file .env --entrypoint backup meetandeat-backend:local
```

The cron line alone does **not** provide off-site protection. Copy the encrypted
`backup-*.tar.gz.age` files to separate storage and protect the copy's access
credentials. Test restoration before launch and after any operational change.

Always test restores in an isolated environment, never over the live volume.
This one-off command decrypts into a tmpfs filesystem that disappears when the
container exits, proving that the archive and passphrase are usable without
creating a persistent copy:

```bash
docker run --rm \
  --memory 384m --cpus 1.0 \
  --network none \
  --read-only \
  --cap-drop ALL \
  --security-opt no-new-privileges:true \
  --tmpfs /tmp \
  -v meetandeat-sqlite-data:/data:ro \
  --env-file .env \
  --entrypoint sh \
  meetandeat-backend:local \
  -c 'restore -backup "$1" -dest /tmp/restore-test && test -s /tmp/restore-test/meetandeat.db && test -d /tmp/restore-test/uploads' \
  sh /data/backups/<backup-file>
```

The restore produces `meetandeat.db` and `uploads/` in the destination. For a
full rehearsal, restore into a disposable named volume, point an isolated test
stack at it, and confirm sign-in, events, images, and admin access before
trusting the backup. After a suspected compromise, revoke sessions and rotate
passwords/secrets; a restored backup contains older credentials.

## Retention and privacy

- Sent reminder-email records are purged 90 days after sending.
- Session IP/browser records disappear when sessions expire, are revoked, or
  are swept.
- Audit records for role changes, account deletions, passkey changes, and
  reset-link issuance are kept indefinitely as the security accountability log.
  They are visible only to the superuser in the admin area.
- Audit rows are written before the privileged action they describe. If the
  audit write fails, the action fails instead of proceeding unaudited.

## Scaling constraint: one replica only

The deployment is deliberately a single container replica. Several controls
live in process memory — rate-limit buckets, authentication counters, passkey
ceremony state — and reminder scheduling assumes one email worker. Running more
than one replica behind a load balancer would weaken throttling and duplicate
reminders. Horizontal scaling requires moving that state to shared storage
first.

## Production deployment

### 1. Prepare the VPS

- Point DNS for the chosen domain at the VPS.
- Firewall inbound access to ports 80 and 443 only, plus SSH (prefer key-only).
  Do not publish backend, frontend, database, or internal Caddy ports.
- Apply OS security updates weekly.
- Create the dedicated edge network once:

```bash
docker network create meetandeat-edge
```

### 2. Configure the outer VPS-wide Caddy

The outer Caddy is outside this repository. It terminates public TLS and routes
the MeetAndEat virtual host to `meetandeat-caddy:80` through `meetandeat-edge`.

Start with `deploy/outer-caddy.example.conf`:

```caddy
meetandeat.example.org {
	reverse_proxy meetandeat-caddy:80
}
```

Requirements for the outer proxy:

1. Its container must join the external `meetandeat-edge` network. Sibling
   application containers must not join this network; use separate dedicated
   edge networks for other applications.
2. It must use Caddy's normal `reverse_proxy` behavior rather than copying
   visitor-supplied forwarding headers.
3. It should pass the original `Host` header, which standard Caddy
   `reverse_proxy` behavior does.
4. It should route only the chosen public hostname to this application.

### 3. Configure production `.env`

Minimum email-disabled example:

```bash
ENVIRONMENT=production
SITE_DOMAIN=meetandeat.example.org
PUBLIC_URL=https://meetandeat.example.org
SESSION_SECRET=replace-with-a-long-random-string-at-least-32-characters
EMAIL_ENABLED=false
TRUSTED_PROXIES=172.16.0.0/12
```

If email is enabled, also configure valid SMTP settings:

```bash
EMAIL_ENABLED=true
SMTP_HOST=smtp-relay.example.com
SMTP_PORT=587
SMTP_TLS_MODE=starttls
SMTP_USERNAME=your-username
SMTP_PASSWORD=your-password
SMTP_FROM=club@your-domain.org
```

Use `SMTP_TLS_MODE=tls` with port 465 for implicit-TLS providers. Many VPS
providers block outbound SMTP by default; if yours does, either use a relay
that works or set `EMAIL_ENABLED=false`. The site remains functional without
reminders, and the admin dashboard shows the email state.

### 4. Build and start

From the repository checkout on the VPS:

```bash
docker compose -f docker-compose.yml -f docker-compose.prod.yml config --quiet
docker compose -f docker-compose.yml -f docker-compose.prod.yml up -d --build
docker compose -f docker-compose.yml -f docker-compose.prod.yml ps
```

Expected production exposure:

- Outer VPS-wide Caddy publishes public 80/443.
- MeetAndEat backend publishes no host port.
- MeetAndEat frontend publishes no host port.
- MeetAndEat internal Caddy publishes no host port and listens only on the
  private edge/application networks.
- Mailpit is not part of the production stack.

### 5. Validate the internal Caddy configuration

CI builds and validates it. On the VPS, after editing `deploy/Caddyfile`, run:

```bash
docker run --rm \
  -v "$PWD/deploy/Caddyfile:/etc/caddy/Caddyfile:ro" \
  meetandeat-caddy:local \
  caddy validate --config /etc/caddy/Caddyfile
```

Then recreate or reload the service through Compose.

### 6. Verify the real deployment before opening registration

Check at minimum:

- HTTPS certificate and redirect behavior on the real domain.
- Response headers include CSP, `X-Frame-Options: DENY`, `nosniff`, and HSTS.
- `docker compose ... ps` shows healthy services.
- No backend/frontend/internal-Caddy host ports are published.
- Sign-in, registration, verification, reset, event signup, cancellation, and
  admin workflows work through the public domain.
- Rate limiting keys on distinct visitor IPs rather than one shared proxy IP.
- SMTP-on or SMTP-off flows match the configured decision.

## Superuser provisioning and administrator appointments

There is no web path to any privileged role. Registration always creates an
ordinary member, and the application refuses to start if the retired
`BOOTSTRAP_ADMIN_EMAIL` variable is present.

### Roles

| Role | What they can do |
| ---- | ---------------- |
| `member` | Sign in, browse events, sign up for events, manage their own account. |
| `admin` | Everything a member can do, plus manage events, pages, images, and ordinary members. |
| `superuser` | Everything an admin can do, plus appoint/remove administrators, act on privileged accounts, and review the accountability log. |

### Provision the first superuser

Run this while the public site is closed during initial deployment. The command
writes directly to the production volume; never copy a development database into
production.

```bash
docker compose -f docker-compose.yml -f docker-compose.prod.yml stop backend frontend caddy 2>/dev/null
docker run --rm -it \
  -v meetandeat-sqlite-data:/data \
  --entrypoint provision-superuser \
  meetandeat-backend:local \
  -db /data/meetandeat.db -email you@example.org -name "Your Name"
```

The password is entered at a hidden prompt. The provisioner is one-shot: it
refuses to run when a superuser already exists or the email address is already
registered. Afterwards:

1. Start the stack again.
2. Sign in as the superuser.
3. Enroll the superuser passkey before using the admin area.
4. Register or identify the separate administrator account.
5. Verify that person's identity out of band and promote them in Members
   administration. Promotion requires recording how identity was verified.
6. Store the superuser password in the club's credential safe.

### Role rules enforced by the application

- Only the superuser can promote or demote administrators.
- The web never grants the superuser role.
- Privileged role changes require a passkey-verified session.
- Promoting or demoting revokes all existing sessions for the affected account.
- The last active superuser cannot be demoted, disabled, or deleted.
- Ordinary admins cannot disable or re-enable administrator accounts.

## Account verification and password recovery

**Email verification.** When email is enabled, new members receive a
verification email and cannot sign in until the address is verified.

**Email-disabled verification.** When email is disabled, an administrator or
superuser verifies the member out of band and uses **Confirm identity** in
Members administration. This records identity attestation; it does not falsely
mark the mailbox itself as verified.

**Password reset with email.** Members use "Forgot your password?". Links are
single-use, expire after one hour, and sign out every device after use.

**Password reset without email.** Use operator-assisted recovery:

1. Verify the member's identity in person or another trusted way.
2. Press **Confirm identity** on their row.
3. Press **Reset link** on their row.
4. Give the one-time link directly to the member. Never send it through a
   channel another person might read.

Operator reset links are audited, work once, expire after 24 hours, and are
never available for administrator or superuser accounts.

**Passkeys.** Admin and superuser accounts must enroll and verify a passkey
before using privileged areas. Members may use passkeys optionally. Adding a
passkey beyond the first requires an existing-passkey verification or a recent
operator identity attestation.

## Email reminders

Signed-up members receive two reminders per event: one three days before and
one on the morning of the event, using America/Los_Angeles time. Reminders are
queued in the database and delivered by a background worker once a minute.

Failed deliveries retry; after three attempts the job is marked failed and the
failure count is visible on the admin dashboard. If email is disabled, queued
reminders remain visible and later eligible jobs can be delivered if email is
enabled again.

## Security baseline

- `.env`, credentials, databases, and local runtime state are gitignored.
- Production startup validates fail-closed configuration.
- No public privileged bootstrap path exists.
- SQL access is parameterized.
- Passwords use bcrypt; breached/common passwords are rejected.
- Sessions are random server-side tokens stored hashed, expire, are capped per
  account, and can be reviewed/revoked by the member.
- Cookies are HttpOnly, SameSite, and Secure in production.
- Authenticated mutations require session CSRF tokens; unauthenticated auth
  forms require pre-session double-submit tokens.
- State-changing API requests require JSON content type and same-origin
  browser metadata where present.
- Disabled-user restrictions are enforced on every authenticated request.
- Role checks are server-side; privileged endpoints require passkey-verified
  sessions.
- Markdown is rendered to sanitized HTML; external Markdown images are removed.
- Uploaded images are type-sniffed, size-limited, randomly named, and served
  with restrictive headers.
- Rate limiting exists at the internal Caddy and backend layers, with bounded
  memory and bounded concurrent bcrypt work.
- Personal-data API responses are marked no-store through the frontend proxy.
- CI runs dependency vulnerability checks, tests, lint, build, Compose
  validation, and internal Caddy validation.

## Pre-launch checklist

Complete these on the real VPS before opening registration:

- [ ] DNS points to the VPS and the outer Caddy serves the correct hostname.
- [ ] Outer Caddy uses normal non-spoofable reverse-proxy forwarding and routes only the intended host.
- [ ] Production `.env` has a strong unique `SESSION_SECRET` and no
      `BOOTSTRAP_ADMIN_EMAIL`.
- [ ] `SITE_DOMAIN` exactly matches the `PUBLIC_URL` host.
- [ ] Email decision is explicit: working SMTP or `EMAIL_ENABLED=false`.
- [ ] Production Compose starts healthy with only the outer public Caddy
      exposed on 80/443.
- [ ] HTTPS, HSTS, CSP, frame denial, secure cookies, and no-store private
      responses are verified through the public domain.
- [ ] First superuser is provisioned offline against the production volume.
- [ ] Superuser passkey is enrolled; a separate verified admin is appointed.
- [ ] Admin recovery and member recovery have been rehearsed.
- [ ] Registration, verification, sign-in, reset, signup, cancellation, and
      admin event management are tested through the public domain.
- [ ] Encrypted backup creation succeeds, isolated restore succeeds, encrypted
      backups are copied off-site, and the backup schedule is installed.
- [ ] Incident operators know how to revoke sessions and rotate secrets.
- [ ] Final owner sign-off is recorded before public registration opens.

## Verification commands

Backend:

```bash
cd backend
gofmt -l .
go vet ./...
go test ./... -cover
```

Frontend:

```bash
cd frontend
npm run lint
npm run test:coverage
npm run build
```

Compose and Caddy:

```bash
docker compose config --quiet
SITE_DOMAIN=example.org docker compose -f docker-compose.yml -f docker-compose.prod.yml config --quiet
docker compose -f docker-compose.yml -f docker-compose.prod.yml build caddy
docker run --rm -v "$PWD/deploy/Caddyfile:/etc/caddy/Caddyfile:ro" meetandeat-caddy:local caddy validate --config /etc/caddy/Caddyfile
```
