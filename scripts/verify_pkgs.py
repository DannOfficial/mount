#!/usr/bin/env python3
"""Test candidate official packages for tricky brands; pick first that exists."""
import json, re, urllib.request
from concurrent.futures import ThreadPoolExecutor

UA = {"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
      "Accept-Language": "en-US,en;q=0.9"}

CANDIDATES = {
    "arena-of-valor": ["com.ngame.alliance.eu", "com.garena.game.kgtw", "com.garena.aov"],
    "growtopia": ["com.ubisoft.growtopia", "com.growtopia"],
    "valorant": ["com.riotgames.valorantmobile", "com.riotgames.riotmobile"],
    "naruto-shippuden": ["com.bandainamcoent.NARUTOSONLINEMOBILE", "com.tencent.ngamea.narutomobile", "com.moreun.narutosl"],
    "one-punch-man": ["com.morefun.onepunchman", "com.a.plus.oopmworld", "com.idreamsky.opm"],
    "sugo": ["com.sugo.live", "chat.sugo.android", "live.sugo.app"],
    "tower-of-fantasy": ["com.PW.ToF.GP", "com.pw.tof.gp", "com.Hotta.TowerOfFantasy"],
    "point-blank": ["com.zepetto.pbmobile", "com.zepetto.pbs", "com.woohoo.pbfm"],
    "identity-v": ["com.netease.idv.google", "com.netease.idv_tw.googleplay"],
    "im3": ["com.indosat.partner", "com.indosat.ooredoo", "com.pure.indosat.care"],
    "tri": ["com.tri.tricare", "com.csam.xx1", "com.linkit.bimatri"],
    "love-and-deepspace": ["com.papergames.loveanddeepspace", "com.papegames.lysk.tw"],
    "life-after": ["com.netease.mrzhna", "com.netease.il6jxb"],
    "hago": ["com.yalla.hago", "hk.org.ha.hago", "com.hago"],
    "bermuda": ["vixr.bermuda", "club.bermuda.app"],
    "super-sus": ["com.piugames.supersus", "com.je.supersus"],
    "poppo-live": ["live.poppo.app2", "com.poppo.live", "com.baitu.qingshu"],
    "one-punch-man2": [],  # placeholder
}

def check(pkg):
    try:
        req = urllib.request.Request(f"https://play.google.com/store/apps/details?id={pkg}&hl=id", headers=UA)
        html = urllib.request.urlopen(req, timeout=20).read().decode("utf8", "ignore")
        m = re.search(r'<meta property="og:image" content="([^"]+)"', html)
        t = re.search(r'<title[^>]*>([^<]+)</title>', html)
        title = t.group(1).split('- Apps on')[0].strip() if t else ""
        if m:
            return pkg, True, title
        return pkg, False, title
    except Exception:
        return pkg, False, ""

results = {}
with ThreadPoolExecutor(max_workers=8) as ex:
    futs = {ex.submit(check, pkg): (brand, pkg) for brand, pkgs in CANDIDATES.items() for pkg in pkgs if pkg}
    for fut in futs:
        brand, pkg = futs[fut]
        p, ok, title = fut.result()
        if ok and brand not in results:
            results[brand] = (p, title)

for brand in CANDIDATES:
    if CANDIDATES[brand] and brand in results:
        print(f"{brand}: {results[brand][0]}  [{results[brand][1]}]")
    elif CANDIDATES[brand]:
        print(f"{brand}: NONE of {CANDIDATES[brand]} exists")
json.dump({b: v[0] for b, v in results.items()}, open("/tmp/verified_pkgs.json", "w"), indent=1)
