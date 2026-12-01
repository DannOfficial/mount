#!/usr/bin/env python3
"""Replace all miraclegaming-sourced brand images with REAL Play Store app icons.

For every distinct brand used by products in the DB:
1. Use a known package override when the app is famous (operators, wallets, big games).
2. Otherwise search Play Store by brand name, take the first app result,
   fetch its details page og:image (the real app package icon).
3. Normalize to a square 256x256 WebP and overwrite the brand image path
   referenced by the database (web/static/images/brands/<slug>.webp).
"""
import json, os, re, sqlite3, time, hashlib
import urllib.request, urllib.parse
from concurrent.futures import ThreadPoolExecutor, as_completed
from PIL import Image

DB = "/home/z/my-project/mount-store/storage/mount_store.db"
BRANDS_DIR = "/home/z/my-project/mount-store/web/static/images/brands"
CACHE = "/tmp/ps_icon_cache"
os.makedirs(CACHE, exist_ok=True)

UA = {"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
      "Accept-Language": "en-US,en;q=0.9"}

# Known package overrides (direct from app package data)
PKG = {
    "mobile-legends": "com.mobile.legends", "mobile-legends-latin": "com.mobile.legends",
    "free-fire": "com.dts.freefireth", "free-fire-indonesia": "com.dts.freefireth",
    "free-fire-max": "com.dts.freefiremax", "free-fire-events": "com.dts.freefireth",
    "genshin-impact": "com.miHoYo.GenshinImpact", "honkai-star-rail": "com.HoYoverse.hkrpgoversea",
    "zenless-zone-zero": "com.HoYoverse.Nap", "honkai-impact-3": "com.miHoYo.bh3oversea",
    "pubg-mobile": "com.tencent.ig", "pubg-mobile-uc-events": "com.tencent.ig",
    "honor-of-kings": "com.proxima.dawn", "valorant": "com.riotgames.valorantmobile",
    "call-of-duty": "com.activision.callofduty.shooter", "codm": "com.activision.callofduty.shooter",
    "point-blank": "com.zepetto.pointblank", "magic-chess-go-go": "com.mobile.legends",
    "clash-of-clans": "com.supercell.clashofclans", "clash-royale": "com.supercell.clashroyale",
    "brawl-stars": "com.supercell.brawlstars", "squad-busters": "com.supercell.squadbusters",
    "ragnarok-m-eternal-love": "com.gravity.romg", "life-after": "com.netease.il6jxb",
    "tower-of-fantasy": "com.PerfectWorld.toweroffantasy", "love-and-deepspace": "com.papergames.loveanddeepspace",
    "arena-of-valor": "com.ngame.alliance.eu", "super-sus": "com.piugames.supersus",
    "stumble-guys": "com.kitkagames.fallbuddies2", "growtopia": "com.growtopia",
    "epic-seven": "com.SuperCreative.EpicSeven", "identity-v": "com.netease.idv.google",
    "roblox": "com.roblox.client", "minecraft": "com.mojang.minecraftpe",
    "league-of-legends-wild-rift": "com.riotgames.league.wildrift", "wild-rift": "com.riotgames.league.wildrift",
    "one-punch-man": "com.morefun.onepunchman", "naruto-shippuden": "com.bandainamcoent.NARUTOSONLINEMOBILE",
    "hago": "com.hago.mobile", "bigo-live": "sg.bigolive", "likee": "com.likee.video.lite",
    "starmaker": "com.starmakerinteractive.starmaker", "poppo-live": "live.poppo.app2",
    "sugo": "chat.sugo.android", "bermuda": "club.bermuda.app",
    "telkomsel": "com.telkomsel.telkomsel", "byu": "com.byu.id", "by-u": "com.byu.id",
    "axis": "com.axis", "xl": "com.xlaxiata.xl", "tri": "com.threeid", "smartfren": "com.smartfren",
    "im3": "com.indosat.partner", "indosat": "com.indosat.partner",
    "pln": "com.iconnet.plnm", "pln-token": "com.iconnet.plnm", "token-listrik": "com.iconnet.plnm",
    "dana": "id.dana", "ovo": "com.ovo.id", "shopeepay": "com.shopeepay.id",
    "gopay": "com.gojek.gopay.ridehailing.apps", "gojek": "com.gojek.app",
    "linkaja": "com.linkaja.base", "isaku": "com.isakuku", "gopayz": "com.gopayz",
    "seabank": "com.seabankmobile.sea", "bankjago": "com.jago.jago", "jago": "com.jago.jago",
    "jenius": "com.btpn.jenius", "sampoerna": "com.banksampoerna.mobileapp",
}

