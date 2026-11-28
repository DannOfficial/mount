-- 0013: brand grouping for product denominations (webtopup-style catalog).
-- Products of the same brand_slug share one brand detail page; group_name
-- labels the denomination group (e.g. "Top Up", "Starlight", "Weekly Promo").

ALTER TABLE products ADD COLUMN brand_slug TEXT NOT NULL DEFAULT '';
ALTER TABLE products ADD COLUMN group_name TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_products_brand_slug ON products(brand_slug, visible, status);
