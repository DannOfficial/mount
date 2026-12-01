#!/usr/bin/env python3
"""Master brand-icon fix: every mismatched brand gets its real Play Store /
App Store / official icon. Region variants reuse the base game's icon."""
import hashlib, json, os, re, sqlite3, time, urllib.request, urllib.parse
from io import BytesIO
from PIL import Image

DB = "/home/z/my-project/mount-store/storage/mount_store.db"
BRANDS = "/home/z/my-project/mount-store/web/static/images/brands"
GAMES = "/home/z/my-project/mount-store/web/static/images/games"
PAY = "/home/z/my-project/mount-store/web/static/images/payments"
CACHE = "/tmp/ps_icon_cache2"
os.makedirs(CACHE, exist_ok=True)

UA = {"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
      "Accept-Language": "en-US,en;q=0.9"}

def fetch(url):
    req = urllib.request.Request(url, headers=UA)
    return urllib.request.urlopen(req, timeout=30).read()

def play_icon(pkg):
    cache = os.path.join(CACHE, "play_" + pkg.replace(".", "_"))
    if os.path.exists(cache) and os.path.getsize(cache) > 500:
        return open(cache, "rb").read()
    html = fetch(f"https://play.google.com/store/apps/details?id={pkg}&hl=en").decode("utf8", "ignore")
    m = re.search(r'<meta property="og:image" content="([^"]+)"', html)
    if not m:
        raise RuntimeError("no og:image " + pkg)
    data = fetch(m.group(1))
    open(cache, "wb").write(data)
    return data

def itunes_icon(term, country, artist_hint=None):
    key = hashlib.md5((term + country).encode()).hexdigest()
    cache = os.path.join(CACHE, "itunes_" + key)
    if os.path.exists(cache) and os.path.getsize(cache) > 500:
        return open(cache, "rb").read()
    url = f"https://itunes.apple.com/search?term={urllib.parse.quote(term)}&entity=software&limit=8&country={country}"
    data = json.loads(urllib.request.urlopen(urllib.request.Request(url, headers={"User-Agent": "Mozilla/5.0"}), timeout=30).read())
    best = None
    for r in data.get("results", []):
        title = r["trackName"]
        if term.lower().split(":")[0] in title.lower():
            best = r
            break
    if best is None and data.get("results"):
        best = data["results"][0]
    if best is None:
        raise RuntimeError("itunes no result " + term)
    art = best.get("artworkUrl512") or best["artworkUrl100"]
    raw = fetch(art)
    open(cache, "wb").write(raw)
    return raw

