-- Finalize the orders schema:
--   1. Give updated_at a default so inserts don't have to set it explicitly.
--   2. Drop the reference to a mutable address row and snapshot the shipping
--      address onto the order itself (an order is an immutable historical
--      record; where it shipped must not change if the user later edits or
--      deletes a saved address).
--   3. Constrain the status columns to their known values.

ALTER TABLE orders
    ALTER COLUMN updated_at SET DEFAULT NOW();

-- Dropping the column also drops the fk_shipping_address constraint that
-- depends on it.
ALTER TABLE orders
    DROP COLUMN shipping_address_id;

-- Shipping address snapshot: copied at checkout, never updated afterwards.
ALTER TABLE orders
    ADD COLUMN recipient_name TEXT NOT NULL,
    ADD COLUMN phone          TEXT NOT NULL,
    ADD COLUMN address_line1  TEXT NOT NULL,
    ADD COLUMN address_line2  TEXT,
    ADD COLUMN city           TEXT NOT NULL,
    ADD COLUMN state          TEXT NOT NULL,
    ADD COLUMN postal_code    TEXT NOT NULL,
    ADD COLUMN country        TEXT NOT NULL;

ALTER TABLE orders
    ADD CONSTRAINT chk_orders_payment_status
        CHECK (payment_status IN ('pending', 'failed', 'success')),
    ADD CONSTRAINT chk_orders_delivery_status
        CHECK (delivery_status IN ('stitching', 'yarn_ready', 'in_transit', 'delivered', 'cancelled', 'tangled'));
