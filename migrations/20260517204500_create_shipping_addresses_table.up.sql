-- create_orders_table (20260517204513) has a foreign key to
-- shipping_addresses, but no migration created that table, so a fresh
-- database failed at that step. This creates it for fresh databases only:
-- databases already past this version never run it. Orders stopped using
-- the table in 20260711120500 (the address is now copied onto the order).
CREATE TABLE IF NOT EXISTS shipping_addresses (
    id BIGSERIAL PRIMARY KEY
);
