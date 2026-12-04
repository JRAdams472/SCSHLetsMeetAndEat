# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Residents and members of the Sun City Shadow Hills community who want to create, discover, and join food-centered social gatherings through the **Lets Meet & Eat** club.

A second primary audience is the club administrator: a senior-community volunteer or staff member who must publish events and manage users without technical help.

## Product Purpose

Help Sun City Shadow Hills residents discover dining meetups, understand event details quickly, sign up themselves and guests, and receive reminders. Help administrators publish and manage events with a simple CMS rather than editing code.

Success means a resident can find an event, understand when and where it happens, know whether space is available, and sign up with minimal friction. Success for an administrator means creating a complete event entry with text, images, links, capacity, and publication state in a few clear steps.

## Positioning

This is a focused community event CMS for real dining gatherings, not a general social network. Familiar social-product scanability may be borrowed, but events, calendars, capacity, and simple administration are the center of the product.

## Operating Context

The product serves a senior community. It must favor readable text, strong contrast, large controls, plain language, predictable navigation, and simple administrative forms. It runs as a web application using Docker Compose. There will not be a separate phone app, so the website must be fully responsive and usable on a phone.

## Capabilities and Constraints

Implemented MVP capabilities:

- Public homepage with upcoming-events banner, calendar widget, and highlighted next event.
- Fully responsive phone-usable public and admin experience.
- Full calendar page expanding the homepage calendar widget.
- Individual event pages linked from banner and calendar.
- Email-based user accounts.
- Signed-in users can sign up for events with a party count capped at 4.
- Events have maximum capacities and stop accepting signups at capacity.
- Users receive email reminders for signed-up events.
- Admin can add/manage events and site content.
- Admin can schedule an event to become publicly visible at a future date/time without manually returning to publish it.
- Every event includes Event Title, optional Banner Image, Event Date, Event Description, and Event Capacity.
- Additional useful event fields may include location, start/end time, host/contact details, publish state, scheduled publication date/time, and signup count.
- Admin can enter Markdown that converts to safe HTML.
- Events and content support images and links.
- New entries use a template with an image banner and text below.
- Admin can disable users.
- Before public launch, a locally provisioned superuser is the only role that
  can grant or remove administrator status. Public registration never creates
  privileged accounts; existing admins retain CMS access but cannot assign roles.
- Account verification, operator-attested recovery, privileged MFA, encrypted
  backups, and reminder emails in Pacific time are shipped security gates.
- Every privileged account action is written to a permanent accountability
  log that the superuser reviews in the admin area; unaudited privileged
  actions cannot happen.

Confirmed technical constraints:

- Frontend: Next.js and TypeScript.
- Backend: Go.
- Data backend: SQLite for the MVP.
- Docker Compose orchestration.
- Freeware/open-source utilities where practical; no paid utilities.
- OWASP-oriented security controls and abuse/rate-limit protection.

Decided implementation facts:

- Reminder emails are sent three days before an event and on the morning of
  the event, using America/Los_Angeles time.
- Event and content images are site-hosted uploads. External image URLs are
  rejected so reading an event does not disclose visitor IP addresses to
  third parties.
- When email delivery is disabled, identity verification and recovery use the
  documented operator-attested flow. An unverified email address is never
  silently treated as owned.
- Production deployment targets a VPS running Docker Compose. A separate
  VPS-wide public Caddy terminates TLS and routes to this application's
  secondary internal Caddy upstream over a dedicated Docker edge network.

Still undecided operationally:

- Exact VPS/provider, public domain, and SMTP relay/provider.
- Total uploaded-image growth policy: per-user/per-site quotas, retention or
  pruning rules, or operator-monitored growth. Until decided, uploaded images
  have per-file validation and size limits but no enforced total quota, and
  their growth also enlarges encrypted backups.

## Brand Commitments

- Product name: **Lets Meet & Eat**.
- Use the supplied green/purple Lets Meet & Eat logo as the source brand reference; the public header uses a crisp typographic interpretation so the name remains legible and professional.
- Use the Sun City Shadow Hills logo respectfully as community identity, pulled from `https://www.scshca.com/`.
- The visual direction may borrow familiar mainstream social-product usability patterns, but it is not a Facebook clone and must not use Facebook brand assets.
- The interface must feel simple, trustworthy, and senior-friendly rather than clever or dense.

## Evidence on Hand

- Supplied Lets Meet & Eat logo: `assets/lets-meet-eat-logo.png`.
- Sun City Shadow Hills logo copy: `assets/sun-city-shadow-hills-logo.png`.
- Original MVP megaplan: `docs/megaplan.md`.
- Security release-gate plan: `docs/security-megaplan.md`.
- Implementation and verification proof: `docs/phase-1-proof.md` through
  `docs/phase-5-proof.md`, `docs/security-p1-proof.md` and
  `docs/security-p3-proof.md` through `docs/security-p5-proof.md`, plus
  browser screenshots under `docs/screenshots/`.
- Final post-remediation launch review: `docs/launch-readiness-proof.md`.
- No user research, testimonials, traction, partnerships, or endorsements are
  claimed. Demonstration content must be labeled synthetic and must not be
  presented as real resident activity.

## Product Principles

- Make event logistics impossible to miss.
- Use large, readable, plain-language interface copy.
- Prefer familiar patterns over experimental navigation.
- Keep administration simple enough for non-technical volunteers.
- Design for trust when people join real-world meals.
- Keep capacity, signup count, and availability accurate.
