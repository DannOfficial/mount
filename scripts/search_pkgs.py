#!/usr/bin/env python3
"""Search Play Store: get first N package ids per query, then fetch each title."""
import re, urllib.request, urllib.parse
from concurrent.futures import ThreadPoolExecutor

UA = {"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
      "Accept-Language": "en-US,en;q=0.9"}
QUERIES = ["Growtopia", "Valorant", "Tower of Fantasy", "Naruto Shippuden", "One Punch Man", "SUGO live streaming", "Hago games"]

def fetch(url):
    req = urllib.request.Request(url, headers=UA)
    return urllib.request.urlopen(req, timeout=25).read().decode("utf8", "ignore")

def title_of(pkg):
    try:
        html = fetch(f"https://play.google.com/store/apps/details?id={pkg}&hl=en")
        t = re.search(r'<meta property="og:title" content="([^"]+)"', html)
        return t.group(1)[:60] if t else ""
    except Exception:
        return ""

def search_ids(query):
    q = urllib.parse.quote(query)
    html = fetch(f"https://play.google.com/store/search?q={q}&c=apps&hl=en")
    ids = []
    for m in re.finditer(r'href="/store/apps/details\?id=([^"&]+)', html):
        pkg = m.group(1)
        if pkg not in ids:
            ids.append(pkg)
        if len(ids) >= 6:
            break
    return query, ids

def handle(query):
    q, ids = search_ids(query)
    out = []
    with ThreadPoolExecutor(max_workers=6) as ex:
        titles = list(ex.map(title_of, ids))
    return q, list(zip(ids, titles))

with ThreadPoolExecutor(max_workers=4) as ex:
    for q, results in ex.map(handle, QUERIES):
        print("==", q)
        for pkg, title in results:
            print("   ", pkg, "|", title)