def normalize_webp(src_bytes, dest, size=256):
    im = Image.open(BytesIO(src_bytes)).convert("RGBA")
    w, h = im.size
    side = max(w, h)
    canvas = Image.new("RGBA", (side, side), (10, 17, 32, 255))
    canvas.paste(im, ((side - w) // 2, (side - h) // 2))
    if canvas.mode == "RGBA":
        bg = Image.new("RGB", canvas.size, (10, 17, 32))
        bg.paste(canvas, mask=canvas.split()[3])
        canvas = bg
    canvas = canvas.resize((size, size), Image.LANCZOS)
    canvas.save(dest, "WEBP", quality=90, method=5)

def set_brand_icon(slug, src_bytes):
    dest = os.path.join(BRANDS, slug + ".webp")
    normalize_webp(src_bytes, dest)
    return dest

report = []

# ---------- 1) Mobile Legends family: copy verified base icon ----------
ml_src = open(os.path.join(BRANDS, "mobile-legends.webp"), "rb").read()
ML_FAMILY = """mobile-legends-brazil mobile-legends-eropa-tenggara mobile-legends-filipina
mobile-legends-global mobile-legends-indonesia mobile-legends-kamboja mobile-legends-malaysia
mobile-legends-myanmar mobile-legends-russia mobile-legends-singapura mobile-legends-thailand
mobile-legends-turkey mobile-legends-united-states mobile-legends-vietnam
joki-classic-mobile-legends joki-gendong-mobile-legends-mlbb joki-rank-mlbb
joki-rising-league-mobile-legends joki-skin-item-limited-mobile-legends
gift-item-mobile-legends gift-skin-mobile-legends sewa-squad-verified-mobile-legends
weekly-diamond-pass-mobile-legends-murah""".split()
for slug in ML_FAMILY:
    set_brand_icon(slug, ml_src)
    report.append(f"ml-family: {slug}")

# ---------- 2) Valorant family: official V logo ----------
val_src = open("/tmp/verify/valorant-icon.png", "rb").read()
for slug in ["valorant", "valorant-filipina", "valorant-malaysia", "valorant-singapore", "valorant-thailand"]:
    set_brand_icon(slug, val_src)
    report.append(f"valorant: {slug}")
# checker artwork used on /check-username page
normalize_webp(val_src, os.path.join(GAMES, "valorant.jpg").replace(".jpg", ".png"))
os.replace(os.path.join(GAMES, "valorant.png"), os.path.join(GAMES, "valorant.jpg"))
report.append("games/valorant.jpg (checker page artwork)")

# ---------- 3) Play Store package icons ----------
PLAY = {
    "com.mobilechess.gp": ["magic-chess", "magic-chess-go-go-brazil", "magic-chess-go-go-filipina",
                            "magic-chess-go-go-global", "magic-chess-go-go-malaysia", "magic-chess-go-go-russia",
                            "magic-chess-go-go-thailand"],
    "com.Shooter.ModernWarships": ["modern-warships"],
    "com.netease.mrzhna": ["life-after"],
    "com.nebulajoy.act.dmcpoc.asia": ["devil-may-cry-peak-of-combat"],
    "com.wan.lzgtwan": ["dragon-nest-m-classic-sea-only"],
}
for pkg, slugs in PLAY.items():
    src = play_icon(pkg)
    for slug in slugs:
        set_brand_icon(slug, src)
    report.append(f"play {pkg} -> {len(slugs)} brands")

# ---------- 4) App Store (iTunes) icons ----------
ITUNES = {
    "dragon-raja": ("Dragon Raja: Anime MMORPG", "us"),
    "punishing-gray-raven": ("Punishing Gray Raven", "us"),
    "goddess-of-victory-nikke": ("NIKKE", "us"),
    "ensemble-stars-music": ("あんさんぶるスターズ！！Music", "jp"),
    "mu-origin-2": ("MU ORIGIN 2", "sg"),
    "mu-origin-3": ("MU ORIGIN 3", "us"),
    "ragnarok-idle-adventure-plus": ("Ragnarok Idle Adventure Plus", "us"),
    "ys-6-mobile-vng": ("イース6 オンライン", "jp"),
    "au2": ("Au 2 - Chuẩn Audition Mobile", "vn"),
}
for slug, (term, country) in ITUNES.items():
    try:
        src = itunes_icon(term, country)
        set_brand_icon(slug, src)
        report.append(f"itunes: {slug}")
    except Exception as e:
        report.append(f"itunes FAIL {slug}: {e}")

# ---------- 5) Uptodown icons (delisted games) ----------
UPTODOWN = {
    "tarisland": "/tmp/verify/tarisland.png",
    "tarisland-via-link": "/tmp/verify/tarisland.png",
    "hyper-front": "/tmp/verify/hyper-front.png",
    "eternal-city": "/tmp/verify/eternal-city.png",
    "city-of-crime-gang-wars": "/tmp/verify/city-of-crime.png",
    "lumia-saga": "/tmp/verify/lumia-saga.png",
    "point-blank": "/tmp/verify/point-blank-app.png",
    "point-blank-voucher": "/tmp/verify/point-blank-app.png",
}
for slug, path in UPTODOWN.items():
    set_brand_icon(slug, open(path, "rb").read())
    report.append(f"uptodown: {slug}")

print("\n".join(report))
print(f"\nDONE: {len(report)} icon fixes applied")
