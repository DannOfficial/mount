#!/usr/bin/env python3
"""Find the correct Play Store package for hard games via Play search."""
import re, urllib.request, urllib.parse, json, time

UA = {"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
      "Accept-Language": "en-US,en;q=0.9"}

def fetch(url):
    req = urllib.request.Request(url, headers=UA)
    return urllib.request.urlopen(req, timeout=30).read().decode("utf8", "ignore")

def search_apps(query, n=6):
    q = urllib.parse.quote(query)
    html = fetch(f"https://play.google.com/store/search?q={q}&c=apps&hl=en")
    # app links with their title
    pat = re.compile(r'href="(/store/apps/details\?id=([^"&]+))"[^>]*>.*?aria-label="([^"]+)"', re.S)
    seen, out = set(), []
    for m in re.finditer(r'<a[^>]+href="(/store/apps/details\?id=([^"&]+))"[^>]*aria-label="([^"]+)"[^>]*>', html):
        href, pkg, title = m.groups()
        if pkg in seen: continue
        seen.add(pkg)
        out.append((pkg, title))
        if len(out) >= n: break
    if not out:
        for m in re.finditer(r'href="(/store/apps/details\?id=([^"&]+))"', html):
            pkg = m.group(2)
            if pkg not in seen:
                seen.add(pkg); out.append((pkg, ""))
                if len(out) >= n: break
    return out

QUERIES = {
    "magic-chess-go-go": "Magic Chess Go Go",
    "valorant": "Valorant Mobile",
    "life-after": "LifeAfter",
    "dragon-raja": "Dragon Raja",
    "tarisland": "Tarisland",
    "punishing-gray-raven": "Punishing Gray Raven",
    "goddess-of-victory-nikke": "NIKKE",
    "ensemble-stars-music": "Ensemble Stars Music",
    "mu-origin-2": "MU Origin 2",
    "mu-origin-3": "MU Origin 3",
    "point-blank": "Point Blank Mobile",
    "modern-warships": "Modern Warships",
    "hyper-front": "Hyper Front",
    "eternal-city": "Eternal City game",
    "city-of-crime-gang-wars": "City of Crime",
    "devil-may-cry-peak-of-combat": "Devil May Cry Peak of Combat",
    "dragon-nest-m-classic-sea-only": "Dragon Nest M Classic",
    "lumia-saga": "Lumia Saga",
    "au2": "AU2 dance game",
    "ys-6-mobile-vng": "YS 6 mobile",
    "ragnarok-idle-adventure-plus": "Ragnarok Idle Adventure",
}
result = {}
for key, q in QUERIES.items():
    try:
        apps = search_apps(q)
        result[key] = [{"pkg": p, "title": t} for p, t in apps]
        print(key, "=>", apps[:3])
    except Exception as e:
        result[key] = {"error": str(e)}
        print(key, "ERR", e)
    time.sleep(0.4)

json.dump(result, open("/tmp/pkg_search.json", "w"), indent=1)
