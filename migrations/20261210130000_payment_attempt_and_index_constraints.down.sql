ALTER TABLE order_items
    DROP CONSTRAINT IF EXISTS chk_order_items_quantity_positive;

DROP INDEX IF EXISTS idx_orders_user_id_ordered_at;
DROP INDEX IF EXISTS idx_payments_pending_created_at;
DROP INDEX IF EXISTS payments_one_pending_per_order;
