DROP INDEX IF EXISTS idx_outgoing_emails_due;

ALTER TABLE outgoing_emails
    DROP COLUMN IF EXISTS next_attempt_at,
    DROP COLUMN IF EXISTS dedupe_key,
    DROP COLUMN IF EXISTS kind;
