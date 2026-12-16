-- Products and variants are archived, never deleted: order_items point at
-- them, and past orders must keep showing what was bought. An inactive
-- product or variant is hidden from the shop and cannot be added to a cart
-- or ordered, but admins still see it.
ALTER TABLE products
    ADD COLUMN is_active BOOLEAN NOT NULL DEFAULT TRUE;

ALTER TABLE product_variants
    ADD COLUMN is_active BOOLEAN NOT NULL DEFAULT TRUE;

ALTER TABLE products
    ALTER COLUMN updated_at SET DEFAULT NOW();

ALTER TABLE product_variants
    ALTER COLUMN updated_at SET DEFAULT NOW();

-- Admin order lists filter by status and sort by date.
CREATE INDEX idx_orders_payment_status_ordered_at
    ON orders (payment_status, ordered_at DESC);
