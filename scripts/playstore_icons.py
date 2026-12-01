#!/usr/bin/env python3
"""Scrape Play Store for real app icons for all miraclegaming brands.

Strategy:
- For each brand name: search Play Store (c=apps), extract first app's package ID,
  fetch its details page, extract og:image, download icon at s256.
- Cache results in /tmp/mgs/ps_icons/{slug}.png and a JSON manifest.
- Known package overrides for accuracy on popular items.
"""
import json, os, re, sys, time, urllib.request, urllib.parse, concurrent.futures, hashlib

SRC = '/tmp/mgs/brands.json'
OUT = '/home/z/my-project/mount-store/web/static/images/brands'
CACHE = '/tmp/mgs/ps_icons'
os.makedirs(OUT, exist_ok=True)
os.makedirs(CACHE, exist_ok=True)

UA = {'User-Agent': 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36',
      'Accept-Language': 'en-US,en;q=0.9'}

# known package overrides for payment/e-wallet/operator/bank/game apps
KNOWN = {
    # payments / e-wallets / banks
    'dana': 'id.co.dana',
    'gopay': 'com.gojek.gopay.ridehailing... PLACEHOLDER',
    'ovo': 'ovo.id... PLACEHOLDER',
    'qris': 'PLACEHOLDER',
    'linkaja': 'com.linkaja.base',
    'shopeepay': 'com.shopeepay.indonesia',
    'mandiri': 'com.bankmandiri... PLACEHOLDER',
    'bca': 'com.bca',
    'bri': 'com.bri.brimobile... PLACEHOLDER',
    'bni': 'com.bni',
    # operators
    'telkomsel': 'com.telkomsel.telkomsel',
    'byu': 'com.byu.android... PLACEHOLDER',
    'axis': 'com.axis... PLACEHOLDER',
    'xl': 'com.excelcom... PLACEHOLDER',
    'tri': 'com.csam.xx1... PLACEHOLDER',
    'smartfren': 'com.smartfren... PLACEHOLDER',
    'indosat': 'com.indosat.ooredoo... PLACEHOLDER',
    'pln': 'com.iconnet.plnm... PLACEHOLDER',
    # games
    'mobile-legends': 'com.mobile.legends',
    'free-fire': 'com.dts.freefireth',
    'pubg-mobile': 'com.pubg.imobile',
    'genshin-impact': 'com.miHoYo.GenshinImpact',
    'honkai-star-rail': 'com.HoYoverse.hkrpgoversea',
    'zenless-zone-zero': 'com.HoYoverse.nap',
    'call-of-duty-mobile': 'com.activision.callofdragons... PLACEHOLDER',
    'roblox': 'com.roblox.client',
    'valorant': 'com.riotgames... PLACEHOLDER',
}
# Remove placeholders - those will be searched dynamically
KNOWN = {k: v for k, v in KNOWN.items() if 'PLACEHOLDER' not in v}

brands = json.load(open(SRC))

def slugify(s):
    s = s.lower().strip()
    s = re.sub(r'[^a-z0-9]+', '-', s)
    return s.strip('-')

def http_get(url, timeout=20):
    req = urllib.request.Request(url, headers=UA)
    with urllib.request.urlopen(req, timeout=timeout) as r:
        return r.read()

def search_play_store(query):
    """Search play store, return first app package id."""
    q = urllib.parse.quote(query)
    url = f'https://play.google.com/store/search?q={q}&c=apps&hl=en&gl=ID'
    try:
        html = http_get(url, timeout=25).decode('utf-8', 'ignore')
        # find first /store/apps/details?id=<pkg>
        m = re.search(r'/store/apps/details\?id=([a-zA-Z0-9._]+)', html)
        if m:
            return m.group(1)
    except Exception:
        return None
    return None

def get_app_icon(pkg):
    """Get og:image URL for a package."""
    url = f'https://play.google.com/store/apps/details?id={pkg}&hl=en'
    try:
        html = http_get(url, timeout=25).decode('utf-8', 'ignore')
        m = re.search(r'og:image"\s+content="(https://play-lh\.googleusercontent\.com/[^"]+)"', html)
        if m:
            icon = m.group(1)
            return icon.split('=')[0] if '=' in icon else icon
    except Exception:
        return None
    return None

def process_brand(b):
    slug = b.get('slug') or slugify(b.get('name', ''))
    name = b.get('name', '')
    out_path = os.path.join(OUT, slug + '.png')
    meta_path = os.path.join(CACHE, slug + '.json')
    if os.path.exists(out_path) and os.path.getsize(out_path) > 500:
        return (slug, 'cached', '')
    if os.path.exists(meta_path):
        meta = json.load(open(meta_path))
        if meta.get('status') == 'fail':
            return (slug, 'failed-before', meta.get('pkg', ''))
        pkg = meta.get('pkg')
        icon = meta.get('icon')
    else:
        pkg = KNOWN.get(slug)
        icon = None
        if not pkg:
            # search with cleaned name
            query = re.sub(r'\s+(indonesia|global|max|malaysia|singapura|turkey|filipina|brasil|brazil|thailand|taiwan|myanmar|kamboja|vietnam|indo|japan|korea|india|pakistan|amerika|united states|europe|latam|middle east)$', '', name, flags=re.I).strip()
            pkg = search_play_store(query or name)
            time.sleep(0.3)
        if pkg:
            icon = get_app_icon(pkg)
        meta = {'pkg': pkg, 'icon': icon, 'status': 'ok' if icon else 'fail'}
        json.dump(meta, open(meta_path, 'w'))
    if icon:
        try:
            data = http_get(icon + '=s256', timeout=25)
            if len(data) > 500:
                with open(out_path, 'wb') as f:
                    f.write(data)
                return (slug, 'ok', pkg)
        except Exception as e:
            return (slug, 'dl-err:' + str(e)[:40], pkg)
        return (slug, 'small', pkg)
    return (slug, 'no-icon', pkg or '')

results = []
with concurrent.futures.ThreadPoolExecutor(max_workers=6) as ex:
    for res in ex.map(process_brand, brands):
        results.append(res)

ok = [r for r in results if r[1] in ('ok', 'cached')]
fail = [r for r in results if r[1] not in ('ok', 'cached')]
print(f'OK: {len(ok)}  FAIL: {len(fail)}')
for r in fail[:30]:
    print('  FAIL:', r[0], r[1], r[2])
json.dump([{'slug': r[0], 'status': r[1], 'pkg': r[2]} for r in results], open('/tmp/mgs/ps_icon_results.json', 'w'), indent=1)
