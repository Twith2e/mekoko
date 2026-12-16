-- Leaves the table: databases created before this migration existed have
-- their own shipping_addresses table, which this must not drop.
SELECT 1;
