-- 0001_init.sql — initial schema foundation for the MeetAndEat backend.
-- This schema anticipates later phases (auth, events with scheduled
-- publication, signups with capacity counting, CMS content, email queue)
-- while remaining minimal and clean for phase 1.

-- Users of the site: club members, hosts and administrators.
CREATE TABLE users (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    email         TEXT    NOT NULL UNIQUE,
    password_hash TEXT,                           -- nullable so email-link sign-in remains possible
    display_name  TEXT    NOT NULL,
    role          TEXT    NOT NULL DEFAULT 'member'
                          CHECK (role IN ('member', 'host', 'admin')),
    disabled      INTEGER NOT NULL DEFAULT 0,       -- boolean: admin-disabled account
    email_verified_at DATETIME,
    created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Login sessions for cookie/token-based auth.
CREATE TABLE sessions (
    id         TEXT     PRIMARY KEY, -- opaque session token
    user_id    INTEGER  NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at DATETIME NOT NULL,
    ip_address TEXT,
    user_agent TEXT
);

CREATE INDEX idx_sessions_user_id ON sessions (user_id);
CREATE INDEX idx_sessions_expires_at ON sessions (expires_at);

-- Single-use email login tokens for passwordless sign-in. Keeping this
-- alongside nullable password_hash lets phase 2 choose either or both email
-- sign-in mechanisms without another foundational schema reshape.
CREATE TABLE email_login_tokens (
    id         INTEGER  PRIMARY KEY AUTOINCREMENT,
    user_id    INTEGER  NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash TEXT     NOT NULL UNIQUE,
    expires_at DATETIME NOT NULL,
    consumed_at DATETIME,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_email_login_tokens_user_id ON email_login_tokens (user_id);
CREATE INDEX idx_email_login_tokens_expires_at ON email_login_tokens (expires_at);

-- Club events (dinners, lunches, themed meals).
CREATE TABLE events (
    id               INTEGER  PRIMARY KEY AUTOINCREMENT,
    title            TEXT     NOT NULL,
    banner_image     TEXT,                      -- path/URL to optional banner image
    event_date       DATE     NOT NULL,
    start_time       TEXT,                      -- local start time, e.g. "18:00"
    end_time         TEXT,                      -- local end time, e.g. "21:00"
    description_md   TEXT,                      -- markdown source authored by hosts
    description_html TEXT,                      -- sanitized rendered HTML
    location         TEXT,
    host_name        TEXT,
    host_contact     TEXT,                      -- email/phone of the host or organizer
    capacity         INTEGER  NOT NULL CHECK (capacity > 0),
    published        INTEGER  NOT NULL DEFAULT 0,  -- boolean: visible on the site
    publish_at       DATETIME,                  -- nullable: scheduled future publication
    created_at       DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at       DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_events_event_date ON events (event_date);
CREATE INDEX idx_events_published ON events (published, publish_at);

-- Signups for events. party_size counts toward capacity; status supports
-- confirmed/waitlist/cancelled flows so capacity queries can sum
-- party_size WHERE status = 'confirmed'.
CREATE TABLE event_signups (
    id         INTEGER  PRIMARY KEY AUTOINCREMENT,
    event_id   INTEGER  NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    user_id    INTEGER  REFERENCES users (id) ON DELETE SET NULL,
    guest_name TEXT,                            -- display name for non-user guests
    party_size INTEGER  NOT NULL DEFAULT 1 CHECK (party_size BETWEEN 1 AND 4),
    status     TEXT     NOT NULL DEFAULT 'confirmed'
                        CHECK (status IN ('confirmed', 'waitlist', 'cancelled')),
    notes      TEXT,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_event_signups_event_status ON event_signups (event_id, status);
CREATE INDEX idx_event_signups_user_id ON event_signups (user_id);

-- CMS-style editable site content blocks (homepage text, about page, etc).
CREATE TABLE site_content (
    id           INTEGER  PRIMARY KEY AUTOINCREMENT,
    content_key  TEXT     NOT NULL UNIQUE,      -- e.g. "home.hero", "about.body"
    content_md   TEXT,                          -- markdown source
    content_html TEXT,                          -- sanitized rendered HTML
    updated_by   INTEGER  REFERENCES users (id) ON DELETE SET NULL,
    created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Outbound email job queue (signup confirmations, reminders, etc).
CREATE TABLE email_jobs (
    id           INTEGER  PRIMARY KEY AUTOINCREMENT,
    to_address   TEXT     NOT NULL,
    subject      TEXT     NOT NULL,
    body         TEXT     NOT NULL,
    status       TEXT     NOT NULL DEFAULT 'pending'
                          CHECK (status IN ('pending', 'sent', 'failed')),
    attempts     INTEGER  NOT NULL DEFAULT 0,
    scheduled_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    sent_at      DATETIME,
    last_error   TEXT,
    created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_email_jobs_status_scheduled ON email_jobs (status, scheduled_at);
