# MeetAndEat account and data security megaplan

Status: planned, not implemented. Parent Linear issue: MPE-334. This follows
the MVP phases in `docs/megaplan.md`; the Phase 5 security baseline is not a
public-launch security sign-off. No resident registration should be opened
until the release gates below are verified against the target deployment.

## Why this work is needed

The current app hashes passwords with bcrypt, stores only hashes of random
session tokens, checks disabled users and admin access in the Go API, requires
CSRF tokens for authenticated mutations, sanitizes Markdown, and provides a
Caddy HTTPS production overlay. The review found these remaining risks:

| Risk | Current behavior | Planned gate |
| --- | --- | --- |
| Admin takeover during setup | Anyone registering `BOOTSTRAP_ADMIN_EMAIL` receives `admin` without proving mailbox ownership | 1 |
| Excess privilege | No separate owner role; no controlled admin promotion path | 1 |
| Account ownership/recovery | No email verification or password reset; admin password alone controls the site | 2 |
| Credential stuffing and memory exhaustion | Per-IP-only auth limits; visitor buckets are never evicted | 3 |
| Private data exposure | SQLite and documented backups are unencrypted; frontend HTML lacks CSP | 4 |
| Deployment footguns | Development Compose exposes API/Mailpit; production depends on correct environment selection | 4 |
| Release confidence | No complete production-like security acceptance exercise | 5 |

No evidence of a password leak was found. Password hashes are not encryption:
offline guessing remains possible if the database or a backup is stolen.

## Roles and superuser contract

| Role | Capabilities |
| --- | --- |
| `member` | Browse, manage own account and event signups |
| `admin` | Manage events, site content, rosters, and enable/disable members; cannot grant or remove any role, provision superusers, or disable a superuser |
| `superuser` | All admin capabilities plus grant/revoke `admin` for existing verified accounts; can disable admins but cannot demote/disable the last active superuser |

- Public registration **always** assigns `member`, regardless of email or
  deployment configuration. Neither a web request nor a configured email
  address can grant `admin` or `superuser`.
- A Go offline one-shot command provisions the initial superuser by writing
  directly to the target SQLite volume. Run it locally on the deployment host
  while Caddy, the frontend, and public API are stopped or inaccessible.
  Enter the password through an interactive prompt or protected stdin, never
  via CLI argument, `.env`, log, or shell history. Hash it with the same
  password policy as registration. The command must fail safely if a
  superuser exists or the volume/database path is wrong; no automatic
  superuser is created by server startup.
- **"Local deployment" means local-only access to the target persistent
  database** (for example, a one-shot container attached to the production
  volume), not provisioning a separate development database and assuming
  that account will appear on the VPS. Do not copy a development database
  containing test users into production.
- Remove `BOOTSTRAP_ADMIN_EMAIL` from the registration code, config, Compose
  files, environment examples, and deployment instructions. Delete any
  existing setting from the deployment's private `.env` before opening
  public ports; restart and verify registration of that address still creates
  a member. Documentation alone is not the protection: the web bootstrap
  path must cease to exist and production should reject a leftover bootstrap
  setting at startup.
- Role changes require fresh server-side `superuser` authorization and CSRF,
  an existing account whose owner has been verified, and explicit confirmation in a
  senior-friendly UI. No arbitrary `role` field is accepted on public or
  member-update endpoints. Record actor, target, old/new role, and time in
  an append-only audit trail without credentials or session tokens. Revoke
  the target's sessions after a privilege change; audit the event even if a
  session revocation fails, and fail closed on authorization errors.
- During Phase 1 (before email verification ships), an account may be eligible
  for promotion only after an operator verifies its owner out of band and
  records that attestation in the audit trail. Do not set `email_verified_at`
  for an operator attestation: it is not proof of mailbox ownership. Phase 2
  replaces this temporary eligibility path with verified identity and MFA.
- Revalidate authorization on every request (already done for admins).
  Existing admin records remain admins after migration; explicitly review
  them before launch and do not silently promote anyone to superuser.
  Superuser recovery is an offline, documented, dual-operator procedure
  that verifies identity and makes a backup before any change. No browser
  endpoint grants or restores the superuser role.

## Phases and acceptance criteria

Each phase has its own MPE subticket, ticket-prefixed branch, user-reviewed PR,
proof, and explicit merge approval. No implementation changes are part of this
planning document.

### Phase 1 - Privilege separation and offline bootstrap (MPE-335; release blocker)

- Migrate the user-role constraint for `superuser` without losing users or
  signups. Remove web email-based bootstrap entirely.
- Implement the offline provisioner, server-side role authorization and
  admin promotion/demotion endpoint, audit trail, and superuser-only user
  management UI. Gate promotion on a recorded offline identity attestation
  until Phase 2's email verification is available. Admins retain their
  existing CMS permissions.
- Enforce last-active-superuser protection under concurrent changes, prevent
  self-demotion/disable through the web, and revoke sessions on role change.
- Document first install, existing-install migration, offboarding, and
  recovery. Prove against a fresh target-style volume before public exposure.

Acceptance: public registration of the former bootstrap email yields
`member`; an admin cannot promote themselves or another user by calling the
API directly; a superuser can promote and demote a member only after an
operator-recorded identity attestation; old
sessions lose their previous privileges; zero or multiple bootstrap attempts
cannot silently create a superuser; existing data and admin access survive
migration. Exercise both desktop and phone admin UI.

