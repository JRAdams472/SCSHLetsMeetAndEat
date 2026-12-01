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

Confirmed capability direction:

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

Undecided product facts:

- Production hosting and SMTP provider.
- Exact email reminder schedule.
- Whether images are primarily uploaded files, external URLs, or both.
- Exact SMTP-off account verification and recovery procedure (must never
  silently treat an unverified email address as owned).

## Brand Commitments

- Product name: **Lets Meet & Eat**.
- Use the supplied green/purple Lets Meet & Eat logo as a primary brand asset.
- Use the Sun City Shadow Hills logo respectfully as community identity, pulled from `https://www.scshca.com/`.
- The visual direction may borrow familiar mainstream social-product usability patterns, but it is not a Facebook clone and must not use Facebook brand assets.
- The interface must feel simple, trustworthy, and senior-friendly rather than clever or dense.

## Evidence on Hand

- Supplied Lets Meet & Eat logo: `assets/lets-meet-eat-logo.png`.
- Sun City Shadow Hills logo copy: `assets/sun-city-shadow-hills-logo.png`.
- Megaplan: `docs/megaplan.md`.
- No implementation, user research, testimonials, event content, or proof assets exist yet. Future work must label demonstration content as synthetic and must not fabricate claims, users, traction, partnerships, or endorsements.

## Product Principles

- Make event logistics impossible to miss.
- Use large, readable, plain-language interface copy.
- Prefer familiar patterns over experimental navigation.
- Keep administration simple enough for non-technical volunteers.
- Design for trust when people join real-world meals.
- Keep capacity, signup count, and availability accurate.
