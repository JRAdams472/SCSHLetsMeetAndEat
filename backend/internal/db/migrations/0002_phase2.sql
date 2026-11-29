-- 0002_phase2.sql — phase 2 authentication and API support.

ALTER TABLE sessions ADD COLUMN csrf_token TEXT NOT NULL DEFAULT '';

-- Prevent duplicate confirmed signups by the same user for the same event.
-- Guest signups without a user_id are intentionally outside this partial index.
CREATE UNIQUE INDEX IF NOT EXISTS idx_event_signups_unique_user_event
    ON event_signups (event_id, user_id)
    WHERE user_id IS NOT NULL AND status != 'cancelled';

-- Link queued reminder jobs to their source event/signup so later cancellation
-- and event deletion can clean up pending deliveries reliably.
ALTER TABLE email_jobs ADD COLUMN event_id INTEGER REFERENCES events (id) ON DELETE CASCADE;
ALTER TABLE email_jobs ADD COLUMN signup_id INTEGER REFERENCES event_signups (id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS idx_email_jobs_signup_status ON email_jobs (signup_id, status);
