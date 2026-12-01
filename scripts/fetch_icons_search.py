#!/usr/bin/env python3
"""Fetch icons for missing apps via Play Store search."""
import json, os, re, time
import urllib.request, urllib.parse

OUT = "/home/z/my-project/mount-store/web/static/images/brands"
OUT_PAY = "/home/z/my-project/mount-store/web/static/images/payments"

MISSING = {
    # slug: search query
    "valorant": "Valorant Mobile Riot Games",
    "mandiri-livin": "Livin' by Mandiri",
    "mandiri": "Livin' by Mandiri Bank",
    "xl": "myXL Xl Axiata",
    "tri": "Tri Indonesia 3Care",
    "im3": "IM3 Indosat Ooredoo Hutchison",
    "pln": "PLN Mobile",
    "jenius": "Jenius BTPN",
    "seabank": "SeaBank",
    "jago": "Bank Jago",
    "bsi": "BSI Mobile",
    "danamon": "Danamon mobile banking",
    "panin": "Panin Bank mobile",
    "maybank": "Maybank2u",
    "cimb": "CIMB Niaga mobile",
    "gopayz": "GoPayz",
    "isaku": "isaku Indomaret",
    "sampoerna": "Sampoerna Bank",
    "garena-shell": "Garena Free Fire",
    "razer-gold": "Razer Gold",
    "league-of-legends": "Riot Mobile",
    "one-punch-man": "One Punch Man The Strongest",
    "arena-of-valor": "Arena of Valor",
    "ragnarok-m-eternal-love": "Ragnarok M Eternal Love",
    "life-after": "LifeAfter",
    "tower-of-fantasy": "Tower of Fantasy",
    "pokemon-unite": "Pokemon UNITE",
    "super-sus": "Super Sus",
    "stumble-guys": "Stumble Guys",
    "love-and-deepspace": "Love and Deepspace",
    "identity-v": "Identity V",
    "growtopia": "Growtopia",
    "naruto-shippuden": "Naruto Mobile",
    "epic-seven": "Epic Seven",
    "smartfren": "Smartfren",
    "gopay": "Gojek",
    "gopay-driver": "Gojek",
    "ovo": "OVO",
    "dana": "DANA Indonesia",
    "shopeepay": "Shopee",
    "bca": "BCA mobile",
    "bni": "BNI Mobile",
    "bri": "BRImobile",
    "alfamart": "Alfamart",
    "linkaja": "LinkAja",
    "byu": "by.U",
    "telkomsel": "MyTelkomsel",
    "axis": "AXIS",
    "by.U": "by.U",
    "honkai-impact-3": "Honkai Impact 3",
    "point-blank": "Point Blank",
    "call-of-duty": "Call of Duty Mobile",
    "honor-of-kings": "Honor of Kings",
    "pubg-mobile": "PUBG Mobile",
    "genshin-impact": "Genshin Impact",
    "honkai-star-rail": "Honkai Star Rail",
    "zenless-zone-zero": "Zenless Zone Zero",
    "wild-rift": "Wild Rift",
    "wuthering-waves": "Wuthering Waves",
    "eggy-party": "Eggy Party",
    "blood-strike": "Blood Strike",
    "whiteout-survival": "Whiteout Survival",
    "delta-force": "Delta Force",
    "marvel-rivals": "Marvel Rivals",
    "fc-mobile": "EA FC Mobile",
}

def fetch(url):
    req = urllib.request.Request(url, headers={"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/120.0.0.0"})
    return urllib.request.urlopen(req, timeout=25).read().decode("utf8", "ignore")

def search_icon(query):
    q = urllib.parse.quote(query)
    html = fetch(f"https://play.google.com/store/search?q={q}&c=apps&hl=id")
    # first app result link
    m = re.search(r'href="(/store/apps/details\?id=[^"]+)"', html)
    if not m:
        return None
    pkg = m.group(1).split("id=")[1].split("&")[0]
    html2 = fetch(f"https://play.google.com/store/apps/details?id={pkg}&hl=id")
    m2 = re.search(r'<meta property="og:image" content="([^"]+)"', html2)
    if m2:
        img = m2.group(1).replace("=s48", "=s256")
        return pkg, img
    return None

results = json.load(open("/tmp/playstore_icons.json")) if os.path.exists("/tmp/playstore_icons.json") else {}
for slug, query in MISSING.items():
    is_payment = slug in ("mandiri-livin","mandiri","xl","tri","im3","pln","jenius","seabank","jago","bsi","danamon","panin","maybank","cimb","gopayz","isaku","sampoerna","razer-gold","gopay","gopay-driver","ovo","dana","shopeepay","bca","bni","bri","alfamart","linkaja","byu","telkomsel","axis","by.U","smartfren","league-of-legends")
    outdir = OUT_PAY if is_payment else OUT
    dest = os.path.join(outdir, f"{slug}.png")
    if os.path.exists(dest) and os.path.getsize(dest) > 5000:
        print(f"= {slug} exists")
        continue
    try:
        found = search_icon(query)
        if found:
            pkg, img = found
            req = urllib.request.Request(img, headers={"User-Agent": "Mozilla/5.0"})
            data = urllib.request.urlopen(req, timeout=30).read()
            with open(dest, "wb") as f:
                f.write(data)
            print(f"+ {slug} <- {pkg} ({len(data)//1024}KB)")
            results[slug] = f"/static/images/{'payments' if is_payment else 'brands'}/{slug}.png"
        else:
            print(f"x {slug}: not found")
    except Exception as e:
        print(f"! {slug}: {e}")
    time.sleep(0.6)

json.dump(results, open("/tmp/playstore_icons.json", "w"), indent=1)
print("total:", len(results))
