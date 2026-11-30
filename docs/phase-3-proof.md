# Phase 3 proof — public frontend experience (MPE-330)

Date: 2026-11-30
Branch: `MPE-330-phase-3-public-frontend`

## Scope delivered

- **Homepage** wired to the live API: scrolling upcoming-events banner,
  highlighted next gathering with availability, homepage calendar widget,
  CMS-driven "About the club" content block (falls back to default copy when
  no CMS content exists), honest empty state when no events are scheduled.
- **Full calendar page** with month-to-month navigation via plain links
  (`/calendar?month=2026-12`), working without JavaScript.
- **Event detail pages** following the confirmed template: optional banner
  image, title, date/time, location, host, capacity, live availability,
  Markdown-rendered sanitized description, and per-page metadata titles.
- **Auth UI**: sign-in and registration pages with large labels, plain-language
  validation and error copy, safe `?next=` redirect handling.
- **Signup flow**: party-size selector capped at 4, optional host notes,
  signed-out sign-in/create-account paths, honest full-event state,
  "You are signed up" state with cancellation — persisted across reloads.
- **Same-origin API proxy** (`/api/v1/[...path]` route handler) so the session
  cookie is first-party and no CORS surface exists; reads `API_INTERNAL_URL`
  per request (unlike a build-time-frozen rewrite).
- **Backend addition**: `GET /api/v1/me/signups` so the UI can show
  reservation state and offer cancellation (with integration tests).
- Demo-data module removed; everything renders live API data.

## Verification results

### Automated

- Backend: gofmt clean, vet pass, build pass, all tests pass —
  total coverage **94.1%** (api 92.9%, store 94.6%)
- Frontend: lint pass, **88/88 tests pass** across 11 files
- Frontend coverage: **99.58% statements, 100% functions, 93.43% branches**
  (threshold 85%)
- Frontend production build pass; Docker image builds pass
- Impeccable design detector: clean (no findings)

### Live Docker browser verification (Playwright, real Chromium)

All flows exercised end-to-end against the Docker Compose stack with a
seeded database (5 events, 2 members, CMS content):

- Registration through the browser: new account created, automatically
  signed in, redirected home — header shows "Signed in as Robert Johnson"
- Sign-in: valid credentials redirect back to the originating event page
  (`?next=/events/3`)
- Signed-in header state renders server-side on every page
- Signup: party of 3 saved — confirmation shows "Your party: 3 people" and
  reminder-email expectation
- Persistence: after reload, the reservation renders server-side with a
  Cancel control; availability updated to "3 of 24 spots filled, 21 left"
- Cancellation: restores the form with a plain-language cancellation note
- Sign-out: returns the header to the Sign In state
- Future-scheduled event (publish_at +10 days): absent from the banner,
  calendar, and event list; detail page shows the honest not-found state
- Console errors across the whole session: only the pre-fix proxy error
  that was found and fixed during verification (see below); zero errors
  after the fix

### Responsive / phone verification (390px viewport)

- No horizontal overflow on any page (scrollWidth == clientWidth)
- Homepage: single-column layout, banner scrolls horizontally with
  scroll-snap, calendar swaps to the plain list view as designed
- Event detail: full-width buttons, readable facts, stacked CTAs
- Sign-in/register forms usable at phone width

### Screenshots

In `docs/screenshots/`:

- `phase3-home-desktop.png` — homepage: banner, next gathering, calendar, CMS content
- `phase3-home-phone.png` — homepage at 390px, list-view calendar
- `phase3-event-detail-desktop.png` — event page with rendered Markdown and signup panel
- `phase3-event-detail-phone.png` — event page at 390px
- `phase3-signup-confirmed-desktop.png` — post-signup confirmation state
- `phase3-calendar-desktop.png` / `phase3-calendar-december-desktop.png` — full calendar with month navigation
- `phase3-register-desktop.png` — registration form
- `phase3-signin-phone.png` — sign-in at phone width

## Notable issue found and fixed during verification

**Build-time-frozen rewrites broke auth in Docker.** The initial
implementation proxied `/api/v1/*` via `next.config` rewrites, but rewrite
destinations are frozen at build time — the container image baked in
`localhost:8080`, so every browser mutation died with ECONNREFUSED inside
the frontend container. Replaced with a runtime route-handler proxy that
reads `API_INTERNAL_URL` per request, forwards only the headers the API
uses, and passes multi-value `Set-Cookie` through correctly. Verified:
login 200 through the proxy, session cookie set, events proxied.

Known limitation recorded for Phase 5 hardening: the backend measures rate
limits by direct peer IP, so proxied browser traffic shares one bucket
(frontend container IP). The proxy already forwards `X-Forwarded-For`;
trusted-proxy support is a Phase 5 item.
