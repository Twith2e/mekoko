-- At most one open payment attempt per order: a second tab or double-click
-- gets the existing attempt back instead of opening a second Paystack charge.
-- Fails if an order already has more than one pending payment; close the
-- extras first:
--   SELECT order_id, COUNT(*) FROM payments WHERE status = 'pending' GROUP BY order_id HAVING COUNT(*) > 1;
CREATE UNIQUE INDEX payments_one_pending_per_order
    ON payments (order_id)
    WHERE status = 'pending';

-- Reconciliation scans pending payments by age.
CREATE INDEX idx_payments_pending_created_at
    ON payments (created_at)
    WHERE status = 'pending';

-- "My orders" lists a user's orders newest first.
CREATE INDEX idx_orders_user_id_ordered_at
    ON orders (user_id, ordered_at DESC);

ALTER TABLE order_items
    ADD CONSTRAINT chk_order_items_quantity_positive CHECK (quantity > 0);
