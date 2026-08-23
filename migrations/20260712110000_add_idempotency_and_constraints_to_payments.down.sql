ALTER TABLE payments
    DROP CONSTRAINT chk_payments_status,
    DROP CONSTRAINT payments_provider_reference_unique,
    DROP CONSTRAINT payments_order_idempotency_key_unique;

ALTER TABLE payments
    DROP COLUMN authorization_url,
    DROP COLUMN idempotency_key;
