DROP INDEX IF EXISTS idx_orders_payment_status_ordered_at;

ALTER TABLE product_variants
    ALTER COLUMN updated_at DROP DEFAULT;

ALTER TABLE products
    ALTER COLUMN updated_at DROP DEFAULT;

ALTER TABLE product_variants
    DROP COLUMN is_active;

ALTER TABLE products
    DROP COLUMN is_active;
