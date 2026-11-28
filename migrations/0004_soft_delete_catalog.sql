ALTER TABLE categories ADD COLUMN deleted_at datetime;
CREATE INDEX idx_categories_deleted_at ON categories(deleted_at);

ALTER TABLE products ADD COLUMN deleted_at datetime;
CREATE INDEX idx_products_deleted_at ON products(deleted_at);
