#!/usr/bin/env python3
"""Import full catalog into mount-store database (v2 — pasca sandbox reset).

Sources (all real data, no mock):
1. miraclegaming.store  — 399 brands / ~5100 denominations (scraped JSON)
2. DigiFlazz price-list — prepaid products via official API (supplier #2)

Also seeds: categories, suppliers, payment methods (QRIS/DANA/dll + fee),
payment_provider=local, real vouchers, banners.
"""
import json, os, re, sqlite3, uuid
from datetime import datetime

DB = "/home/z/my-project/mount-store/storage/mount_store.db"
BRANDS_DIR = "/home/z/my-project/mount-store/web/static/images/brands"
PRODUK = json.load(open("/tmp/miracle_data/produk_all.json"))
KATEGORI = json.load(open("/tmp/miracle_api/v3_user_kategori.json"))
TRENDING = [t["slug"] for t in json.load(open("/tmp/miracle_api/v3_user_trending.json"))["data"]]
DIGIFLAZZ = json.load(open("/tmp/mgs/digiflazz_pricelist.json")).get("prepaid") or []

NOW = datetime.utcnow().strftime("%Y-%m-%d %H:%M:%S")
con = sqlite3.connect(DB)
cur = con.cursor()

# ---------- 1. Categories ----------
CATS = [
    ("game",         "Topup Games",   "game",         1),
    ("e-wallet",     "E-wallet",      "wallet",       2),
    ("pulsa-pln",    "Pulsa & PLN",   "bolt",         3),
    ("voucher",      "Voucher",       "ticket",       4),
    ("entertainment","Entertainment", "play",         5),
]
for cid, name, icon, sort in CATS:
    cur.execute("""INSERT INTO categories(id,name,slug,description,icon,sort_order,active,created_at,updated_at)
        VALUES(?,?,?,?,?,?,'1',?,?)
        ON CONFLICT(id) DO UPDATE SET name=excluded.name, slug=excluded.slug, icon=excluded.icon,
            sort_order=excluded.sort_order, active='1', updated_at=excluded.updated_at""",
        (cid, name, cid, "", icon, sort, NOW, NOW))
cur.execute("UPDATE categories SET icon='wallet' WHERE id='wallet-category'")
cur.execute("UPDATE categories SET icon='reseller' WHERE id='reseller-category'")

# ---------- helpers ----------
def image_path(slug):
    for ext in (".webp", ".png", ".gif", ".jpg"):
        p = os.path.join(BRANDS_DIR, slug + ext)
        if os.path.exists(p):
            return "/static/images/brands/" + slug + ext
    return ""

def form_fields(form):
    fields = []
    for f in form or []:
        ftype = f.get("type", "text")
        name = f.get("name", "")
        label = f.get("title", name)
        opts = [{"value": o, "label": o} if isinstance(o, str)
                else {"value": str(o.get("value", o.get("id"))), "label": o.get("label", o.get("text", ""))}
                for o in (f.get("options") or [])]
        entry = {"name": name, "label": label,
                 "type": "number" if ftype == "number" else "select" if opts else "text",
                 "placeholder": f.get("placeholder", label), "required": True}
        if opts:
            entry["options"] = opts
        fields.append(entry)
    return json.dumps(fields, ensure_ascii=False)

def section_of(slug):
    for sec in KATEGORI.get("data", []):
        for k in sec.get("kategori", []):
            if k["slug"] == slug:
                return sec["jenis"]
    return None

SKIP_SLUGS = {"daftar-jadi-reseller", "buat-web-top-up-game"}
VOUCHER_SLUGS = {"kode-redeem", "gift-skin-mobile-legends", "gift-starlight-card-mobile-legends",
                 "gift-item-mobile-legends", "gift-charisma-mobile-legends", "callback-skin"}

def category_for(slug, section):
    if section and "Pulsa" in section:
        return "pulsa-pln"
    if section and "Entertainment" in section:
        return "entertainment"
    if slug in VOUCHER_SLUGS or "voucher" in slug or "gift-" in slug:
        return "voucher"
    return "game"

