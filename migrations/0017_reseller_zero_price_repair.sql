-- Repair the reseller default price on deployments whose embedded seed already
-- recorded migration 0016 before the setting was corrected.
-- Preserve any deliberate admin price; only replace the old Rp100,000 default.
UPDATE settings
SET value = '0'
WHERE key = 'reseller_plan_price'
  AND TRIM(value, '"') IN ('100000', '100000.0');

-- Keep the special catalog product synchronized with the configured setting.
UPDATE products
SET selling_price = CAST(
  COALESCE(
    (SELECT TRIM(value, '"') FROM settings WHERE key = 'reseller_plan_price' LIMIT 1),
    '0'
  ) AS INTEGER
)
WHERE id = 'reseller-plan-product'
  AND product_type = 'reseller_plan';
