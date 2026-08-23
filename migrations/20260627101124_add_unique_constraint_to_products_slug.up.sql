-- NOTE: products_slug_unique is already created by
-- 20260610160034_add_uniqueness_constraint_to_slug_on_products. This migration
-- is a duplicate that predates that realization; it is kept (rather than
-- deleted) because it may already be recorded in other environments. Made
-- idempotent so a fresh replay is a no-op instead of failing on a constraint
-- that already exists.
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'products_slug_unique'
    ) THEN
        ALTER TABLE products ADD CONSTRAINT products_slug_unique UNIQUE (slug);
    END IF;
END$$;