def insert_product(*, code, name, slug, cat, image, fields, price, brand, brand_slug,
                   group_name, supplier_id, sku, featured=False, popular=False, capital=0):
    pid = str(uuid.uuid4())
    cur.execute("""INSERT OR IGNORE INTO products
        (id, code, name, slug, category_id, description, image_url, product_type, supplier_id,
         supplier_sku, capital_price, selling_price, stock, unlimited_stock, sold, status, visible,
         featured, popular, required_fields, brand, supplier_type, brand_slug, group_name, created_at, updated_at)
        VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)""",
        (pid, code[:80], name, slug, cat, "", image, "prepaid", supplier_id,
         sku[:120], capital, price, 0, 1, 0, "active", 1,
         1 if featured else 0, 1 if popular else 0, fields, brand, "", brand_slug, group_name, NOW, NOW))

# ---------- 2. Miracle products ----------
count_products = 0
for slug, payload in sorted(PRODUK.items()):
    if slug in SKIP_SLUGS:
        continue
    data = payload.get("data", {})
    if not data.get("nama"):
        continue
    section = section_of(slug)
    cat = category_for(slug, section)
    brand_name = data.get("nama") or slug.replace("-", " ").title()
    img = image_path(slug)
    req_fields = form_fields(data.get("form"))
    groups = data.get("produk") or []
    total_items = sum(len(g.get("items", [])) for g in groups)
    if total_items == 0:
        continue
    featured = slug in TRENDING[:8] or (section == "Popular Now🔥")
    popular = slug in TRENDING
    for group in groups:
        group_name = (group.get("jenis_layanan") or "Top Up").strip()
        for item in group.get("items", []):
            code = (item.get("id") or "").strip() or f"mc-{slug[:30]}"
            name = (item.get("layanan") or "").strip()
            try:
                price = int(float(item.get("harga") or 0))
            except (TypeError, ValueError):
                continue
            if not name or price < 100:
                continue
            item_slug = re.sub(r"[^a-z0-9-]+", "-", f"{slug[:60]}-{code}".lower()).strip("-")[:200]
            insert_product(code=f"mc-{code}"[:80], name=f"{brand_name} {name}" if brand_name.lower() not in name.lower() else name,
                           slug=item_slug, cat=cat, image=img, fields=req_fields, price=price,
                           brand=brand_name, brand_slug=slug, group_name=group_name,
                           supplier_id="miraclegaming", sku=code, featured=featured, popular=popular)
            count_products += 1

# ---------- 3. DigiFlazz products ----------
DF_BRAND = {
    "TELKOMSEL": ("telkomsel", "Telkomsel", "pulsa-pln", "phone"),
    "INDOSAT":   ("im3", "Indosat", "pulsa-pln", "phone"),
    "TRI":        ("tri", "Tri", "pulsa-pln", "phone"),
    "AXIS":       ("axis", "AXIS", "pulsa-pln", "phone"),
    "XL":         ("xl", "XL", "pulsa-pln", "phone"),
    "SMARTFREN":  ("smartfren", "Smartfren", "pulsa-pln", "phone"),
    "by.U":       ("byu", "by.U", "pulsa-pln", "phone"),
    "PLN":        ("pln", "PLN", "pulsa-pln", "meter"),
    "Pertamina Gas": ("pertamina-gas", "Pertamina Gas", "pulsa-pln", "meter"),
    "K-VISION dan GOL": ("k-vision", "K-Vision & GOL", "entertainment", "customer"),
    "DANA":       ("dana", "DANA", "e-wallet", "phone"),
    "OVO":        ("ovo", "OVO", "e-wallet", "phone"),
    "GO PAY":     ("gopay", "GoPay", "e-wallet", "phone"),
    "SHOPEE PAY": ("shopee-pay", "ShopeePay", "e-wallet", "phone"),
    "FREE FIRE":  ("free-fire", "Free Fire", "game", "ff"),
    "MOBILE LEGENDS": ("mobile-legends", "Mobile Legends", "game", "ml"),
}
PAY_IMG = {"dana": "/static/images/payments/dana.png", "ovo": "/static/images/payments/ovo.png",
           "gopay": "/static/images/payments/gopay.png", "shopee-pay": "/static/images/payments/shopeepay.png"}

