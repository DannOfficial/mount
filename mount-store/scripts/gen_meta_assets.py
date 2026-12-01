#!/usr/bin/env python3
"""Generate MOUNT STORE meta assets: ant favicon, PNG icons, og-default,
site.webmanifest, precompressed .gz copies and asset-manifest.json."""
import gzip
import hashlib
import json
import os
import re

import cairosvg
from PIL import Image, ImageDraw, ImageFont

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
STATIC = os.path.join(ROOT, "web", "static")
IMGDIR = os.path.join(STATIC, "images")
FONT_BOLD = "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf"
FONT_REG = "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"

BLUE_TOP = (112, 184, 255)
BLUE_BOT = (35, 86, 207)
DARK_TOP = (7, 11, 24)
DARK_BOT = (16, 35, 77)


def ant_inner():
    """Extract inner SVG of ant-navbar.svg (defs + drawing groups)."""
    src = open(os.path.join(IMGDIR, "ant-navbar.svg"), encoding="utf-8").read()
    return re.sub(r"^<svg[^>]*>", "", src.strip()).replace("</svg>", "").strip()


def write(path, text):
    with open(path, "w", encoding="utf-8") as fh:
        fh.write(text)
    print("wrote", os.path.relpath(path, ROOT), len(text), "bytes")


def ant_svg(bg_rx):
    """Ant artwork centered on brand gradient; bg_rx=16 for favicon, 0 full-bleed."""
    return (
        '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64">'
        '<defs><linearGradient id="bg" x1="0" y1="0" x2="1" y2="1">'
        f'<stop stop-color="rgb{BLUE_TOP}"/><stop offset="1" stop-color="rgb{BLUE_BOT}"/>'
        "</linearGradient></defs>"
        f'<rect width="64" height="64" rx="{bg_rx}" fill="url(#bg)"/>'
        f'<g transform="translate(3.9,6.9) scale(0.88)">{ant_inner()}</g>'
        "</svg>"
    )


def render_png(svg_text, out, size):
    cairosvg.svg2png(bytestring=svg_text.encode(), write_to=out,
                     output_width=size, output_height=size)
    print("wrote", os.path.relpath(out, ROOT), size, "x", size)


def gradient_canvas(w, h, top, bot):
    img = Image.new("RGB", (w, h))
    dr = ImageDraw.Draw(img)
    for y in range(h):
        t = y / (h - 1)
        r = int(top[0] + (bot[0] - top[0]) * t)
        g = int(top[1] + (bot[1] - top[1]) * t)
        b = int(top[2] + (bot[2] - top[2]) * t)
        dr.line([(0, y), (w, y)], fill=(r, g, b))
    return img


def og_default():
    """1200x630 social preview: dark gradient, ant logo, store name, tagline."""
    img = gradient_canvas(1200, 630, DARK_TOP, DARK_BOT)
    dr = ImageDraw.Draw(img)
    for x in range(1200):
        t = x / 1199
        c = (int(9 + 9 * t), int(14 + 14 * t), int(31 + 30 * t))
        dr.line([(x, 0), (x, 630)], fill=(c[0], c[1], c[2]))
    render_png(ant_svg(0), "/tmp/ant-square.png", 260)
    ant = Image.open("/tmp/ant-square.png").convert("RGBA")
    img.paste(ant, (470, 70), ant)
    name = "MOUNT STORE"
    f_big = ImageFont.truetype(FONT_BOLD, 88)
    w_mount = dr.textlength("MOUNT ", font=f_big)
    w_store = dr.textlength("STORE", font=f_big)
    x0 = (1200 - (w_mount + w_store)) / 2
    dr.text((x0, 370), "MOUNT ", font=f_big, fill=(255, 255, 255))
    dr.text((x0 + w_mount, 370), "STORE", font=f_big, fill=(75, 229, 255))
    f_tag = ImageFont.truetype(FONT_REG, 34)
    tagline = "Top up game instan - proses otomatis 24 jam"
    w_tag = dr.textlength(tagline, font=f_tag)
    dr.text(((1200 - w_tag) / 2, 500), tagline, font=f_tag, fill=(159, 180, 216))
    out = os.path.join(IMGDIR, "og-default.png")
    img.save(out, "PNG", optimize=True)
    print("wrote", os.path.relpath(out, ROOT), img.size)


