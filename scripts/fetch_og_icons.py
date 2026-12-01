#!/usr/bin/env python3
"""Fetch official app icons from official sites / uptodown og:image."""
import re, urllib.request, json, time

UA = {"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"}

PAGES = {
    "tarisland": ["https://taiwu.qq.com/tarisland/", "https://www.tarisland.com/", "https://tarisland.en.uptodown.com/android"],
    "point-blank": ["https://pointblank.zepetto.com/"],
    "hyper-front": ["https://project-m.en.uptodown.com/android"],
    "eternal-city": ["https://eternal-city.en.uptodown.com/android"],
    "city-of-crime": ["https://coc-gw.fggame.net/", "https://city-of-crime-gang-wars.en.uptodown.com/android"],
    "lumia-saga": ["https://lumia-saga.en.uptodown.com/android", "https://www.playpark.com/en/lumia-saga/"],
    "ys6": ["https://ys6.vnggames.com/", "https://ys6.en.uptodown.com/android"],
}

out = {}
for key, urls in PAGES.items():
    out[key] = []
    for url in urls:
        try:
            req = urllib.request.Request(url, headers=UA)
            html = urllib.request.urlopen(req, timeout=20).read().decode("utf8", "ignore")
            og = re.search(r'<meta property="og:image" content="([^"]+)"', html)
            icons = re.findall(r'<link rel="(?:apple-touch-icon|icon)"[^>]+href="([^"]+)"', html)
            entry = {"page": url, "og": og.group(1) if og else "", "icons": icons[:3]}
            out[key].append(entry)
            print(key, url, "=> og:", (og.group(1) if og else "NONE")[:90], "| icons:", [i[:60] for i in icons[:2]])
        except Exception as e:
            print(key, url, "ERR", str(e)[:70])
            out[key].append({"page": url, "error": str(e)[:80]})
        time.sleep(0.3)

json.dump(out, open("/tmp/og_icons.json", "w"), indent=1)