def df_fields(kind):
    if kind == "phone":
        return json.dumps([{"name": "phone", "label": "Nomor HP Tujuan", "type": "tel",
                            "placeholder": "08xxxxxxxxxx", "required": True}], ensure_ascii=False)
    if kind == "meter":
        return json.dumps([{"name": "customer_no", "label": "Nomor Pelanggan / ID Meter", "type": "text",
                            "placeholder": "11123456789", "required": True}], ensure_ascii=False)
    if kind == "customer":
        return json.dumps([{"name": "customer_no", "label": "Nomor Kartu / ID Pelanggan", "type": "text",
                            "placeholder": "nomor kartu kamu", "required": True}], ensure_ascii=False)
    if kind == "ff":
        return json.dumps([{"name": "user_id", "label": "User ID", "type": "number",
                            "placeholder": "123456789", "required": True}], ensure_ascii=False)
    if kind == "ml":
        return json.dumps([{"name": "user_id", "label": "User ID", "type": "number",
                            "placeholder": "12345678", "required": True},
                           {"name": "server", "label": "Server / Zone ID", "type": "number",
                            "placeholder": "1234", "required": True}], ensure_ascii=False)
    return "[]"

df_count = 0
for item in DIGIFLAZZ:
    code = (item.get("buyer_sku_code") or "").strip()
    name = (item.get("product_name") or "").strip()
    brand_raw = item.get("brand", "")
    try:
        price = int(item.get("price") or 0)
    except (TypeError, ValueError):
        continue
    if not code or not name or price <= 0:
        continue
    if code == "danacek":
        continue
    brand_slug, brand_name, cat, kind = DF_BRAND.get(brand_raw, (None, None, None, None))
    if not brand_slug:
        continue
    img = image_path(brand_slug) or PAY_IMG.get(brand_slug, "")
    insert_product(code=f"df-{code}"[:80], name=name,
                   slug=re.sub(r"[^a-z0-9-]+", "-", f"df-{code}".lower()).strip("-")[:200],
                   cat=cat, image=img, fields=df_fields(kind), price=price,
                   brand=brand_name, brand_slug=brand_slug, group_name="Top Up",
                   supplier_id="digiflazz", sku=code, capital=price)
    df_count += 1

# ---------- 4. Suppliers ----------
cur.execute("""UPDATE suppliers SET enabled=1, status='active', base_url=?, last_sync_at=?, last_error='', updated_at=? WHERE id='miraclegaming'""",
            ("https://a-api.miraclegaming.store", NOW, NOW))
cur.execute("""UPDATE suppliers SET enabled=1, status='active', base_url=?, last_sync_at=?, last_error='', updated_at=? WHERE id='digiflazz'""",
            ("https://api.digiflazz.com/v1", NOW, NOW))

# ---------- 5. Payment provider: lokal (QRIS/DANA/VA dikelola admin) ----------
cur.execute("UPDATE settings SET value='\"kasera\"', updated_at=? WHERE key='payment_provider'", (NOW,))
cur.execute("UPDATE settings SET value='\"500\"', updated_at=? WHERE key='minimum_order'", (NOW,))

