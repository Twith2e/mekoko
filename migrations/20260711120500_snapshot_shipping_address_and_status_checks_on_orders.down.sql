-- Reverse of the up migration, in opposite order.

ALTER TABLE orders
    DROP CONSTRAINT chk_orders_delivery_status,
    DROP CONSTRAINT chk_orders_payment_status;

ALTER TABLE orders
    DROP COLUMN country,
    DROP COLUMN postal_code,
    DROP COLUMN state,
    DROP COLUMN city,
    DROP COLUMN address_line2,
    DROP COLUMN address_line1,
    DROP COLUMN phone,
    DROP COLUMN recipient_name;

-- Restore the original shipping_address_id foreign key.
ALTER TABLE orders
    ADD COLUMN shipping_address_id BIGINT NOT NULL,
    ADD CONSTRAINT fk_shipping_address
        FOREIGN KEY (shipping_address_id) REFERENCES shipping_addresses(id);

ALTER TABLE orders
    ALTER COLUMN updated_at DROP DEFAULT;
