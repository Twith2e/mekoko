-- Unpaid orders hold stock only until they expire; the expiry job then
-- cancels them and puts the stock back. stock_released_at records that the
-- stock went back, so a payment that arrives late knows it must take it again.
ALTER TABLE orders
    ADD COLUMN stock_released_at TIMESTAMPTZ;

-- Last line of defence against overselling: whatever the application does,
-- stock can never go negative.
ALTER TABLE product_variants
    ADD CONSTRAINT chk_product_variants_stock_non_negative CHECK (stock_quantity >= 0);

-- The expiry job scans pending orders by age.
CREATE INDEX idx_orders_pending_ordered_at
    ON orders (ordered_at)
    WHERE payment_status = 'pending';

-- Releasing and re-reserving stock read an order's items by order_id.
CREATE INDEX idx_order_items_order_id ON order_items (order_id);