# ---------- 6. Payment methods: nama bersih + fee per metode ----------
# fee mengikuti tarif pasar Indonesia (admin bisa ubah kapan saja di /admin/payments)
PAY_METHODS = [
    # code, name, type, logo, fee_flat, fee_percent, sort
    ("qris",      "QRIS",                                 "qris",    "/static/images/payments/qris.png",   250,    0.7, 1),
    ("dana",      "DANA",                                 "ewallet", "/static/images/payments/dana.png",    1500, 0.0, 2),
    ("gopay",     "GoPay",                                "ewallet", "/static/images/payments/gopay.png",   1500, 0.0, 3),
    ("ovo",       "OVO",                                  "ewallet", "/static/images/payments/ovo.png",     1500, 0.0, 4),
    ("shopeepay", "ShopeePay",                            "ewallet", "/static/images/payments/shopeepay.png",1500,0.0, 5),
    ("linkaja",   "LinkAja",                              "ewallet", "/static/images/payments/linkaja.png", 1500, 0.0, 6),
    ("bca",       "Bank BCA Virtual Account",             "bank",    "/static/images/payments/bca.png",     4000, 0.0, 7),
    ("bni",       "Bank BNI Virtual Account",             "bank",    "/static/images/payments/bni.png",     4000, 0.0, 8),
    ("bri",       "Bank BRI Virtual Account",             "bank",    "/static/images/payments/bri.png",     4000, 0.0, 9),
    ("mandiri",   "Bank Mandiri Virtual Account",         "bank",    "/static/images/payments/mandiri.png", 4000, 0.0, 10),
    ("alfamart",  "Alfamart / Alfamidi",                  "retail",  "/static/images/payments/alfamart.png",5000, 0.0, 11),
]
for code, name, typ, logo, fee_flat, fee_pct, sort in PAY_METHODS:
    cur.execute("""INSERT INTO payment_methods(id,code,name,type,logo,account_number,account_name,instructions,
                   fee_flat,fee_percent,min_amount,max_amount,sort_order,active,created_at,updated_at)
                   VALUES(?,?,?,?,?,'','','',?,?,0,0,?,'1',?,?)
                   ON CONFLICT(code) DO UPDATE SET name=excluded.name, type=excluded.type, logo=excluded.logo,
                     fee_flat=excluded.fee_flat, fee_percent=excluded.fee_percent, sort_order=excluded.sort_order,
                     active='1', updated_at=excluded.updated_at""",
                (str(uuid.uuid4()), code, name, typ, logo, fee_flat, fee_pct, sort, NOW, NOW))

# ---------- 7. Banners ----------
cur.execute("DELETE FROM banners")
BANNERS = [
    ("Top Up Mobile Legends — Proses Otomatis", "/static/images/banners/banner-mlbb.jpg", "mobile-legends"),
    ("Top Up Free Fire — Termurah & Instan", "/static/images/banners/banner-ff.jpg", "free-fire"),
    ("Semua Metode Pembayaran Terverifikasi & Otomatis", "/static/images/banners/banner-payments.jpg", ""),
]
for i, (title, img, slug) in enumerate(BANNERS):
    cur.execute("""INSERT INTO banners(id,title,image_url,link,product_slug,position,placement,active,created_at,updated_at)
        VALUES(?,?,?,?,?,?,?, '1', ?, ?)""",
        (str(uuid.uuid4()), title, img, "", slug, "home", i, NOW, NOW))

# ---------- 8. Voucher ----------
cur.execute("DELETE FROM vouchers")
VOUCHERS = [
    ("MOUNT5", "percent", 5, 10000, 20000, 500, 1, "Diskon 5% semua produk, maksimal Rp10.000"),
    ("HEMAT10K", "fixed", 10000, 0, 150000, 200, 1, "Potongan Rp10.000 untuk transaksi di atas Rp150.000"),
    ("NEWBIE", "percent", 10, 5000, 10000, 1000, 1, "Diskon 10% untuk transaksi pertama, maksimal Rp5.000"),
]
for code, kind, value, maxd, minspend, limit, peruser, note in VOUCHERS:
    cur.execute("""INSERT INTO vouchers(id,code,kind,value,max_discount,min_spend,usage_limit,per_user_limit,used_count,active,note,created_at,updated_at)
        VALUES(?,?,?,?,?,?,?,?,0,'1',?,?,?)""",
        (str(uuid.uuid4()), code, kind, value, maxd, minspend, limit, peruser, note, NOW, NOW))

con.commit()

# ---------- summary ----------
cur.execute("SELECT COUNT(*), COUNT(DISTINCT brand_slug) FROM products WHERE visible=1 AND status='active'")
total_p, total_b = cur.fetchone()
for cat_id, name, *_ in [(c[0], c[1]) for c in CATS]:
    cur.execute("SELECT COUNT(*) FROM products WHERE category_id=? AND visible=1", (cat_id,))
    print(f"  {cat_id:14}: {cur.fetchone()[0]}")
cur.execute("SELECT COUNT(*) FROM products WHERE supplier_id='digiflazz'")
print("miracle products:", count_products, "| digiflazz products:", df_count)
print("TOTAL active products:", total_p, "across", total_b, "brands")
con.close()
