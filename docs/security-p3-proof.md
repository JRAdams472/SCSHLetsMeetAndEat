# Security phase 3 proof — abuse controls and session hygiene (MPE-337)

Verification evidence for the third security megaplan phase. Every result below
was produced against the real Docker stack or the test suite on the phase
branch; nothing is fabricated.

## What was built

| Finding | Fix |
| --- | --- |
| F2 (launch blocker) | SSR and the proxy forward the visitor's resolved IP from the edge-written canonical `X-Real-IP` header; pages degrade honestly through a root error boundary instead of silently showing no events or a signed-out header; edge rate limiting at Caddy. |
| F3 | Request bodies capped at the edge (Caddy `request_body` 10 MB) and in the Next.js proxy **before buffering** (2 MB JSON / 8 MB uploads, streamed with cancellation). |
| F4 | Backend resolves client IP walking X-Forwarded-For **right-to-left**, skipping trusted proxy entries; the proxy discards visitor-supplied forwarding headers and forwards only `X-Real-IP`; Caddy overwrites `X-Real-IP` on every request. |
| F7 | Concurrent bcrypt operations bounded to 4 with a fast 503 + `Retry-After` when saturated — no queueing for attackers to amplify. |
| F15 | At most 10 concurrent sessions per account (oldest evicted, never the newest); members review and revoke sessions at `/account/security`; one-click "sign out all other devices"; expired sessions swept hourly. |
| Audit item | Rate-limiter memory bounded (10k entries, idle sweep, staleness eviction); per-account login throttling (5 failures in 10 min → 30 s minimum gap; slowdown, never a lockout). |

## Regression tests (all passing)

Backend — `internal/api/security_p3_test.go`, `throttle_internal_test.go`,
`internal/middleware/bounded_test.go`, `internal/store/session_hygiene_test.go`:

- throttle engages after 5 failures (even correct password → 429 `too_many_attempts` with `Retry-After`), does not engage at 4, clears on success
- bcrypt semaphore saturated → fast 503 `service_busy` before any store or hashing work
- login throttle memory bounded under a 10,500-address spray
- rate limiter: map never exceeds cap under IP spray; idle entries swept; consistently active clients never evicted
- client-IP resolution: trusted entries skipped right-to-left; visitor-injected leading entries never reached; malformed chains fall back to peer
- session cap evicts exactly the oldest (12 sign-ins → 10 sessions, first browser dead, newest alive); expired sessions never count
- inventory shows exactly one `current`; sign-out-everywhere kills the other browser and keeps the caller; cross-account session deletion is 404

Frontend — `route.test.ts`, `api.test.ts`, `SessionInventory.test.tsx`:

- proxy forwards only `X-Real-IP` as the client identity; visitor-supplied `X-Forwarded-For` never forwarded; oversized declared bodies rejected unread (fetch never called); streaming bodies cancelled mid-read past the cap; uploads allowed up to the larger cap
- fetchers throw `ServiceUnavailableError` on 429/5xx/network failure and still return empty/null for legitimate negative answers (404/401/403)
- session inventory rendering, per-session sign-out, sign-out-all, failure copy

## Live Docker proof

1. **Oversized body dies at the proxy**: 2.5 MB login POST → `413` from the
   proxy before the backend is touched.
2. **Per-visitor buckets through the chain (F2/F4)**: seven rapid login
   attempts each carrying a distinct edge-style `X-Real-IP` → seven
   application-level `401`s, no throttling — each visitor gets their own
   bucket.
3. **Spoofed XFF cannot pick a new identity (F4)**: repeated attempts with
   rotating attacker-controlled `X-Forwarded-For` (`9.9.9.0`, `.1`, `.2`, …)
   all drew from one shared bucket — first two `401`, third `429`. If
   spoofing worked, every attempt would have been a fresh `401`.
4. **Honest degradation (F2)**: with the backend container paused, the home
   page rendered "We are having trouble loading this page… Try again" in a
   real browser within seconds — not a hang, not a silent empty calendar.
   (A latent bug was found and fixed here: SSR fetches had no timeout, so a
   hung backend hung every page; fetches now abort at 8 s.) The site
   recovered cleanly when the backend resumed.
5. **Session inventory live**: `/account/security` listed the current device
   ("Chrome on Windows — this device") plus five other sessions in plain
   language; clicking "Sign out all other devices" revoked all five
   immediately while the current browser stayed signed in.
6. **Production edge live**: the full production overlay
   (`docker-compose.prod.yml`) was run locally with the custom-pinned Caddy
   build (`caddy:2.11.9` + `caddy-ratelimit@5625512f`, image built from
   `deploy/Dockerfile.caddy`; `caddy validate` passes):
   - `https://localhost/` → 200 through the edge; backend and frontend ports
     no longer published
   - 11 MB POST → `413` rejected at the edge
   - rapid fire auth POSTs → after the zone fills, a wall of empty-body
     `429`s — the edge absorbing the flood without backend involvement
     (backend 429s carry a JSON body; these never reached it)

7. **Load acceptance (megaplan criterion)**: 300 page loads in 2.8 s — over
   100 requests/second aggregate, far above 10× the 20 req/s per-IP global
   limit — spread across ~250 simulated visitors (distinct edge-style
   `X-Real-IP`, exactly what Caddy writes in production): **300/300 rendered
   200, zero error pages**. Before this phase every one of those requests
   would have shared the frontend container's single bucket and collapsed
   after the first 40.

## Screenshots

- `docs/screenshots/mpe337-honest-degradation.png` — the honest error page in
  a real browser while the backend was paused.
- `docs/screenshots/mpe337-session-inventory.png` — "Where you are signed in"
  listing devices in plain language.
- `docs/screenshots/mpe337-signout-everywhere.png` — after the click: only
  "this device" remains, confirmation shown.

## Verification totals

- Backend: all tests pass; total coverage **88.1%** (gate 85%)
- Frontend: **205/205** tests pass; coverage ~90.9%; `tsc` clean; `eslint`
  clean; production build clean
- Both Docker images build; full stack healthy

## Notes and accepted trade-offs

- Per-account throttling is a slowdown, not a lockout: a sustained attacker
  can keep a victim's sign-in spaced out, but never locked out, and a correct
  sign-in clears the slate. Documented in `docs/operations.md`.
- Direct exposure of the frontend/backend ports in production is unsupported
  (a visitor could then supply their own `X-Real-IP`). The production overlay
  already publishes nothing but Caddy; documented in `docs/operations.md`.
- In local development there is no edge, so server-side rendering shares one
  backend bucket — acceptable for a single developer, impossible in the
  production topology.
