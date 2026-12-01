#!/usr/bin/env python3
"""Brute-force XGORGON signature algorithm from captured data."""
import hashlib, itertools, json, urllib.parse

secret = "0123456789abcdef0123456789abcdef"
timestamp = "1795679000"

# captured requests: (path, method, body, XGORGON, XNONCE)
reqs = [
    ("/v3/user/trending", "GET", None, "aa06a8c86f509d0673fd2efec0d13afd9c7b116969e7a82bec468912f90fa6b5", "8398f835-f0e9-47c0-a8cc-1da137c531e8"),
    ("/v3/user/pembayaran", "POST", None, "5bd433b3313fca29644b449bc2b11a7bfaeb83d4ddb8284084d18ce229cfb1f5", "7b5cdf37-3596-4a31-8067-f2921a4a590d"),
    ("/v3/user/produk", "POST", "slug=honor-of-kings", "8c106caeb75d6b4011698321959451b4bce488ebd06664a3f117c8c80b6234e5", "6da307b6-2540-4280-893e-5e833c469351"),
]

target_path, target_method, target_body, target_gorgon, target_nonce = reqs[0]

full_url = "https://a-api.miraclegaming.store" + target_path
host = "a-api.miraclegaming.store"

# base components
base = {
    "secret": secret,
    "ts": timestamp,
    "nonce": target_nonce,
    "nonce_upper": target_nonce.upper(),
    "path": target_path,
    "url": full_url,
    "host": host,
    "method": target_method,
    "method_lower": target_method.lower(),
    "body": target_body or "",
    "api": "/v3/user",
    "endpoint": target_path.replace("/v3/user/", ""),
}

seps = ["", "|", ":", "-", "_", "/", "#", ",", ";", "+", ".", " "]
hashes = {
    "sha256": lambda s: hashlib.sha256(s.encode()).hexdigest(),
    "sha1x2": lambda s: (hashlib.sha1(s.encode()).hexdigest() + hashlib.sha1(s.encode()).hexdigest()),
    "md5x2": lambda s: hashlib.md5(s.encode()).hexdigest() * 2,
    "md5sha1": lambda s: hashlib.md5(s.encode()).hexdigest() + hashlib.sha1(s.encode()).hexdigest(),
    "sha1md5": lambda s: hashlib.sha1(s.encode()).hexdigest() + hashlib.md5(s.encode()).hexdigest(),
    "sha512half": lambda s: hashlib.sha512(s.encode()).hexdigest()[:64],
}

found = []
key_sets = ["secret", "ts", "nonce", "path", "method", "body"]
# try permutations of up to 4 components with separators
import itertools as it
for n in range(1, 5):
    for combo in it.permutations(key_sets, n):
        for sep in seps:
            candidate = sep.join(base[c] for c in combo)
            for hname, hfn in hashes.items():
                try:
                    d = hfn(candidate)
                    if d == target_gorgon:
                        found.append((combo, sep, hname, candidate))
                except Exception:
                    pass

# also try with url / host components
key_sets2 = ["secret", "ts", "nonce", "url", "path", "method", "body", "host"]
for n in range(1, 4):
    for combo in it.permutations(key_sets2, n):
        for sep in seps:
            candidate = sep.join(base[c] for c in combo)
            for hname, hfn in hashes.items():
                try:
                    d = hfn(candidate)
                    if d == target_gorgon:
                        found.append((combo, sep, hname, candidate))
                except Exception:
                    pass

# try json-ish concatenations
json_forms = [
    json.dumps({"secret": secret, "timestamp": timestamp, "uuid": target_nonce}),
    secret + target_nonce + timestamp,
]
for cand in json_forms:
    for hname, hfn in hashes.items():
        if hfn(cand) == target_gorgon:
            found.append(("json", "", hname, cand))

if found:
    for f in found:
        print("FOUND:", f)
    # verify against other requests
    combo, sep, hname, _ = found[0]
    def hfn(s):
        return {"sha256": lambda: hashlib.sha256(s.encode()).hexdigest()}.get(hname)
    print("\nverify on request 2 (pembayaran):")
    cand = sep.join(({"secret": secret, "ts": timestamp, "nonce": reqs[1][4], "path": reqs[1][0], "method": reqs[1][1], "body": reqs[1][2] or ""})[c] for c in combo)
    d = hashlib.sha256(cand.encode()).hexdigest() if hname == "sha256" else None
    print("computed:", d)
    print("expected:", reqs[1][3])
else:
    print("NOT FOUND in basic combos. target:", target_gorgon)
    print("components:", json.dumps(base, indent=1))
