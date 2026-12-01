#!/usr/bin/env python3
"""Convert captured API responses into scraper/import formats + build slug list."""
import json, os

API = "/home/z/my-project/data/miracle_api"
DATA = "/home/z/my-project/data/miracle_data"

# 1. kategori capture -> v3_user_kategori.json (response body)
kat_cap = json.load(open(os.path.join(API, "cap_https:__a-api.miraclegaming.store_v3_user_kategori.json")))
body = kat_cap["data"]  # {msg/status, data: [...]}
with open(os.path.join(API, "v3_user_kategori.json"), "w") as f:
    json.dump(body, f, ensure_ascii=False)

groups = body.get("data", [])
slugs = []
brands = 0
for g in groups:
    for k in g.get("kategori", []):
        if k.get("slug"):
            slugs.append(k["slug"])
            brands += 1
print(f"kategori groups: {len(groups)} brands: {brands}")
print("sections:", [g.get("jenis") for g in groups])

# 2. slugs file for scraper
with open("/tmp/miracle_slugs.json", "w") as f:
    json.dump(slugs, f)
print("slugs saved:", len(slugs))

# 3. produk capture -> produk_all.json {slug: body}
prod_cap = json.load(open(os.path.join(API, "cap_https:__a-api.miraclegaming.store_v3_user_produk.json")))
prod_body = prod_cap["data"]
pdata = prod_body.get("data", {})
slug = pdata.get("slug") or "mobile-legends"
print("captured produk slug:", slug, "nama:", pdata.get("nama"))
produk_all = {slug: prod_body}
db_path = os.path.join(DATA, "produk_all.json")
if os.path.exists(db_path):
    old = json.load(open(db_path))
    old[slug] = prod_body
    produk_all = old
with open(db_path, "w") as f:
    json.dump(produk_all, f, ensure_ascii=False)
print("produk_all.json seeded with", len(produk_all), "brand(s)")
