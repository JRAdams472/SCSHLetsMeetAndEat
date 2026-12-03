# Launch-readiness proof: post-remediation review

Date: 2026-12-03  
Branch: `MPE-327-launch-readiness-secondary-caddy`  
Base reviewed: `main` at `c88a0dd`, after remediation PRs MPE-366 through MPE-369

## Verdict

The current source tree is ready for a controlled production deployment
rehearsal on the real VPS. It is **not yet approved for public resident
registration**. The remaining blockers are deployment-time proof: real DNS and
outer-Caddy configuration, production-volume creation, offline superuser
provisioning, passkey enrollment and recovery rehearsal, backup/restore
rehearsal, SMTP-on versus SMTP-off acceptance, and owner sign-off on the live
service.

This review found no new critical or high-confidence account-takeover path in
the post-remediation code paths reviewed. It is not a penetration test and does
not prove the live VPS configuration.

## Scope reviewed

- Post-remediation privilege, bootstrap, passkey, attestation, recovery, audit,
  timezone, reminder, and operations changes from MPE-366 through MPE-369.
- Regression tests added in `remediation_p1_test.go` through
  `remediation_p4_test.go`, store/middleware/emailworker tests, and frontend
  remediation tests.
- The new secondary-internal-Caddy deployment shape requested for a VPS that
  already has a separate public reverse proxy.
- Production startup validation, Compose exposure, trusted client-IP handling,
  security headers, body-size enforcement, secrets hygiene, and documentation.
- The user-facing header brand refinement, with desktop and phone browser proof.

## Post-remediation security regression review

| Area | Current evidence | Result |
| ---- | ---------------- | ------ |
| Web privilege bootstrap removed | Registration creates ordinary members; production refuses leftover `BOOTSTRAP_ADMIN_EMAIL`; offline one-shot provisioner tests exist | Pass |
| Role authorization | Shared server-side capability checks; superuser-only role management; passkey-verified sessions required for privileged endpoints; remediation P1 tests pass | Pass |
| Last-superuser and privileged-account protections | Store/API regression tests and role constraints remain in force | Pass |
| Account verification and reset | Email-delivered reset can verify mailbox ownership; operator-handed reset does not falsely mark email verified; uniform pre-session responses and CSRF tests pass | Pass |
| Passkeys | Privileged accounts require passkey-verified sessions; enrollment gates and attestation recovery tests pass; real ceremonies remain manually verified | Pass with documented residual coverage limitation |
| Audit accountability | Audit-first privileged mutations, persisted deletion/reset/passkey events, superuser-only audit endpoint, and remediation P4 tests pass | Pass |
| Open redirect F1 | Shared redirect validator regression tests remain in frontend/backend test suite | Pass |
| Shared render bucket F2 | Server-side API client forwards canonical client IP and fails visibly on throttle/unavailability; regression evidence remains | Pass |
| Oversized bodies F3 | Frontend caps API bodies; internal Caddy rejects an 11.25 MB request with 413 in the production-like smoke run | Pass |
| Spoofed forwarding identity F4 | Backend walks trusted proxy chains right-to-left; internal Caddy uses trusted-proxy `{client_ip}` rather than trusting visitor headers; runtime log showed `client_ip: 203.0.113.10` from the forwarded test chain | Pass locally; must be rechecked through the real outer Caddy |
| Login CSRF F5 | Pre-session tokens, JSON content-type enforcement, and negative-boundary tests remain | Pass |
| Enumeration/timing F6 | Uniform-response regression tests remain | Pass |
| bcrypt/resource exhaustion F7 | Bounded auth work plus backend and internal-edge rate limits remain | Pass |
| Password policy F8 | Breached/common-password tests remain | Pass |
| Proxy header loss F9 | Frontend response allowlist and no-store personal-data tests pass; smoke response retained CSP/security headers | Pass |
| Clickjacking F10 | Frontend CSP includes `frame-ancestors 'none'`; internal Caddy smoke response includes `X-Frame-Options: DENY` | Pass |
| Role-check consistency F11 | Shared Go/TypeScript role capability checks remain | Pass |
| Privacy/retention/deletion F12 | Account deletion, retention purge, and privacy regression tests remain | Pass |
| Markdown tracking F13 | External images are rejected; site-hosted uploads remain the supported path | Pass |
| Supply chain F14 | Pinned images/actions remain; local `govulncheck` and high-severity `npm audit` both report zero vulnerabilities | Pass locally; CI must confirm on the PR |
| Session sprawl F15 | Session inventory, expiry, revocation, and sign-out-everywhere regression tests remain | Pass |
| Pacific-time reminders/cutoffs | MPE-368 store/API/worker/frontend timezone tests pass in the full suites | Pass |
| Production configuration | Startup rejects short secrets, insecure/local/mismatched public origins, missing/invalid trusted proxies, incomplete SMTP settings, and retired bootstrap configuration | Pass |

No F1-F15 finding is accepted-unfixed.

## Secondary internal-Caddy review

The production architecture is now:

```text
internet
  -> separate VPS-wide public Caddy (public 80/443 and TLS)
  -> meetandeat-caddy:80 on dedicated external network meetandeat-edge
  -> meetandeat-frontend:3000
  -> meetandeat-backend:8080
```

Important properties verified locally:

