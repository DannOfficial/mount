#!/usr/bin/env python3
"""Probe candidate packages directly on Play Store."""
import re, urllib.request, json, time

UA = {"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
      "Accept-Language": "en-US,en;q=0.9"}

def probe(pkg):
    try:
        req = urllib.request.Request(f"https://play.google.com/store/apps/details?id={pkg}&hl=en", headers=UA)
        html = urllib.request.urlopen(req, timeout=20).read().decode("utf8", "ignore")
        m = re.search(r'<meta property="og:image" content="([^"]+)"', html)
        t = re.search(r'<title[^>]*>([^<]+)</title>', html)
        return {"ok": True, "title": (t.group(1).replace(" - Apps on Google Play","").strip() if t else ""), "icon": m.group(1) if m else ""}
    except urllib.error.HTTPError as e:
        return {"ok": False, "err": f"HTTP {e.code}"}
    except Exception as e:
        return {"ok": False, "err": str(e)[:60]}

CANDIDATES = {
    "valorant": ["com.riotgames.valorantmobile", "com.riotgames.leagueconnect"],
    "dragon-raja": ["com.proximabeta.m.dragonraja", "com.proximabeta.dragonraja"],
    "tarisland": ["com.proxima.baiyu", "com.tencent.tarisland", "com.levelinfinite.tarisland"],
    "punishing-gray-raven": ["com.kurogame.pgr", "com.kurogame.pgrgb"],
    "goddess-of-victory-nikke": ["com.shiftup.goddess.nikke", "com.shiftup.nikke"],
    "ensemble-stars-music": ["com.happyelements.EMAS", "com.happyelements.emas"],
    "mu-origin-2": ["com.webzen.muorigin2", "com.webenginemu.muorigin2", "com.muorigin2.gp"],
    "mu-origin-3": ["com.webzen.muorigin3", "com.webenginemu.muorigin3"],
    "point-blank": ["com.woohoo.pbfm", "com.zepetto.pointblank", "com.zepetto.pb"],
    "ys-6-mobile-vng": ["com.vng.ys6", "com.ys6.vng"],
    "ragnarok-idle-adventure-plus": ["com.gravity.rio", "com.gravityinc.ragnarokidle"],
    "hyper-front": ["com.netease.hyperfront", "com.netease.hy86"],
    "eternal-city": ["com.longtu.eternalcity", "com.skydragon.eternalcity"],
    "city-of-crime-gang-wars": ["com.yottagames.cityofcrime", "com.igg.android.cityofcrime"],
    "lumia-saga": ["com.playpark.lumiasaga", "com.xcloud.lumiasaga"],
    "au2": ["com.com2us.au2", "com.tiancity.au2"],
}
out = {}
for key, pkgs in CANDIDATES.items():
    out[key] = []
    for pkg in pkgs:
        r = probe(pkg)
        r["pkg"] = pkg
        out[key].append(r)
        print(key, pkg, "=>", "OK:" + r.get("title","")[:50] if r.get("ok") else r.get("err"))
        if r.get("ok"): break
        time.sleep(0.3)
json.dump(out, open("/tmp/pkg_probe.json", "w"), indent=1)
