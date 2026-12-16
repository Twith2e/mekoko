-- An admin can cancel an order. cancelled_at marks that it was cancelled on
-- purpose, not expired, so a payment that arrives later is refunded rather
-- than reviving the order.
ALTER TABLE orders
    ADD COLUMN cancelled_at  TIMESTAMPTZ,
    ADD COLUMN cancel_reason TEXT;

-- One row per refund sent (or to be sent) to Paystack. Refunds are always
-- for the whole payment, so a payment has at most one.
--
-- status:
--   requested        recorded, not yet accepted by Paystack
--   pending          Paystack accepted it and is processing it
--   processed        the money has gone back to the customer
--   failed           Paystack refused or failed it; an admin can retry
--   needs_attention  Paystack needs the customer's bank details; finish it
--                    in the Paystack dashboard
CREATE TABLE refunds (
    id                 BIGSERIAL PRIMARY KEY,
    public_id          TEXT NOT NULL UNIQUE,
    order_id           BIGINT NOT NULL REFERENCES orders(id),
    payment_id         BIGINT NOT NULL REFERENCES payments(id),
    amount             BIGINT NOT NULL CHECK (amount > 0),
    currency           TEXT NOT NULL,
    status             TEXT NOT NULL DEFAULT 'requested'
        CHECK (status IN ('requested', 'pending', 'processed', 'failed', 'needs_attention')),
    reason             TEXT NOT NULL,
    provider_refund_id BIGINT UNIQUE,
    last_error         TEXT,
    attempted_at       TIMESTAMPTZ,
    processed_at       TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT refunds_one_per_payment UNIQUE (payment_id)
);

CREATE INDEX idx_refunds_order_id ON refunds (order_id);

-- The refund job looks for refunds still waiting on Paystack.
CREATE INDEX idx_refunds_open ON refunds (updated_at)
    WHERE status IN ('requested', 'pending', 'needs_attention');
