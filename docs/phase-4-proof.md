# Phase 4 proof — senior-friendly admin CMS (MPE-331)

Verification evidence for the phase-4 admin CMS: dashboard, event management with
Markdown editing and live preview, image uploads, scheduled publication controls,
signup rosters, member management, and CMS text editing — all verified live in a
real browser against the Docker Compose stack.

## Automated verification

| Check | Result |
| --- | --- |
| Backend tests | all pass |
| Backend total coverage | **90.8%** (target 90, minimum 85) |
| Frontend tests | **153/153 pass** across 18 files |
| Frontend coverage | **95.3% statements / 89.6% branches / 87.9% functions** |
| Frontend lint (eslint + typecheck) | pass |
| Frontend production build | pass — all admin routes server-rendered |
| Impeccable design detector | **clean** (`[]` on `frontend/src`) |
| Backend gofmt / go vet | clean |

## New backend surface (with integration tests)

- `POST /api/v1/admin/uploads` — multipart image upload: type sniffing limited to
  JPEG/PNG/WebP/GIF, 5 MB cap, random hex filenames, admin-only.
- `GET /api/v1/uploads/{name}` — public image serving with immutable cache headers;
  filename constrained to the exact generated pattern so path traversal is impossible
  by construction (tested with traversal attempts).
- `POST /api/v1/admin/markdown-preview` — renders through the same goldmark +
  bluemonday pipeline the public site uses, so the admin preview is faithful;
  XSS stripped (tested with embedded `<script>`).
- `GET /api/v1/admin/events/{id}/signups` — now returns roster entries with member
  display names and emails joined in, plus guest names where present.
- `UPLOADS_DIR` configuration, defaulting to an `uploads` directory beside the
  database — inside the Docker `sqlite-data` volume, so uploads persist across
  rebuilds with zero extra configuration.

## Live browser verification (Playwright, Chromium, Docker Compose)

All flows below were exercised end-to-end in a real browser at `http://localhost:13000`
against live containers.

### Access control

- Signed-out visitor opening `/admin` is redirected to `/signin?next=/admin`, and
  lands on the dashboard after signing in.
- Signed-in **non-admin** member opening `/admin` is redirected home (307 → `/`).
- Admin API endpoints reject non-admin callers (unit + integration tests).

### Event management

- Created "Valentine's Dinner Dance" entirely through the form: title, date,
  start/end times, location, description Markdown — no code anywhere.
- **Markdown live preview** rendered through the backend pipeline inside the form
  ("This is what members will see"), including headings, bold, bullets, italic.
- **Banner image upload**: picked a PNG from disk, upload succeeded through the
  proxy, preview thumbnail shown in the form, and the image renders on the public
  event page (`/events/5`) after publishing.
- Save redirected to the edit page with every field round-tripping exactly:
  title, date, times, location, capacity, published state, banner image.
- Events list shows all five seed events with correct publication badges —
  three "Visible on the site", one "Scheduled — hidden for now" with
  "goes live December 11, 2026", one "Draft — not published".

### Signup roster

- `/admin/events/1/signups` shows Mary Smith (party of 3, notes "Vegetarian
  options appreciated") and Robert Jones (party of 2) with emails, signup dates,
  live total "5 of 40 seats filled", and reservation counts.

### Member management

- Disabled Robert Jones through the UI: confirmation dialog states the consequence
  in plain language ("signed out immediately and cannot sign back in").
- **Immediately after, Robert's login is blocked**: API returns 403
  `account_disabled`.
- Re-enabled through the UI; Robert's login succeeds again (200).

### CMS text editing

- Homepage welcome text loads into the editor under the friendly name
  "Homepage welcome text" (never the machine key).
- Edit + save round trip verified: new sentence appears in the public content
  API rendered as sanitized HTML within seconds.

### Phone widths (390×844)

- Zero horizontal overflow on the dashboard, event editor, and signup roster.
- Form rows stack, actions go full-width, tables scroll inside their cards rather
  than breaking the page.

## Real bugs found and fixed during verification

1. **`emptyEventValues` imported from a client module into a server component**
   (500 on `/admin/events/new`, React error #441). Pure helpers moved to
   `frontend/src/lib/event-form.ts`; regression-covered by the page now rendering
   in live verification.
2. **Proxy corrupted binary uploads.** The same-origin proxy read request bodies
   with `request.text()`, mangling non-UTF-8 bytes in multipart image uploads
   (400 from the backend). Fixed to `arrayBuffer()`; five new regression tests pin
   byte-for-byte forwarding, header filtering, cookie passthrough, and 502 handling.
3. **Stale dev database volume** (pre-existing, same class of issue as phase 2):
   the default `meetandeat.db` file in the volume predated the final phase-2 schema
   and silently failed writes once reused. Recreated fresh; phase-3 demo data was
   preserved in its own file and remains untouched. Documented as a dev-only concern —
   production deployments run migrations on first boot against a fresh volume.

## Screenshots

In `docs/screenshots/`:

- `phase4-admin-dashboard-desktop.png` / `phase4-admin-dashboard-phone.png`
- `phase4-admin-events-desktop.png` — event list with publication badges
- `phase4-admin-event-edit-desktop.png` / `phase4-admin-event-edit-phone.png`
- `phase4-admin-roster-desktop.png` — signup roster with member details
- `phase4-admin-users-desktop.png` — member management

## Known limitations carried to phase 5

- Backend rate limits measure the proxy's peer IP rather than the end user's;
  X-Forwarded-For is already forwarded and trusted-proxy support is queued for
  the hardening phase.
- Uploaded images are not yet resized or optimized; the 5 MB cap keeps the
  volume small, but automatic downscaling belongs in hardening.
