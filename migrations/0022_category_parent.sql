-- 0022: kategori bertingkat (parent). Tanpa REFERENCES inline karena SQLite
-- melarang ADD COLUMN dengan REFERENCES + default non-NULL; integritas induk
-- divalidasi di service layer (SaveCategory).
ALTER TABLE categories ADD COLUMN parent_id TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_categories_parent ON categories(parent_id);
