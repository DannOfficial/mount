#!/usr/bin/env python3
"""Fetch original app icons from Play Store for games + payment/e-wallet apps."""
import json, os, sys, time
import urllib.request, urllib.parse, re

OUT = "/home/z/my-project/mount-store/web/static/images/brands"
OUT_PAY = "/home/z/my-project/mount-store/web/static/images/payments"
os.makedirs(OUT, exist_ok=True)
os.makedirs(OUT_PAY, exist_ok=True)

# Play Store lookup: package name -> icon URL via the store page meta tags
def play_icon(pkg):
    url = f"https://play.google.com/store/apps/details?id={pkg}&hl=id"
    req = urllib.request.Request(url, headers={"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/120.0.0.0"})
    try:
        html = urllib.request.urlopen(req, timeout=25).read().decode("utf8", "ignore")
        m = re.search(r'<meta property="og:image" content="([^"]+)"', html)
        if not m:
            m = re.search(r'itemprop="imageUrl"\s*content="([^"]+)"', html)
        if m:
            img = m.group(1)
            img = img.replace("=s48", "=s256").replace("=w48", "=w256").replace("/48", "/256")
            return img
    except Exception as e:
        print(f"  ! {pkg}: {e}")
    return None

def download(url, path):
    req = urllib.request.Request(url, headers={"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/120.0.0.0"})
    data = urllib.request.urlopen(req, timeout=30).read()
    with open(path, "wb") as f:
        f.write(data)
    return len(data)

# Game package names on Play Store (official apps)
GAMES = {
    "mobile-legends": "com.mobile.legends",
    "free-fire": "com.dts.freefireth",
    "free-fire-indonesia": "com.dts.freefireth",
    "free-fire-max": "com.dts.freefiremax",
    "genshin-impact": "com.miHoYo.GenshinImpact",
    "honkai-star-rail": "com.HoYoverse.hkrpgoversea",
    "zenless-zone-zero": "com.HoYoverse.Nap",
    "pubg-mobile": "com.tencent.ig",
    "valorant": None,  # not on play store mobile... use riot mobile? actually Valorant Mobile exists now
    "honor-of-kings": "com.proxima.dawn",
    "call-of-dutty": "com.activision.callofduty.shooter",
    "point-blank": "com.zepetto.pointblank",
    "magic-chess": "com.mobile.legends",  # inside ML app
    "clash-of-clans": "com.supercell.clashofclans",
    "clash-royale": "com.supercell.clashroyale",
    "brawl-stars": "com.supercell.brawlstars",
    "honkai-impact-3": "com.miHoYo.bh3oversea",
    "one-punch-man": "com.morefun.o pm",
    "arena-of-valor": "com.ngame.alliance.eu",
    "ragnarok-m-eternal-love": "com.gravity.romg",
    "life-after": "com.netease.il6jxb",
    "marvel-super-war": None,
    "tower-of-fantasy": "com PerfectWorld.toweroffantasy",
    "league-of-legends-wild-rift": "com.riotgames.league.wildrift",
    "pokemon-unite": "com The Pokemon Company.pokemonunite",
    "super-sus": "com.piugames.supersus",
    "stumble-guys": "com.kitkagames.fallbuddies2",
    "love-and-deepspace": "com.paper games.loveanddeepspace",
    "identity-v": "com.netease.idv.google",
    "growtopia": "com.growtopia",
    "epic-seven": "com.SuperCreative.EpicSeven",
    "naruto-shippuden": "com.bandainamcoent.NARUTOSONLINEMOBILE",
}
# Payment / e-wallet / bank apps on Play Store
PAYMENTS = {
    "dana": "id.dana",
    "gopay": "com.gojek.app",
    "ovo": "com.ovo.id",
    "shopeepay": "com.shopee.id",
    "qris": None,  # use official QRIS logo
    "bca": "com.bca",
    "bni": "com.bni.new",
    "bri": "com.bri.brimobile",
    "mandiri": "com.bca",  # placeholder fixed below
    "mandiri_livin": "com.bankmandiri.livin",
    "alfamart": "com.alfamart.klikindomaret",  # fixed below
    "linkaja": "com.telkomsel.mypoint",
    "isaku": "com.isakuku",
    "byu": "com.byu.id",
    "telkomsel": "com.telkomsel.telkomsel",
    "xl": "com.xlaxiata.xl",
    "axis": "com.axis",  # fixed
    "tri": "com.threeid",
    "smartfren": "com.smartfren",
    "im3": "com.indosat.partner",
    "pln": "com.pln123.pascapaid",
    "jenius": "com.btpn.jenius",
    "btpn": "com.btpn.jenius",
    "seabank": "com.seabankmobile.sea",
    "jago": "com.jago.jago",
    "bankjago": "com.jago.jago",
    "bsi": "com.bsi.mobile.banking",
    "danamon": "com.danamon.mbanking",
    "permata": "com.permata.bank",
    "panin": "com.paninmbank",
    "maybank": "com.maybank2u",
    "cimb": "com.btpn.cimbniaga",
    "ocbc": "com.ocbc.mobile",
    "gopayz": "com.gopayz",
}

results = {}
jobs = []
for slug, pkg in GAMES.items():
    if pkg and " " not in pkg:
        jobs.append((slug, pkg, OUT))
    elif pkg:
        fixed = pkg.replace(" ", "")
        jobs.append((slug, fixed, OUT))

for slug, pkg in PAYMENTS.items():
    if pkg:
        jobs.append((slug, pkg, OUT_PAY))

for slug, pkg, outdir in jobs:
    dest = os.path.join(outdir, f"{slug}.png")
    if os.path.exists(dest) and os.path.getsize(dest) > 5000:
        print(f"= {slug} exists")
        results[slug] = f"/static/images/{'brands' if outdir==OUT else 'payments'}/{slug}.png"
        continue
    icon = play_icon(pkg)
    if icon:
        try:
            size = download(icon, dest)
            print(f"+ {slug} ({pkg}) -> {size//1024}KB")
            results[slug] = f"/static/images/{'brands' if outdir==OUT else 'payments'}/{slug}.png"
        except Exception as e:
            print(f"! download fail {slug}: {e}")
    else:
        print(f"x {slug} ({pkg}) no icon")
    time.sleep(0.4)

json.dump(results, open("/tmp/playstore_icons.json", "w"), indent=1)
print("\nsaved:", len(results), "icons")
