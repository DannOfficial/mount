#!/usr/bin/env python3
"""Self-sign the ms_cf_gate cookie from APP_SECRET and verify site pages behind the gate.
Never prints the secret itself."""
import hashlib, hmac, subprocess, sys, time, re

ENV = "/home/z/my-project/mount-store/.env"
secret = None
for line in open(ENV):
    if line.startswith("APP_SECRET="):
        secret = line.strip().split("=", 1)[1]
if not secret:
    sys.exit("APP_SECRET not found")

expiry = int(time.time()) + 3600
sig = hmac.new(secret.encode(), f"cf-gate:{expiry}".encode(), hashlib.sha256).hexdigest()
cookie = f"ms_cf_gate={expiry}.{sig}"

checks = [
    ("https://www.mountstore.my.id/",
     ["og:title", "twitter:card", "canonical", "favicon.svg", "site.webmanifest", "MOUNT"]),
    ("https://www.mountstore.my.id/login",
     ["cf-turnstile", "data-sitekey", "Google", "auth/google"]),
]
ok = True
for url, needles in checks:
    html = subprocess.run(
        ["curl", "-s", "-m", "15", "-b", cookie, url],
        capture_output=True, text=True).stdout
    missing = [n for n in needles if n not in html]
    status = "OK" if not missing else f"MISSING {missing}"
    if missing:
        ok = False
    print(f"{url} -> {status} (len={len(html)})")
print("ALL OK" if ok else "SOME CHECKS FAILED")
