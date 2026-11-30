# MeetAndEat MVP Megaplan

Post-MVP public-launch account and data security work is tracked separately
in `docs/security-megaplan.md` (MPE-334). In particular, the existing
email-based admin bootstrap must be removed before public registration.

## Product

**Lets Meet & Eat** is a CMS-style group website for the Sun City Shadow Hills club. It helps residents discover dining events, understand event details, sign up themselves and guests, and receive reminders. Administrators need a simple CMS for publishing and managing events without technical help.

The product is a web application for a senior community. Simplicity, readability, large touch targets, predictable navigation, and low-friction administration are product requirements, not visual preferences.

## Confirmed requirements

### User story: scheduled publication

As an admin, I want to publish an event without making it live on the site until a future date. For example, I can prepare a December 24 event in advance and schedule it to become public on December 1, rather than waiting until December 1 to publish it manually.


### Public site

- Basic CMS-style group website.
- The website must be fully responsive and usable on a phone; there will not be a separate phone app.
- Homepage includes a calendar of events.
- Homepage includes a scrolling upcoming-events banner near the top.
- Homepage highlights the most recent upcoming event with prominent text.
- Each event has its own page.
- Event pages are accessible from the banner and calendar.
- Full calendar page expands the homepage calendar widget.
- Events and text support images and links.
- Every event includes Event Title, optional Banner Image, Event Date, Event Description, and Event Capacity.
- Events support scheduled future publication: an admin can prepare and publish an event now while keeping it hidden from the public site until a chosen publication date/time.
- Additional useful event fields may include location, start/end time, host/contact details, publish state, scheduled publication date/time, and signup count.
- New-entry template supports an image banner with text below.
- Users can create a sign-in with email.
- Signed-in users can sign up for events.
- Event signup accepts a party count, not only an individual.
- Party count is capped at 4.
- Users receive email reminders for events they signed up for.

### Admin CMS

- Admin control for adding new events and managing site content.
- Admin can schedule an event to become publicly visible at a future date/time instead of needing to return manually on that date.
- Admin can enter Markdown text and have it converted to HTML.
- Admin can insert images and links into content.
- Admin can manage users and disable users.
- Event capacity is configurable.
- Signups stop when event capacity is reached.
- Signup counts are tracked.
- CMS must be very simple to manage for a senior community.

### Technical requirements

- Frontend: Next.js and TypeScript, using responsive/mobile-friendly layouts as a hard requirement.
- Backend: Go.
- Small data backend: SQLite for the MVP.
- Docker Compose for local/deployment orchestration.
- Use freeware/open-source dependencies where practical.
- No paid utilities.
- Include standard OWASP-oriented security controls and denial-of-service mitigations appropriate for a small community site.
- Development proceeds in phases.
- Minimum project test coverage is 85%; target coverage is 90%.

## Proposed architecture

- `frontend/`: Next.js App Router application written in TypeScript.
- `backend/`: Go HTTP API using lightweight open-source libraries.
- SQLite database stored in a Docker volume; schema migrations run from Go at startup or through a small migration command.
- Mailpit in Docker Compose for local email capture; production email uses standard SMTP environment variables.
- Cookie-based session authentication using random tokens hashed in the database
  and expiring server-side sessions (tokens are not signed by `SESSION_SECRET`).
- Markdown rendered server-side or in a controlled client component with sanitization before HTML display.
- The MVP has `admin` and `member` roles. A post-MVP `superuser` role with
  exclusive admin appointment and offline provisioning is planned in MPE-334.
- Rate limiting on authentication, signup, and admin mutation endpoints.
- Security headers, CSRF protection for mutating cookie-authenticated requests, input validation, output encoding, parameterized SQL, secure cookies, and least-privilege API access.

## Data model MVP

- `users`: id, email, display name, password hash or email-login credential, role, disabled flag, timestamps.
- `sessions`: id, user id, expiry, created timestamp.
- `events`: id, event title, slug, summary, event description markdown/html, event date/start/end, location, host/contact details, capacity, optional banner image, published flag, scheduled publication date/time (`publish_at`), timestamps.
- `event_signups`: id, event id, user id, party size, status, reminder timestamps, timestamps.
- `site_content` or `pages`: editable CMS content blocks for homepage/about text.
- Optional `email_jobs`: queued reminders and delivery state.

## Phase plan

### Phase 1 — Repository, architecture, and infrastructure scaffold

Branch prefix: `MPE-<ticket>`

Deliverables:

- Initialize repository structure and documentation.
- Go backend module with health endpoint.
- SQLite schema/migration foundation.
- Next.js + TypeScript frontend scaffold.
- Docker Compose orchestration for frontend, backend, SQLite volume, and Mailpit.
- Environment-variable documentation.
- Baseline security middleware and configuration.
- Import supplied Lets Meet & Eat logo and Sun City Shadow Hills logo.

Acceptance criteria:

- `docker compose up --build` starts all services.
- Backend health endpoint returns success.
- Frontend renders a styled shell using the approved product/design context.
- No secrets committed.

### Phase 2 — Backend domain and API

Deliverables:

