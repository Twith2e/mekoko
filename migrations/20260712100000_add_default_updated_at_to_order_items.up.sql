-- order_items.updated_at was NOT NULL with no default, so inserts that don't
-- set it explicitly were rejected. Give it a default like created_at already
-- has (and like orders.updated_at got in 20260711120500).
ALTER TABLE order_items
    ALTER COLUMN updated_at SET DEFAULT NOW();
