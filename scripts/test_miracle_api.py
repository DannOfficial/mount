#!/usr/bin/env python3
"""Test direct API access to miraclegaming.store (no browser)."""
import json, urllib.request, uuid

BASE = "https://a-api.miraclegaming.store"
UA = "Mozilla/5.0 (Windows NT 10; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

# 1. secretToken
req = urllib.request.Request(f"{BASE}/v3/user/secretToken?uuid={uuid.uuid4()}", headers={
    "Accept": "application/json", "Referer": "https://miraclegaming.store/",
    "Origin": "https://miraclegaming.store", "User-Agent": UA})
with urllib.request.urlopen(req, timeout=30) as r:
    token = json.loads(r.read().decode())["temp_secret"]
print("token ok:", token[:12] + "...")

# 2. kategori
req = urllib.request.Request(f"{BASE}/v3/user/kategori", headers={
    "Accept": "application/json", "Referer": "https://miraclegaming.store/",
    "Origin": "https://miraclegaming.store", "User-Agent": UA, "Token": token})
with urllib.request.urlopen(req, timeout=30) as r:
    kat = json.loads(r.read().decode())
groups = kat.get("data", [])
total = sum(len(g.get("kategori", [])) for g in groups)
print("kategori groups:", len(groups), "brands:", total)

# 3. produk POST (form body slug=...)
body = "slug=mobile-legends".encode()
req = urllib.request.Request(f"{BASE}/v3/user/produk", data=body, headers={
    "Accept": "application/json", "Referer": "https://miraclegaming.store/",
    "Origin": "https://miraclegaming.store", "User-Agent": UA, "Token": token,
    "Content-Type": "application/x-www-form-urlencoded"})
with urllib.request.urlopen(req, timeout=30) as r:
    prod = json.loads(r.read().decode())
data = prod.get("data", [])
print("produk ml items:", len(data))
if data:
    print("first item:", json.dumps(data[0], ensure_ascii=False)[:400])