### Phase 2 - Account ownership, recovery, and elevated sign-in (MPE-336)

- Implement short-lived, single-use email verification and password reset
  tokens stored hashed, with generic responses that do not disclose whether
  an account exists. Reset revokes all sessions; test replay, expiry, and
  concurrent redemption. Verify an address before allowing promotion.
- Require phishing-resistant MFA (passkeys/WebAuthn, using maintained free
  libraries) for `superuser` and `admin`; use step-up verification for role
  changes and sensitive recovery. Provide secure, rate-limited, audited
  recovery with offline operator assistance; never silently bypass MFA.
- Email reminders are optional, so account access must **not** depend on
  working SMTP. When `EMAIL_ENABLED=false`, keep email-based reset unavailable
  and provide a documented, identity-checked offline recovery flow; decide
  whether new member registration is invite-only or verified by an operator.
  Never label an unverified address as verified. Optional member MFA can
  come later if usability testing supports it.

Acceptance: unverified members cannot become admins; unverified/reset tokens
do not grant access; failed SMTP never blocks existing sign-in; admin login
and role changes require MFA; recovery works with SMTP on and off without
exposing account existence or putting secrets in logs.

### Phase 3 - Abuse controls and session hygiene (MPE-337)

- Bound and expire in-memory rate-limit buckets; add per-account throttling
  and monitoring alongside per-IP limits, with fair treatment of shared
  household IPs. Define trusted proxy hops precisely and test forged
  `X-Forwarded-For` values through Caddy and Next.js, including direct
  frontend access.
- Consider shorter idle/absolute lifetimes for privileged sessions,
  reauthentication for sensitive actions, session inventory/revocation,
  expired-session cleanup, and alerting on repeated failures without
  logging credentials. Check logout and password-change invalidation.

Acceptance: changing source IPs or account names cannot bypass practical
throttles indefinitely or grow memory without bound; spoofed headers cannot
select an arbitrary rate-limit key; privileged sessions expire/revoke as
specified. Exercise failure and concurrency cases, not only happy paths.

### Phase 4 - Data, browser, and production perimeter (MPE-338)

- Add a tested CSP to **Next.js HTML**, initially report-only, then enforce
  after reviewing violations. Keep `no-store` on authenticated/API pages;
  review upload handling, image metadata, dependency advisories, and
  frontend/proxy response headers.
- Provide encrypted, access-controlled, retention-limited SQLite backups
  including uploads; test restore and credential/session invalidation after
  a suspected compromise. Protect the VPS data volume and restrict
  administrative host access. Do not claim SQLite itself is encrypted.
- Make the production launcher fail closed when TLS/domain/env is wrong,
  secure cookies are disabled, a bootstrap setting remains, or dev-only
  Mailpit/API ports are published. Prefer loopback-only development ports.
  Document firewall rules, patch cadence, secret rotation, and what the
  currently unused `SESSION_SECRET` does (or remove it).

Acceptance: a production-like Compose config exposes only Caddy's public
80/443 endpoints, serves HTTPS with secure cookies and a measured CSP, and
refuses unsafe startup; a backup is encrypted at rest and successfully
restored to an isolated test environment without publishing resident data.

### Phase 5 - Security verification and launch sign-off (MPE-339)

- Threat-model registration, recovery, superuser provisioning, privilege
  changes, stolen backups, proxy spoofing, XSS, CSRF, and SMTP-off behavior.
- Add automated negative tests at API and UI boundaries, dependency and
  secret scans, a production-like Docker smoke run, and real Playwright
  proof for changed screens (desktop and phone). Go and frontend coverage
  must remain at least 85% with 90% target; report security-critical path
  coverage explicitly.
- Recheck source and deployment config after implementation, log remaining
  risks and owners, update README/operations/wiki if present, and obtain
  explicit human approval before each PR merge and before public launch.

Acceptance: no open critical/high account-takeover paths; owner signs off on
the pre-public checklist below. Tests/CI alone do not constitute a security
penetration test or prove the live VPS configuration.

## Pre-public deployment checklist (all items required)

- [ ] Phase 1-5 PRs are merged only after explicit user approval.
- [ ] Target production SQLite volume exists, with no copied test users.
- [ ] Offline provisioner creates exactly one initial superuser against that
      volume while the public site is closed; operator verifies sign-in.
- [ ] Superuser promotes a separate verified account to admin; ordinary
      admins cannot grant roles.
- [ ] Web/bootstrap admin registration path is removed in code; private
      `.env` has no `BOOTSTRAP_ADMIN_EMAIL`; production refuses a leftover
      variable; registering that address cannot grant privilege.
- [ ] Superuser/admin MFA is enabled and recovery has been rehearsed.
- [ ] HTTPS, cookie flags, CSP, proxy identity, rate limits, and public ports
      are checked on the actual deployment, not just local Compose.
- [ ] Encrypted backup and isolated restore succeed; operators know how to
      revoke sessions after an incident.
- [ ] SMTP-on and SMTP-off account flows pass; disabled reminders do not
      strand residents during sign-in or recovery.

## Tracking

Parent: MPE-334 in the MeetAndEat Linear project. This plan was attached
before creating phase subtickets MPE-335 through MPE-339. The existing MVP
plan (MPE-327) remains historical; this plan is a separate post-MVP release
gate.
