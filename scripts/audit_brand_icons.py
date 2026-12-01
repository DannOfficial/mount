#!/usr/bin/env python3
"""Build labeled contact sheets of all brand icons for VLM mismatch audit."""
import json, os, sqlite3
from PIL import Image, ImageDraw, ImageFont

DB = "/home/z/my-project/mount-store/storage/mount_store.db"
WEB = "/home/z/my-project/mount-store/web"
OUT = "/tmp/audit"
os.makedirs(OUT, exist_ok=True)

FONT_CANDIDATES = [
    "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf",
    "/usr/share/fonts/truetype/chinese/NotoSansSC-Bold.ttf",
]

def font(size):
    for f in FONT_CANDIDATES:
        if os.path.exists(f):
            return ImageFont.truetype(f, size)
    raise RuntimeError("no font")

con = sqlite3.connect(DB)
rows = con.execute("""
    select distinct p.brand_slug, p.brand, p.image_url, p.category_id
    from products p
    where p.image_url like '/static/images/brands/%' and p.brand_slug != ''
""").fetchall()
rows = sorted(rows, key=lambda r: (r[3] or "", r[0]))

# grid layout
COLS, ROWS, TILE, LABEL = 6, 5, 160, 34
CW, CH = TILE, TILE + LABEL

sheets = {}
index = {}
for i in range(0, len(rows), COLS * ROWS):
    chunk = rows[i:i + COLS * ROWS]
    sheet_no = i // (COLS * ROWS) + 1
    W, H = COLS * CW, ROWS * CH
    im = Image.new("RGB", (W, H), (24, 24, 28))
    d = ImageDraw.Draw(im)
    for j, (slug, name, img, cat) in enumerate(chunk):
        cx, cy = (j % COLS) * CW, (j // COLS) * CH
        d.rectangle([cx + 1, cy + 1, cx + CW - 2, cy + CH - 2], outline=(60, 60, 66))
        path = WEB + img
        try:
            icon = Image.open(path).convert("RGB").resize((TILE - 12, TILE - 12), Image.LANCZOS)
            im.paste(icon, (cx + 6, cy + 6))
        except Exception as e:
            d.text((cx + 8, cy + 60), "MISSING", font=font(16), fill=(255, 80, 80))
        label = (name or slug)[:26]
        d.text((cx + 6, cy + TILE + 4), label, font=font(15), fill=(240, 240, 240))
        index[f"{sheet_no}:{j + 1}"] = slug
    path = f"{OUT}/sheet-{sheet_no:02d}.jpg"
    im.save(path, "JPEG", quality=72)
    sheets[sheet_no] = len(chunk)

json.dump(index, open(f"{OUT}/index.json", "w"), indent=1)
print(f"brands: {len(rows)}, sheets: {len(sheets)}")
for no, n in sheets.items():
    print(f"sheet-{no:02d}.jpg: {n} brands")
