-- NOTE: 20260514220832 already adds these columns. Kept because it may
-- already be recorded in other environments; IF NOT EXISTS makes a fresh
-- replay a no-op instead of failing on columns that already exist.
ALTER TABLE product_variants
ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ DEFAULT NOW(),
ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ;
