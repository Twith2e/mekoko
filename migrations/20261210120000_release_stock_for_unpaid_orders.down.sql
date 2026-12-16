DROP INDEX IF EXISTS idx_order_items_order_id;
DROP INDEX IF EXISTS idx_orders_pending_ordered_at;

ALTER TABLE product_variants
    DROP CONSTRAINT IF EXISTS chk_product_variants_stock_non_negative;

ALTER TABLE orders
    DROP COLUMN IF EXISTS stock_released_at;
