#!/usr/bin/env python3
"""Import full catalog into mount-store database.

Sources (all real data, no mock):
1. miraclegaming.store  — 399 brands / 5135 denominations (scraped JSON)
2. DigiFlazz price-list — prepaid products via official API (supplier #2)

Also seeds: categories (Topup Games / E-wallet / Pulsa & PLN / Voucher /
Entertainment), payment_provider=kasera, real vouchers, suppliers, banners.
"""
import json, os, re, sqlite3, uuid
from datetime import datetime

DB = "/home/z/my-project/mount-store/storage/mount_store.db"
BRANDS_DIR = "/home/z/my-project/mount-store/web/static/images/brands"
PRODUK = json.load(open("/tmp/miracle_data/produk_all.json"))
KATEGORI = json.load(open("/tmp/miracle_api/https:__a-api.miraclegaming.storekategori.json"))
TRENDING = [t["slug"] for t in json.load(open("/tmp/miracle_api/https:__a-api.miraclegaming.storetrending.json"))["data"]["data"]]
DIGIFLAZZ = json.load(open("/tmp/mgs/digiflazz_pricelist.json")).get("prepaid") or []

NOW = datetime.utcnow().strftime("%Y-%m-%d %H:%M:%S")
con = sqlite3.connect(DB)
cur = con.cursor()

# ---------- 1. Categories (icon = key rendered as SVG icon by templates) ----------
CATS = [
    ("game",         "Topup Games",   "game",         "game",  1),
    ("e-wallet",     "E-wallet",      "e-wallet",     "wallet", 2),
    ("pulsa-pln",    "Pulsa & PLN",   "pulsa-pln",    "bolt",  3),
    ("voucher",      "Voucher",       "voucher",      "ticket", 4),
    ("entertainment","Entertainment", "entertainment","play", 5),
]
for cid, name, slug, icon, sort in CATS:
    cur.execute("""INSERT INTO categories(id,name,slug,description,icon,sort_order,active,created_at,updated_at)
        VALUES(?,?,?,?,?,?,'1',?,?)
        ON CONFLICT(id) DO UPDATE SET name=excluded.name, slug=excluded.slug, icon=excluded.icon,
            sort_order=excluded.sort_order, active='1', updated_at=excluded.updated_at""",
        (cid, name, slug, "", icon, sort, NOW, NOW))
# special (hidden) categories keep their icon keys too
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
    """Translate miracle form spec into mount-store required_fields JSON."""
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
    for sec in KATEGORI["data"]["data"]:
        for k in sec["kategori"]:
            if k["slug"] == slug:
                return sec["jenis"]
    return None

SKIP_SLUGS = {"daftar-jadi-reseller", "buat-web-top-up-game"}  # layanan Miracle sendiri, bukan produk
VOUCHER_SLUGS = {"kode-redeem", "gift-skin-mobile-legends", "gift-starlight-card-mobile-legends",
                 "gift-item-mobile-legends", "gift-charisma-mobile-legends", "callback-skin"}

def category_for(slug, section):
    if section == "Pulsa & PLN 📶⚡\t":
        return "pulsa-pln"
    if section == "Entertainment 🎦":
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

# ---------- 2. Miracle products (supplier: miraclegaming) ----------
count_products = 0
count_brands = 0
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
    featured = slug in TRENDING[:8] or section == "Popular Now🔥"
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
    count_brands += 1

# ---------- 3. DigiFlazz products (supplier: digiflazz) ----------
DF_BRAND = {  # digiflazz brand -> (brand_slug, display, category, image, fields kind)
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
    if code == "danacek":  # layanan cek nama, bukan produk topup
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
cur.execute("""UPDATE suppliers SET enabled=1, status='active', base_url=?, last_sync_at=?, updated_at=? WHERE id='miraclegaming'""",
            ("https://a-api.miraclegaming.store", NOW, NOW))
cur.execute("""UPDATE suppliers SET enabled=1, status='active', base_url=?, last_sync_at=?, updated_at=? WHERE id='digiflazz'""",
            ("https://api.digiflazz.com/v1", NOW, NOW))

# ---------- 5. Payment gateway: Kasera only (no admin pre-configuration) ----------
cur.execute("UPDATE settings SET value='\"kasera\"', updated_at=? WHERE key='payment_provider'", (NOW,))
cur.execute("UPDATE settings SET value='\"500\"', updated_at=? WHERE key='minimum_order'", (NOW,))

# ---------- 6. Payment methods (info page; aktif + ikon asli) ----------
PAY_METHODS = [
    ("qris", "QRIS — Semua aplikasi bank / e-wallet", "/static/images/payments/qris.png"),
    ("dana", "DANA", "/static/images/payments/dana.png"),
    ("gopay", "GoPay", "/static/images/payments/gopay.png"),
    ("ovo", "OVO", "/static/images/payments/ovo.png"),
    ("shopeepay", "ShopeePay", "/static/images/payments/shopeepay.png"),
    ("linkaja", "LinkAja", "/static/images/payments/linkaja.png"),
    ("bca", "Bank BCA Virtual Account", "/static/images/payments/bca.png"),
    ("bni", "Bank BNI Virtual Account", "/static/images/payments/bni.png"),
    ("bri", "Bank BRI Virtual Account", "/static/images/payments/bri.png"),
    ("mandiri", "Bank Mandiri Virtual Account", "/static/images/payments/mandiri-livin.png"),
    ("alfamart", "Alfamart / Alfamidi", "/static/images/payments/alfamart.png"),
]
for code, name, logo in PAY_METHODS:
    cur.execute("""UPDATE payment_methods SET name=?, logo=?, active=1, updated_at=? WHERE code=?""",
                (name, logo, NOW, code))

# ---------- 7. Banners (gambar ML/FF dari ikon package aplikasi Play Store) ----------
cur.execute("DELETE FROM banners")
BANNERS = [
    ("Top Up Mobile Legends — Proses Otomatis", "/static/images/banners/banner-mlbb.jpg", "mobile-legends"),
    ("Top Up Free Fire — Termurah & Instan", "/static/images/banners/banner-ff.jpg", "free-fire"),
    ("Semua Metode Pembayaran Diverifikasi Kasera", "/static/images/banners/banner-payments.jpg", ""),
]
for i, (title, img, slug) in enumerate(BANNERS):
    cur.execute("""INSERT INTO banners(id,title,image_url,link,product_slug,position,placement,active,created_at,updated_at)
        VALUES(?,?,?,?,?,?,?, '1', ?, ?)""",
        (str(uuid.uuid4()), title, img, "", slug, "home", i, NOW, NOW))

# ---------- 8. Voucher asli ----------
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
for cat_id, cat_name, *_ in CATS:
    cur.execute("SELECT COUNT(*) FROM products WHERE category_id=? AND visible=1", (cat_id,))
    print(f"  {cat_id:14}: {cur.fetchone()[0]}")
cur.execute("SELECT COUNT(*) FROM products WHERE supplier_id='digiflazz'")
print("miracle products:", count_products, "| digiflazz products:", df_count)
print("TOTAL active products:", total_p, "across", total_b, "brands")
con.close()
