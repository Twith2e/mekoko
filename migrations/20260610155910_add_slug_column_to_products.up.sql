-- NOTE: 20260610153740 already adds this column. Kept because it may
-- already be recorded in other environments; IF NOT EXISTS makes a fresh
-- replay a no-op instead of failing on a column that already exists.
ALTER TABLE products
ADD COLUMN IF NOT EXISTS slug TEXT;