- `docker compose -f docker-compose.yml -f docker-compose.prod.yml config --quiet` passes.
- The production stack builds and starts healthy with `ENVIRONMENT=production`,
  a strong test secret, `EMAIL_ENABLED=false`, `SITE_DOMAIN=meetandeat.example.org`,
  and matching HTTPS `PUBLIC_URL`.
- Backend, frontend, and internal Caddy all have empty host-port bindings (`{}`).
- Internal Caddy joins only the Compose default network and dedicated external
  `meetandeat-edge` network.
- Documentation instructs that only the outer public Caddy and
  `meetandeat-caddy` join `meetandeat-edge`; sibling applications must use
  separate edge networks. This preserves a small trust boundary on a multi-app VPS.
- Internal Caddy validation reports `Valid configuration` after `caddy fmt`.
- A production-like request through the internal edge returned HTTP 200 with:
  - `Strict-Transport-Security: max-age=31536000; includeSubDomains`
  - `X-Frame-Options: DENY`
  - `X-Content-Type-Options: nosniff`
  - enforced CSP including `frame-ancestors 'none'`
- With `X-Forwarded-For: 203.0.113.10` supplied to simulate the outer proxy's
  forwarding chain, the internal Caddy access log showed
  `"client_ip": "203.0.113.10"`, proving that canonical client-IP parsing reaches
  the edge rate-limit/forwarding layer.
- An 11.25 MB POST to `/api/v1/auth/login` returned
  `413 Request Entity Too Large` directly from Caddy before upstream handling.

The outer public Caddy is outside this repository. `deploy/outer-caddy.example.conf`
is the integration contract. Its normal Caddy `reverse_proxy` behavior strips
spoofed forwarding headers and appends the visitor address it observes; the real
outer configuration still must be verified on the VPS.

## Verification results on this branch

Backend:

- `gofmt`: clean
- `go vet ./...`: pass
- `go test ./... -coverprofile=coverage.out`: pass, exit 0
- Total backend coverage: **82.8%**
- Notable package coverage: middleware 96.3%, server 92.3%, auth 90.6%,
  config 90.2%, emailworker 90.0%, reminder 100%, store 87.2%, API 80.6%
- `govulncheck ./...`: **No vulnerabilities found**

Frontend:

- `npm run lint`: pass
- `npm run test:coverage`: **29/29 test files, 243/243 tests passed**
- Coverage: statements **89.9%**, branches **85.25%**, functions **86.02%**,
  lines **90.03%**
- `npm run build`: pass
- `npm audit --audit-level=high`: **0 vulnerabilities**
- Impeccable detector over changed header files: no findings

Docker/Caddy:

- Base Compose validation: pass
- Production Compose validation with `SITE_DOMAIN`: pass
- Production backend/frontend/Caddy images build: pass
- Internal Caddy validation: pass
- Production-like Compose smoke run: pass; services healthy; no application
  host ports published; internal edge reachable through the container network

Browser proof for the header refinement:

- `docs/screenshots/header-desktop-after.png`
- `docs/screenshots/header-phone-after.png`
- 390px measurement showed no horizontal overflow.

Secrets hygiene:

- No tracked `.env`, private-key, or credential-like files were found.
- `.env` remains local and untracked. Placeholder examples in `.env.example`
  and documentation are not real credentials.

## Documentation refreshed

- `README.md` now describes launch preparation rather than incomplete phases.
- `PRODUCT.md` reflects implemented capabilities and the secondary-Caddy VPS
  deployment decision.
- `docs/operations.md` now covers the dedicated edge network, outer-Caddy
  contract, production environment validation, deployment steps, backup and
  restore, superuser provisioning, SMTP-off recovery, and the pre-launch
  checklist.
- `DESIGN.md` and `PRODUCT.md` reflect the new typographic header lockup.

## Residual risks and explicit deployment-time gates

1. **Outer-Caddy configuration is unproven until deployment.** Verify the real
   virtual host, certificate, host forwarding, spoof-resistant forwarding
   behavior, and that only the outer Caddy joins `meetandeat-edge`.
2. **Passkey ceremonies are not fully automated.** They were manually verified
   in prior phases; enrollment and recovery must be rehearsed with real hardware
   on the production deployment.
3. **Coverage is above the 80% floor but below the 90% goal.** Backend total is
   82.8%; frontend lines are 90.03%. Backup restore command branches and real
   passkey ceremonies remain difficult to automate.
4. **SMTP remains an operational decision.** The production launch must choose
   either a working relay or `EMAIL_ENABLED=false` and test the corresponding
   verification/recovery/reminder flows.
5. **The production SQLite volume and operator procedures are uncreated.**
   The volume must start empty of copied test users, the first superuser must
   be provisioned offline, and a separate verified admin must be appointed.
6. **Encrypted backup and isolated restore must be rehearsed on the VPS.**
   Off-site copies and operator access to the passphrase must also be verified.
7. **CI must confirm this branch.** Local scans and tests pass, but PR CI is
   still required before merge.
8. **Tests and Compose smoke runs are not a penetration test.** Live TLS,
   firewall, volume permissions, backup storage, and operator recovery remain
   launch-checklist responsibilities.

## Launch decision supported by this proof

The branch may be presented for PR review as the final pre-deployment
launch-readiness hardening. After merge, the next step is a closed production
rehearsal on the real VPS. Public registration should remain closed until every
item in the operations pre-launch checklist is complete and the owner explicitly
signs off.
