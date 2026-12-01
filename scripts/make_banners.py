#!/usr/bin/env python3
"""Regenerate ML/FF promo banners + games/ icons from Play Store app package data."""
import os
from io import BytesIO
from PIL import Image, ImageDraw, ImageFont

CACHE = "/tmp/ps_icon_cache"
GAMES = "/home/z/my-project/mount-store/web/static/images/games"
BANNERS = "/home/z/my-project/mount-store/web/static/images/banners"
os.makedirs(GAMES, exist_ok=True)
os.makedirs(BANNERS, exist_ok=True)

# package -> output name (games/ icons used by checker & artwork)
GAME_PKGS = {
    "com.mobile.legends": ["mobile-legends.jpg"],
    "com.dts.freefireth": ["free-fire.png"],
    "com.miHoYo.GenshinImpact": ["genshin-impact.png"],
    "com.levelinfinite.sgameGlobal": ["honor-of-kings.jpg"],
    "com.proxima.dawn": [None],  # placeholder removed below
    "com.riotgames.mobile.leagueconnect": [None],
    "com.roblox.client": ["roblox.jpg"],
    "com.tencent.ig": ["pubg-mobile.jpg"],
}
GAME_PKGS = {k: v for k, v in GAME_PKGS.items() if v != [None]}

def load_icon(pkg):
    """Load cached Play Store icon bytes for a package (fetched fresh if missing)."""
    import re, urllib.request
    cache = os.path.join(CACHE, "pkg_" + pkg.replace(".", "_") + ".bin")
    if not os.path.exists(cache):
        UA = {"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"}
        req = urllib.request.Request(f"https://play.google.com/store/apps/details?id={pkg}&hl=id", headers=UA)
        html = urllib.request.urlopen(req, timeout=30).read().decode("utf8", "ignore")
        m = re.search(r'<meta property="og:image" content="([^"]+)"', html)
        if not m:
            raise RuntimeError("no og:image for " + pkg)
        req = urllib.request.Request(m.group(1), headers=UA)
        data = urllib.request.urlopen(req, timeout=30).read()
        open(cache, "wb").write(data)
    return open(cache, "rb").read()

def square(im, size, bg):
    w, h = im.size
    side = max(w, h)
    canvas = Image.new("RGB", (side, side), bg)
    canvas.paste(im, ((side - w) // 2, (side - h) // 2))
    return canvas.resize((size, size), Image.LANCZOS)

# ---- games/ icons from Play Store package data ----
for pkg, names in GAME_PKGS.items():
    try:
        im = Image.open(BytesIO(load_icon(pkg))).convert("RGBA")
        for name in names:
            dest = os.path.join(GAMES, name)
            if name.endswith(".jpg"):
                bg = Image.new("RGB", im.size, (10, 17, 32))
                bg.paste(im, mask=im.split()[3])
                bg.save(dest, "JPEG", quality=90)
            else:
                im.save(dest, "PNG")
            print("game icon:", name, "OK")
    except Exception as e:
        print("game icon FAIL", pkg, e)

# ---- promo banners (ML & FF) using the app package icons ----
FONTS = ["/usr/share/fonts/truetype/chinese/NotoSansSC-Bold.ttf",
         "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf"]

def font(size):
    for f in FONTS:
        if os.path.exists(f):
            return ImageFont.truetype(f, size)
    raise RuntimeError("no font")

def make_banner(pkg, title, sub, out, grad_from, grad_to):
    W, H = 1200, 400
    banner = Image.new("RGB", (W, H))
    d = ImageDraw.Draw(banner)
    for x in range(W):
        t = x / W
        r = int(grad_from[0] * (1 - t) + grad_to[0] * t)
        g = int(grad_from[1] * (1 - t) + grad_to[1] * t)
        b = int(grad_from[2] * (1 - t) + grad_to[2] * t)
        d.line([(x, 0), (x, H)], fill=(r, g, b))
    # soft glow circles
    for (cx, cy, rad, alpha) in [(1000, 60, 220, 26), (1120, 340, 150, 20), (180, 380, 200, 16)]:
        glow = Image.new("RGBA", (W, H), (0, 0, 0, 0))
        gd = ImageDraw.Draw(glow)
        gd.ellipse([cx - rad, cy - rad, cx + rad, cy + rad], fill=(255, 255, 255, alpha))
        banner = Image.alpha_composite(banner.convert("RGBA"), glow).convert("RGB")
        d = ImageDraw.Draw(banner)

    icon = Image.open(BytesIO(load_icon(pkg))).convert("RGBA")
    icon = square(icon, 260, (10, 17, 32))
    # icon frame with shadow
    ix, iy = 90, (H - 260) // 2
    shadow = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    sd = ImageDraw.Draw(shadow)
    sd.rounded_rectangle([ix + 8, iy + 10, ix + 260 + 8, iy + 260 + 10], radius=44, fill=(0, 0, 0, 110))
    banner = Image.alpha_composite(banner.convert("RGBA"), shadow).convert("RGB")
    d = ImageDraw.Draw(banner)
    d.rounded_rectangle([ix - 6, iy - 6, ix + 260 + 6, iy + 260 + 6], radius=48, outline=(255, 255, 255, 70), width=4)
    banner.paste(icon, (ix, iy))

    tx = ix + 260 + 56
    f_title = font(64)
    f_sub = font(30)
    d.text((tx, 118), title, font=f_title, fill=(255, 255, 255), stroke_width=2, stroke_fill=(0, 0, 0))
    d.text((tx, 210), sub, font=f_sub, fill=(225, 232, 245), stroke_width=1, stroke_fill=(0, 0, 0))
    # CTA pill
    d.rounded_rectangle([tx, 262, tx + 330, 322], radius=30, fill=(255, 255, 255))
    d.text((tx + 24, 274), "TOP UP SEKARANG", font=font(28), fill=(12, 18, 34))
    banner.save(os.path.join(BANNERS, out), "JPEG", quality=88)
    print("banner:", out, "OK")

make_banner("com.mobile.legends", "MOBILE LEGENDS", "Top Up Diamond Instan - Proses Otomatis 24 Jam",
            "banner-mlbb.jpg", (26, 20, 66), (10, 90, 160))
make_banner("com.dts.freefireth", "FREE FIRE", "Top Up Diamond Murah - Anti Gagal",
            "banner-ff.jpg", (128, 42, 18), (70, 12, 14))
