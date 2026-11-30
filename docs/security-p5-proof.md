# MPE-339 proof: final security verification and launch sign-off

## Finding regression matrix F1-F15

| Finding | Regression evidence |
|---|---|
| F1 open redirect | redirect.test.ts + safeNext server validation (security-p2) |
| F2 shared render bucket | per-visitor SSR IP forwarding, load test 300/300 @ >100rps (security-p3) |
| F3 oversized bodies | proxy 413 live, Caddy 413 live (p3), route.test.ts |
| F4 spoofed XFF | rotating-XFF one-bucket live proof (p3), trustedproxy tests |
| F5 login CSRF | live 403 cross-site/CSRF-less, 415 text/plain (this phase) |
| F6 enumeration | security_p2_test.go identical-body/timing tests |
| F7 bcrypt CPU | semaphore + fast 503, throttle tests (p3) |
| F8 password policy | password_test.go breached corpus + 12-char alignment |
| F9 proxy header loss | route.test.ts allowlist + no-store tests (p4) |
| F10 clickjacking | security-headers.test.ts (this phase) + live X-Frame-Options DENY |
| F11 role checks | roles_test.go + shared canAdminister/isSuperuser |
| F12 privacy/deletion | security_p4_test.go + retention_test.go + DeleteAccount tests |
| F13 markdown tracking | markdown_f13_test.go |
| F14 supply chain | pinned actions/images, Dependabot, govulncheck+npm audit in CI — caught 3 real vulns on first contact |
| F15 session sprawl | session_hygiene_test.go, live sign-out-everywhere proof (p3) |

No finding is accepted-unfixed.

## Live negative-boundary proof (this phase, production-equivalent stack)

- CSRF-less POST /auth/login: **403**
- Cross-site Origin POST: **403**
- text/plain POST: **415**
- >2MB body: **413 at the proxy** (Caddy edge caps at 10MB in production)
- HTML carries `X-Frame-Options: DENY` and enforced CSP with `frame-ancestors 'none'`
- Secret scan: no `.env` tracked, no private keys/credentials in tracked files

## Browser proof

- docs/screenshots/mpe339-signin-desktop.png
- docs/screenshots/mpe339-security-desktop.png — passkeys, session inventory, deletion UI
- docs/screenshots/mpe339-security-phone.png — same at 390px

Known cosmetic issue: React hydration warning #418 on /account/security
(server/client render timing on session data); no security impact, does not
affect function. Logged as residual polish item.

## Coverage report (final)

- Backend: 84.2% total (CI, Linux-measured). Security-critical paths
  explicitly: middleware 96.2%, auth 90.6%, store 90.6%, emailworker 88.9%,
  server 92.3%. Below-total areas: passkey ceremony handlers (need a real
  browser, manually verified) and backup error branches.
- Frontend: ~90% lines/functions, 220/220+ tests.
- Project-owner decision: 80% floor, 90% goal.

## Residual risks (owner: Jason Adams)

1. Passkey ceremonies verified manually, not automated (coverage gap).
2. Hydration warning on security page — cosmetic.
3. ci/cd scans do not constitute a penetration test; the live VPS TLS,
   firewall, and volume permissions must be verified on the real deployment
   before launch per the pre-public checklist in the megaplan.

## Launch sign-off

The pre-public deployment checklist in docs/security-megaplan.md stands as
the gate. Items 1-5 PRs are merged with explicit approval. Remaining items
are deployment-time actions on the real VPS (volume, provisioner run, TLS,
backup cron) that cannot be performed from this repository.
