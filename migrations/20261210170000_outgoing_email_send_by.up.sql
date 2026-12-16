-- An email that is pointless after a moment, like a password reset link
-- that expires, is given up on rather than sent late.
ALTER TABLE outgoing_emails
    ADD COLUMN IF NOT EXISTS send_by TIMESTAMPTZ;
