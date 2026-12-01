#!/usr/bin/env python3
"""Retry failed brand icons via Play Store search (no package override)."""
import json, os, re, sqlite3, time, urllib.request, urllib.parse
from concurrent.futures import ThreadPoolExecutor, as_completed
from PIL import Image
from io import BytesIO

DB = "/home/z/my-project/mount-store/storage/mount_store.db"
BRANDS_DIR = "/home/z/my-project/mount-store/web/static/images/brands"
CACHE = "/tmp/ps_icon_cache"
UA = {"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
      "Accept-Language": "en-US,en;q=0.9"}

failed = json.load(open("/tmp/ps_brand_icons.json"))
targets = {k: v for k, v in failed.items() if not v.startswith("ok")}

# Verified-correct packages only; everything else goes through Play Store search
FIXED_PKG = {
    "bigo-live": "sg.bigo.live",
    "likee": "video.like",
}
# extra search hints for apps whose name differs from brand
SEARCH_HINT = {
    "pln": "PLN Mobile iconnet",
    "im3": "IM3 Ooredoo",
    "tri": "Tri Indonesia",
    "byu": "by.U Telkomsel",
    "gopay": "GoPay Gojek",
    "shopee-pay": "ShopeePay",
}

def fetch(url):
    req = urllib.request.Request(url, headers=UA)
    return urllib.request.urlopen(req, timeout=30).read()

def play_details(pkg):
    html = fetch(f"https://play.google.com/store/apps/details?id={pkg}&hl=id").decode("utf8", "ignore")
    m = re.search(r'<meta property="og:image" content="([^"]+)"', html)
    return m.group(1) if m else None

def search_first_app(query):
    q = urllib.parse.quote(query)
    html = fetch(f"https://play.google.com/store/search?q={q}&c=apps&hl=id").decode("utf8", "ignore")
    m = re.search(r'href="(/store/apps/details\?id=[^"]+)"', html)
    return m.group(1).split("id=")[1].split("&")[0] if m else None

def normalize_webp(data, dest, size=256):
    im = Image.open(BytesIO(data)).convert("RGBA")
    w, h = im.size
    side = max(w, h)
    canvas = Image.new("RGBA", (side, side), (10, 17, 32, 255))
    canvas.paste(im, ((side - w) // 2, (side - h) // 2))
    if canvas.mode == "RGBA":
        bg = Image.new("RGB", canvas.size, (10, 17, 32))
        bg.paste(canvas, mask=canvas.split()[3])
        canvas = bg
    canvas = canvas.resize((size, size), Image.LANCZOS)
    canvas.save(dest, "WEBP", quality=86, method=5)
    return canvas.size

def process(slug):
    dest = os.path.join(BRANDS_DIR, slug + ".webp")
    try:
        pkg = FIXED_PKG.get(slug)
        if not pkg:
            hint = SEARCH_HINT.get(slug) or slug.replace("-", " ")
            pkg = search_first_app(hint)
            time.sleep(0.3)
        if not pkg:
            return slug, "no-app"
        icon = play_details(pkg)
        if not icon:
            return slug, "no-icon"
        data = fetch(icon)
        if len(data) < 800:
            return slug, "too-small"
        normalize_webp(data, dest)
        return slug, "ok:" + pkg
    except Exception as e:
        return slug, f"err:{e}"

results = {}
with ThreadPoolExecutor(max_workers=5) as ex:
    futs = {ex.submit(process, s): s for s in targets}
    for fut in as_completed(futs):
        slug, status = fut.result()
        results[slug] = status
        print(slug, "->", status)

ok = sum(1 for v in results.values() if v.startswith("ok"))
print(f"retried OK: {ok} / {len(results)}")
still = {k: v for k, v in results.items() if not v.startswith("ok")}
print("still failing:", still)