- User registration/sign-in/sign-out.
- Session persistence and disabled-user enforcement.
- Admin user management endpoints.
- Event CRUD endpoints.
- Scheduled publication field and public filtering so future-published events remain hidden until their publication date/time.
- Markdown-to-HTML conversion with sanitization.
- Image/link fields and upload/URL handling as appropriate for MVP.
- Event signup endpoints with capacity enforcement and party-size cap of 4.
- Signup count aggregation.
- Email reminder job foundation.

Acceptance criteria:

- API tests cover auth, event CRUD, capacity, disabled users, and party-size validation.
- Capacity cannot be exceeded under normal API use.
- Disabled users cannot sign in or use existing sessions.
- Admin-only endpoints reject members and anonymous users.

### Phase 3 — Public frontend experience

Deliverables:

- Homepage with scrolling upcoming-events banner.
- Homepage calendar widget.
- Highlighted next upcoming event.
- Event detail pages.
- Full calendar page.
- Responsive senior-friendly layout with readable typography and large controls.
- Event signup UI for signed-in users.
- Account sign-in/registration UI.

Acceptance criteria:

- Users can navigate from banner/calendar to event pages.
- Calendar accurately shows published events.
- Events scheduled for future publication do not appear publicly before their scheduled publication date/time.
- Next upcoming event is visibly highlighted.
- Layout works well on desktop and phone widths; phone usability is required because there will not be a separate phone app.
- Public copy is direct, plain, and suitable for the community.

### Phase 4 — Senior-friendly admin CMS

Deliverables:

- Admin dashboard.
- Event create/edit/delete or publish/unpublish flows.
- Scheduled future publication date/time control.
- New-entry template with image banner and text below.
- Markdown editor with preview or clear rendered result.
- Image/link insertion support.
- User management list with disable/enable action.
- Signup count visibility per event.

Acceptance criteria:

- Admin can create a complete event without editing code.
- Admin can schedule future publication without waiting to manually publish on that date.
- Markdown renders safely as HTML.
- Admin can disable a user and immediately block access.
- Event capacity and current signup count are visible and editable/manageable.
- Forms use large labels, clear buttons, simple validation, and plain-language errors.

### Phase 5 — Email reminders, hardening, verification, and release preparation

Deliverables:

- Scheduled email reminders for upcoming signed-up events.
- Mailpit local testing flow and SMTP production configuration documentation.
- Rate limiting and basic abuse controls.
- Security headers and OWASP-oriented review.
- Caddy reverse proxy in front of the stack for production TLS: automatic Let's Encrypt certificate provisioning and renewal, HTTP-to-HTTPS redirect, modern TLS defaults. Chosen over nginx because it is freeware (Apache 2.0), needs no certbot sidecar or renewal plumbing, and keeps operations simple for a small community site. Local development stays plain HTTP.
- Accessibility pass.
- End-to-end verification in Docker Compose.
- README deployment and operations documentation.

Acceptance criteria:

- Signed-up users receive reminder emails in local Mailpit during development/testing.
- Security headers are present.
- Auth and mutation endpoints have rate limits.
- Docker Compose bootstrapping is documented.
- Test/build/lint commands are documented and pass locally.
- Coverage enforcement is configured at the 85% minimum, with 90% as the project target.

## Freeware/open-source dependency direction

Use widely maintained open-source dependencies only. Candidate packages:

- Go router: `chi` or standard library `http.ServeMux`.
- SQLite driver: `modernc.org/sqlite` or `mattn/go-sqlite3` depending on container/build simplicity.
- Markdown: `goldmark` with sanitization using `bluemonday` or equivalent.
- Password hashing: `golang.org/x/crypto` bcrypt/argon2 where appropriate.
- Next.js/React/TypeScript.
- Mailpit for local email testing.

Final dependency choices should favor small APIs, active maintenance, Docker friendliness, and low operational complexity.

## Security baseline

- Parameterized SQL only.
- Passwords hashed; no plaintext credentials.
- Secure, HttpOnly, SameSite cookies.
- CSRF protection for cookie-authenticated mutations.
- Input validation on API boundaries.
- HTML sanitization after Markdown rendering.
- Security headers including CSP, X-Content-Type-Options, Referrer-Policy, and frame protections where compatible.
- Rate limits on sign-in, registration, signup, and admin mutations.
- Account disable enforcement on every authenticated request.
- Least-privilege role checks server-side.
- No secrets committed; local examples use placeholders.
- Dependency scanning and updates as part of maintenance.

## Open decisions

- Password-based email sign-in shipped in the MVP. Account verification,
  password recovery, and privileged MFA are release gates in MPE-334.
- Whether event images are uploads stored locally or external image URLs. MVP recommendation: support both local upload storage in a Docker volume and external URLs if simple.
- Production host and SMTP provider.
- Exact reminder timing. MVP recommendation: 3 days before and morning-of, configurable by environment.

## Design direction

Use the approved Impeccable direction as a base, adapted to this product:

- Simple, familiar, social/community-oriented layout.
- Original Lets Meet & Eat branding using the supplied green/purple logo.
- Sun City Shadow Hills identity represented respectfully through the community logo.
- Not a Facebook clone; use only familiar scanability and content-card patterns.
- Large readable text, strong contrast, obvious buttons, and minimal admin complexity.
