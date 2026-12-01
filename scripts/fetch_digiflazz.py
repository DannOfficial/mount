#!/usr/bin/env python3
"""Fetch Digiflazz price-list (prepaid + pasca) using user credentials."""
import json, hashlib, urllib.request, os

USERNAME = "rogasegK6BwW"
APIKEY = "4e7db51d-8daa-596b-9928-77befa072ee4"  # production key
BASE = "https://api.digiflazz.com/v1"

def post(path, payload):
    body = json.dumps(payload).encode()
    req = urllib.request.Request(BASE + path, data=body, headers={
        'Content-Type': 'application/json',
        'Accept': 'application/json',
        'User-Agent': 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36',
    })
    with urllib.request.urlopen(req, timeout=60) as r:
        return json.loads(r.read().decode())

def sign():
    return hashlib.md5((USERNAME + APIKEY + "pricelist").encode()).hexdigest()

results = {}
for cmd in ["prepaid", "pasca"]:
    payload = {"cmd": cmd, "username": USERNAME, "sign": sign()}
    try:
        resp = post("/price-list", payload)
        data = resp.get('data', [])
        results[cmd] = data
        print(cmd, "items:", len(data))
        if data:
            print("  sample keys:", list(data[0].keys()))
            print("  sample:", json.dumps(data[0], ensure_ascii=False)[:200])
    except Exception as e:
        print(cmd, "ERROR:", e)
        results[cmd] = []

json.dump(results, open('/tmp/mgs/digiflazz_pricelist.json', 'w'), ensure_ascii=False)
total = sum(len(v) for v in results.values())
print("TOTAL:", total)

# group by brand prefix to see structure
from collections import Counter
brands = Counter()
for item in results.get('prepaid', []):
    brands[item.get('brand', '?')] += 1
print("\nTop 40 prepaid brands:")
for b, c in brands.most_common(40):
    print(f"  {b}: {c}")
