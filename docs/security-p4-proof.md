# MPE-338 proof: data, browser, and production perimeter

Security megaplan phase 4. Branch MPE-338-security-p4-perimeter.

## What shipped

**F9 — proxy header allowlist.** The Next.js proxy now forwards only an
explicit allowlist of backend response headers (content-type, cache-control,
retry-after, nosniff, CSP, content-disposition, etag, last-modified) plus
set-cookie. Upload security headers survive the hop; unknown upstream
headers are dropped. Every personal-data endpoint (`/auth/*`, `/me/*`,
`/admin/*`) is marked `Cache-Control: no-store` at the proxy whether or not
the backend remembered. Tests: 4 new proxy tests.

**F10 — clickjacking.** `frame-ancestors 'none'` in the CSP and
`X-Frame-Options: DENY` on every HTML page, set in both Next.js headers
config and the Caddy edge.

**CSP — enforced on all HTML** (next.config.ts): default-src 'self',
img-src 'self' data:, object-src 'none', base-uri 'self', form-action 'self',
frame-ancestors 'none', plus Referrer-Policy and nosniff. script/style allow
inline because the Next runtime requires it; the directives that matter for
this threat model (framing, objects, external images, same-origin forms) do
not depend on script nonces.

**F13 — Markdown image tracking closed.** The backend renderer now removes
every `<img>` whose source is not a root-relative same-origin path. External
and protocol-relative image URLs — the tracking vector — never reach the
browser, and the CSP's img-src is the browser-level backstop. Regression
tests cover external, protocol-relative, and data: URLs removed, site
uploads preserved, surrounding text intact.

**Encrypted backups.** `backup` command in the backend image: consistent
online snapshot (VACUUM INTO, no downtime) of the database plus all uploads,
encrypted with age/scrypt keyed by SESSION_SECRET — that variable's
documented purpose. Files written 0600 into backups/ in the data volume;
retention prunes to the newest 7. `restore` decrypts into an isolated
directory with tar-slip protection. Package tests: full round-trip including
database rows and uploads, wrong-passphrase rejection, short-passphrase
refusal, retention pruning, file permissions.

**Fail-closed production startup** (mostly existing, now documented):
production rejects missing/short SESSION_SECRET, refuses to start with
BOOTSTRAP_ADMIN_EMAIL set, secure cookies derive from ENVIRONMENT so they
cannot be off in production, SITE_DOMAIN is required by the compose overlay,
backend/frontend ports unpublished — validated: prod compose exposes only
Caddy 80/443.

**F12 — privacy and retention.** Self-service account deletion at
/account/security with password re-authentication (plain-language UI);
admin deletion in the Members list (admins delete members, only superuser
deletes admins, superuser accounts never deletable via admin endpoint, last
superuser protected). Deletion cancels upcoming signups (spots free up),
removes sessions/passkeys/personal data, leaves past signups as anonymized
counts. Retention: sent reminder emails purged after 90 days by the hourly
janitor, session IP/UA deleted with the session, audit records retained as
the security log. All documented in docs/operations.md.

**F14 — supply chain.** GitHub Actions pinned to commit SHAs
(checkout v4.2.2, setup-go v5.6.0, setup-node v4.4.0); Docker base images
pinned to digests (golang, alpine, node, caddy×2); Dependabot for
gomod/npm/docker/github-actions; govulncheck and npm audit --audit-level=high
in CI.

## Verification

- Backend: all tests pass, coverage 85.3% (gate 85%)
- Frontend: 212/212 tests, coverage ~90%, lint clean, build clean
- Compose dev + prod overlay validate; prod exposes only Caddy 80/443
- Live Docker proof: encrypted backup created against the running container,
  plaintext absent from the artifact, restore round-trip verified (see below)
- New regression tests: markdown F13 ×3, proxy F9 ×4, deletion ×4 backend,
  deletion UI ×3, backup round-trip/retention ×5
