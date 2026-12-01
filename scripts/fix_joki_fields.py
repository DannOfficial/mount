#!/usr/bin/env python3
"""Fix joki akun products: clean login select + User ID/Zone ID for cek akun."""
import json, sqlite3

DB = "/home/z/my-project/mount-store/storage/mount_store.db"

FIELDS = [
    {"name": "id", "label": "Data Akun", "type": "text",
     "placeholder": "Email / Username / Nomor HP Moonton", "required": True},
    {"name": "other_id", "label": "Password Akun", "type": "password",
     "placeholder": "Password akun game", "required": True},
    {"name": "more_id", "label": "Login Via", "type": "select",
     "placeholder": "Pilih metode login", "required": True,
     "options": [
         {"value": "Moonton", "label": "Moonton"},
         {"value": "Google", "label": "Google"},
         {"value": "Facebook", "label": "Facebook"},
         {"value": "VK", "label": "VK"},
         {"value": "Twitter", "label": "Twitter"},
         {"value": "Apple ID", "label": "Apple ID"},
     ]},
    {"name": "user_id", "label": "User ID (In-Game)", "type": "number",
     "placeholder": "User ID Mobile Legends, contoh 12345678", "required": True},
    {"name": "zone_id", "label": "Zone ID", "type": "number",
     "placeholder": "Zone ID, contoh 1234", "required": True},
]

raw = json.dumps(FIELDS, ensure_ascii=False)

con = sqlite3.connect(DB)
cur = con.cursor()
cur.execute(
    "UPDATE products SET required_fields = ?, updated_at = datetime('now') "
    "WHERE lower(brand_slug) LIKE 'joki%' OR lower(brand) LIKE '%joki%'"
    " OR lower(name) LIKE '%joki%'",
    (raw,),
)
updated = cur.rowcount
con.commit()

# verify
for slug, fields in cur.execute(
    "SELECT brand_slug, required_fields FROM products WHERE lower(brand_slug) LIKE 'joki%' GROUP BY brand_slug"
).fetchall():
    parsed = json.loads(fields)
    names = [(f["name"], f["label"]) for f in parsed]
    print(slug, "=>", names)

# group_name sanity: keep denomination grouping intact
print()
print("updated products:", updated)
sample = cur.execute(
    "SELECT name, group_name, selling_price FROM products WHERE brand_slug='joki-rank-mlbb' ORDER BY selling_price LIMIT 3"
).fetchall()
print("sample rows:", sample)
con.close()
