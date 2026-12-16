-- Turns outgoing_emails into a queue the email worker sends from, with
-- retries and exponential backoff.
--
-- kind:            what the email is about (order_cancelled, ...). Only rows
--                  with a kind are sent by the worker; older rows (password
--                  resets, sent directly by the auth module) are left alone.
-- dedupe_key:      one email per event, so a repeated webhook or retry can't
--                  send the same email twice.
-- next_attempt_at: when the worker should next try to send it. While a
--                  worker is sending, it is pushed a few minutes ahead as a
--                  lease, so another worker doesn't send it at the same time.
-- retry_count:     the number of attempts made so far.
ALTER TABLE outgoing_emails
    ADD COLUMN kind            TEXT,
    ADD COLUMN dedupe_key      TEXT UNIQUE,
    ADD COLUMN next_attempt_at TIMESTAMPTZ;

CREATE INDEX idx_outgoing_emails_due
    ON outgoing_emails (next_attempt_at)
    WHERE status = 'pending' AND kind IS NOT NULL;