SEARCH_HINT = {}  # extra search hints for tricky brand slugs

def fetch(url):
    req = urllib.request.Request(url, headers=UA)
    return urllib.request.urlopen(req, timeout=30).read()

def play_details(pkg):
    """Return the app icon URL from a Play Store app details page."""
    html = fetch(f"https://play.google.com/store/apps/details?id={pkg}&hl=id").decode("utf8", "ignore")
    m = re.search(r'<meta property="og:image" content="([^"]+)"', html)
    if m:
        return m.group(1)
    return None

def search_first_app(query):
    q = urllib.parse.quote(query)
    html = fetch(f"https://play.google.com/store/search?q={q}&c=apps&hl=id").decode("utf8", "ignore")
    m = re.search(r'href="(/store/apps/details\?id=[^"]+)"', html)
    if not m:
        return None
    return m.group(1).split("id=")[1].split("&")[0]

def normalize_webp(data, dest, size=256):
    """Center the icon on a square canvas and save as WebP."""
    from io import BytesIO
    im = Image.open(BytesIO(data)).convert("RGBA")
    # pad to square then resize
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

def process(brand):
    slug, name, image_url = brand["slug"], brand["name"], brand["image"]
    dest = "/home/z/my-project/mount-store/web" + image_url
    if not dest.endswith(".webp"):
        return (slug, "skip-ext", None)
    cache = os.path.join(CACHE, slug + ".bin")
    pkg = PKG.get(slug)
    try:
        if os.path.exists(cache) and os.path.getsize(cache) > 500:
            data = open(cache, "rb").read()
        else:
            if not pkg:
                query = SEARCH_HINT.get(slug) or (name + " game" if brand["category"] == "games" else name)
                pkg = search_first_app(query)
                time.sleep(0.25)
            if not pkg:
                return (slug, "no-app", None)
            icon = play_details(pkg)
            if not icon:
                return (slug, "no-icon", None)
            data = fetch(icon)
            open(cache, "wb").write(data)
        if len(data) < 800:
            return (slug, "too-small", None)
        size = normalize_webp(data, dest)
        return (slug, "ok:" + pkg, size)
    except Exception as e:
        return (slug, f"err:{e}", None)

def main():
    con = sqlite3.connect(DB)
    rows = con.execute("""
        select distinct p.brand_slug, p.brand, p.image_url, p.category_id
        from products p
        where p.image_url like '/static/images/brands/%'
    """).fetchall()
    brands = [{"slug": r[0], "name": r[1], "image": r[2], "category": r[3]} for r in rows if r[0]]
    print(f"distinct brands to process: {len(brands)}")
    results = {}
    with ThreadPoolExecutor(max_workers=6) as ex:
        futures = {ex.submit(process, b): b for b in brands}
        done = 0
        for fut in as_completed(futures):
            b = futures[fut]
            try:
                slug, status, size = fut.result()
            except Exception as e:
                slug, status, size = b["slug"], f"exc:{e}", None
            results[slug] = status
            done += 1
            if done % 25 == 0:
                print(f"  {done}/{len(brands)} ...")
    ok = sum(1 for v in results.values() if v.startswith("ok"))
    failed = {k: v for k, v in results.items() if not v.startswith("ok") and v != "skip-ext"}
    print(f"OK: {ok} / {len(results)}")
    print("failed sample:", dict(list(failed.items())[:30]))
    json.dump(results, open("/tmp/ps_brand_icons.json", "w"), indent=1)

if __name__ == "__main__":
    main()
