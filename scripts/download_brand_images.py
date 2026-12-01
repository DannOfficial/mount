#!/usr/bin/env python3
"""Download all miraclegaming brand images to a local assets dir."""
import json, os, urllib.request, concurrent.futures, hashlib

SRC = '/tmp/mgs/brands.json'
DST = '/home/z/my-project/mount-store/storage/uploads/brands'
os.makedirs(DST, exist_ok=True)

brands = json.load(open(SRC))
UA = {'User-Agent': 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36'}

def slugify(s):
    import re
    s = s.lower().strip()
    s = re.sub(r'[^a-z0-9]+', '-', s)
    return s.strip('-')

def fetch(b):
    url = b.get('image')
    if not url:
        return None
    slug = b.get('slug') or slugify(b.get('name',''))
    ext = '.webp' if '.webp' in url.lower() else ('.png' if '.png' in url.lower() else ('.jpg' if '.jpg' in url.lower() else '.webp'))
    fname = slug + ext
    path = os.path.join(DST, fname)
    if os.path.exists(path) and os.path.getsize(path) > 100:
        return (b.get('slug'), fname, 'cached')
    try:
        req = urllib.request.Request(url, headers=UA)
        with urllib.request.urlopen(req, timeout=20) as r:
            data = r.read()
        with open(path, 'wb') as f:
            f.write(data)
        return (b.get('slug'), fname, f'{len(data)}B')
    except Exception as e:
        return (b.get('slug'), fname, f'ERR {e}')

ok, fail = 0, 0
with concurrent.futures.ThreadPoolExecutor(max_workers=12) as ex:
    for res in ex.map(fetch, brands):
        if res and not str(res[2]).startswith('ERR'):
            ok += 1
        else:
            fail += 1
            if fail <= 5:
                print('FAIL', res)
print(f'downloaded OK={ok} FAIL={fail}')
# manifest
manifest = {}
for b in brands:
    slug = b.get('slug') or slugify(b.get('name',''))
    url = b.get('image') or ''
    ext = '.webp' if '.webp' in url.lower() else ('.png' if '.png' in url.lower() else ('.jpg' if '.jpg' in url.lower() else '.webp'))
    manifest[slug] = ext
json.dump(manifest, open('/tmp/mgs/image_manifest.json','w'))
print('manifest saved', len(manifest))