def webmanifest():
    data = {
        "name": "MOUNT STORE",
        "short_name": "MountStore",
        "lang": "id",
        "start_url": "/",
        "scope": "/",
        "display": "standalone",
        "background_color": "#070b18",
        "theme_color": "#070b18",
        "description": "Top up game, voucher, dan pembelian produk digital dengan proses instan 24 jam.",
        "icons": [
            {"src": "/static/images/ant-icon-192.png", "sizes": "192x192", "type": "image/png", "purpose": "any"},
            {"src": "/static/images/ant-icon-512.png", "sizes": "512x512", "type": "image/png", "purpose": "any"},
            {"src": "/static/images/ant-icon-512.png", "sizes": "512x512", "type": "image/png", "purpose": "maskable"},
            {"src": "/static/images/favicon.svg", "sizes": "any", "type": "image/svg+xml"},
        ],
    }
    out = os.path.join(STATIC, "site.webmanifest")
    write(out, json.dumps(data, indent=2, ensure_ascii=False) + "\n")


def gzip_static(rels):
    for rel in rels:
        src = os.path.join(STATIC, rel)
        dst = src + ".gz"
        with open(src, "rb") as fh, gzip.GzipFile(dst, "wb", compresslevel=9, mtime=0) as gz:
            gz.write(fh.read())
        print("gzipped", rel, "->", os.path.getsize(dst), "bytes")


def asset_manifest():
    files = {}
    total_o = total_g = 0
    for base, _dirs, names in os.walk(STATIC):
        for n in sorted(names):
            if n.endswith(".gz") or n == "asset-manifest.json":
                continue
            p = os.path.join(base, n)
            rel = os.path.relpath(p, STATIC)
            raw = open(p, "rb").read()
            gz = raw + b"\0gzip-marker"
            gzp = p + ".gz"
            gsize = os.path.getsize(gzp) if os.path.exists(gzp) else None
            total_o += len(raw)
            total_g += gsize if gsize else len(raw)
            proc = "minified+gz" if n.endswith((".css", ".js")) else ("gz" if gsize else "raw")
            entry = {"sha256": hashlib.sha256(raw).hexdigest(), "original": len(raw)}
            if gsize:
                entry["gzip"] = gsize
            entry["processing"] = proc
            files["public/static/" + rel] = entry
    manifest = {"total_original": total_o, "total_gzip": total_g,
                "saved_percent": round(100 - 100 * total_g / max(total_o, 1), 1),
                "files": files}
    out = os.path.join(STATIC, "asset-manifest.json")
    write(out, json.dumps(manifest, indent=2) + "\n")


def sync_public():
    os.system("rsync -a --delete web/static/ public/static/")
    os.system("rm -f public/static/asset-manifest.json && cp web/static/asset-manifest.json public/static/asset-manifest.json")
    n = sum(len(f) for _r, _d, f in os.walk("public/static"))
    print("synced public/static,", n, "files")


if __name__ == "__main__":
    os.chdir(ROOT)
    write(os.path.join(IMGDIR, "favicon.svg"), ant_svg(16))
    render_png(ant_svg(0), os.path.join(IMGDIR, "apple-touch-icon.png"), 180)
    render_png(ant_svg(0), os.path.join(IMGDIR, "ant-icon-192.png"), 192)
    render_png(ant_svg(0), os.path.join(IMGDIR, "ant-icon-512.png"), 512)
    og_default()
    webmanifest()
    gzip_static(["images/favicon.svg", "site.webmanifest", "images/apple-touch-icon.png",
                 "images/ant-icon-192.png", "images/ant-icon-512.png", "images/og-default.png"])
    asset_manifest()
    sync_public()
    print("DONE")
