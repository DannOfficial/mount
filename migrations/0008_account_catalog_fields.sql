ALTER TABLE users ADD COLUMN phone TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN terms_accepted_at DATETIME;
CREATE INDEX idx_users_phone ON users(phone);

ALTER TABLE products ADD COLUMN brand TEXT NOT NULL DEFAULT '';
ALTER TABLE products ADD COLUMN supplier_type TEXT NOT NULL DEFAULT '';
CREATE INDEX idx_products_brand ON products(brand);
