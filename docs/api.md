# MeetAndEat API

Versioned JSON API served by the Go backend under `/api/v1`.

## Authentication

Authentication uses an opaque, expiring session stored server-side. The browser
receives the raw session token only in an `HttpOnly` cookie named
`meetandeat_session`; the database stores its SHA-256 hash.

Every authenticated mutation must also send the session's CSRF token in the
`X-CSRF-Token` header. Registration and login responses return the token as
`csrf_token`; `GET /auth/me` returns it for the current session.

### Auth endpoints

| Method | Path | Access | Purpose |
| --- | --- | --- | --- |
| POST | `/api/v1/auth/register` | anonymous | Create an account and sign in |
| POST | `/api/v1/auth/login` | anonymous | Sign in with email/password |
| POST | `/api/v1/auth/logout` | member/admin | Delete the current session |
| GET | `/api/v1/auth/me` | member/admin | Return current user/session state |

Register/login body:

```json
{
  "email": "resident@example.com",
  "password": "at-least-ten-characters",
  "display_name": "Resident Name"
}
```

Login omits `display_name`. Passwords must be 10 to 72 bytes. Registration
always creates an ordinary member — there is no way to gain a privileged role
through any public endpoint. Administrators are appointed by the superuser;
the first superuser is provisioned offline (see `docs/operations.md`).

## Public events

| Method | Path | Access | Purpose |
| --- | --- | --- | --- |
| GET | `/api/v1/events` | public | List live published events |
| GET | `/api/v1/events/{id}` | public | Read one live published event |
| POST | `/api/v1/events/{id}/signups` | member/admin | Sign up with a party size of 1-4 |
| DELETE | `/api/v1/signups/{id}` | owner/admin | Cancel a signup |

Public event queries only include rows where `published` is true and
`publish_at` is null or already in the past. Future-scheduled events remain
hidden from public list/detail responses.

Signup body:

```json
{
  "party_size": 2,
  "notes": "Please seat us near the entrance"
}
```

The database transaction counts confirmed seats and rejects a signup that
would exceed capacity. Confirmed seats are the sum of `party_size`; capacity is
not simply a count of signup rows. Duplicate active signups by the same user
for the same event are rejected.

## Admin events

All admin endpoints require an authenticated user with role `admin` and CSRF
for mutations.

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/api/v1/admin/events` | List draft, scheduled, and live events |
| POST | `/api/v1/admin/events` | Create an event |
| GET | `/api/v1/admin/events/{id}` | Read one event |
| PUT | `/api/v1/admin/events/{id}` | Replace editable event fields |
| DELETE | `/api/v1/admin/events/{id}` | Delete an event |
| GET | `/api/v1/admin/events/{id}/signups` | List signups and party sizes |

Event create/update body:

```json
{
  "title": "December Dinner",
  "banner_image": "/uploads/dinner-photo.jpg",
  "event_date": "2099-12-24",
  "start_time": "18:00",
  "end_time": "21:00",
  "description_md": "## Menu\nA safe [link](https://example.com).",
  "location": "Clubhouse",
  "host_name": "Jane Host",
  "host_contact": "jane@example.com",
  "capacity": 40,
  "published": true,
  "publish_at": "2099-12-01T09:00:00Z"
}
```

`banner_image` must be a site-relative path such as `/uploads/dinner-photo.jpg`,
returned by the image upload endpoint; empty means no banner. External URLs are
rejected because the Content-Security-Policy only permits images from the
site's own origin, so they could never render. Markdown is rendered with goldmark
and sanitized with bluemonday before storage. Raw HTML and scripts are removed;
Markdown links and images are preserved when safe.

Event responses include `signup_count`, `spots_remaining`, and
`publication_state` (`draft`, `scheduled`, or `live`).

## Admin users

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/api/v1/admin/users` | List users |
| PATCH | `/api/v1/admin/users/{id}` | Disable or enable a user |
| POST | `/api/v1/admin/users/{id}/role` | superuser | Appoint (`role=admin`, requires `attestation_method`) or remove (`role=member`) administrators. Revokes all sessions of the affected account. |

Update body:

```json
{ "disabled": true }
```

Disabling a user deletes their sessions. Existing sessions are also checked on
every request, so a disabled account cannot continue using the API. Admins
cannot disable their own account through the API.

## CMS content

| Method | Path | Access | Purpose |
| --- | --- | --- | --- |
| GET | `/api/v1/content/{key}` | public | Read a content block |
| GET | `/api/v1/admin/content` | admin | List content blocks |
| PUT | `/api/v1/admin/content/{key}` | admin | Create/update a Markdown content block |

Content update body:

```json
{ "content_md": "Welcome to **Lets Meet & Eat**." }
```

Content Markdown is rendered and sanitized before storage, with the same
link/image protections as event descriptions.

## Email job foundation

| Method | Path | Access | Purpose |
| --- | --- | --- | --- |
| GET | `/api/v1/admin/email-jobs?status=pending` | admin | Inspect queued email jobs |

Successful event signups queue reminder jobs for supported future reminder
times. Jobs are linked to their event and signup. Cancelling a signup removes
its pending reminder jobs while preserving already-sent audit rows; deleting an
event cascades its queued jobs. Phase 2 only establishes queueing and
inspection; SMTP sending and the background worker are Phase 5 scope.

## Error shape

Errors use a consistent JSON object:

```json
{
  "error": {
    "code": "event_full",
    "message": "this event has reached its capacity"
  }
}
```

Common codes include `invalid_json`, `invalid_event`, `unauthenticated`,
`forbidden`, `invalid_csrf`, `not_found`, `duplicate_email`,
`duplicate_signup`, `event_full`, and `account_disabled`.
