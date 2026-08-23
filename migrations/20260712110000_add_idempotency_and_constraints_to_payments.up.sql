-- Support idempotent checkout initialization (same idempotency_key replayed
-- returns the existing attempt instead of creating a duplicate) and idempotent
-- finalization (provider_reference is unique, so FinalizePayment's conditional
-- UPDATE has exactly one row to target).
ALTER TABLE payments
    ADD COLUMN idempotency_key   TEXT NOT NULL,
    ADD COLUMN authorization_url TEXT;

ALTER TABLE payments
    ADD CONSTRAINT payments_order_idempotency_key_unique UNIQUE (order_id, idempotency_key),
    ADD CONSTRAINT payments_provider_reference_unique UNIQUE (provider_reference),
    ADD CONSTRAINT chk_payments_status CHECK (status IN ('pending', 'success', 'failed'));
