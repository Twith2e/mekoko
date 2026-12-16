-- Cart rows written before prices moved to kobo still hold naira, so the API
-- (which divides by 100) shows ₦55,000 as ₦550. Convert only the rows whose
-- stored price times 100 is exactly the variant's current price in kobo, so
-- rows already in kobo are left alone.
UPDATE cart_items ci
SET unit_price_at_selection = ci.unit_price_at_selection * 100
FROM product_variants v
JOIN products p ON p.id = v.product_id
WHERE v.id = ci.variant_id
  AND ci.unit_price_at_selection * 100 = p.base_price * (100 - p.discount_percentage) / 100;
