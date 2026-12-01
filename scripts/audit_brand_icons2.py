#!/usr/bin/env python3
"""Contact sheet of only the re-fixed brand icons for VLM verification."""
import os
from PIL import Image, ImageDraw, ImageFont

BRANDS = "/home/z/my-project/mount-store/web/static/images/brands"
OUT = "/tmp/audit2"
os.makedirs(OUT, exist_ok=True)

FONTS = ["/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf"]
def font(size):
    for f in FONTS:
        if os.path.exists(f):
            return ImageFont.truetype(f, size)
    raise RuntimeError("no font")

SLUGS = """mobile-legends-brazil mobile-legends-eropa-tenggara mobile-legends-filipina
mobile-legends-global mobile-legends-indonesia mobile-legends-kamboja mobile-legends-malaysia
mobile-legends-myanmar mobile-legends-russia mobile-legends-singapura mobile-legends-thailand
mobile-legends-turkey mobile-legends-united-states mobile-legends-vietnam
joki-classic-mobile-legends joki-gendong-mobile-legends-mlbb joki-rank-mlbb
joki-rising-league-mobile-legends joki-skin-item-limited-mobile-legends
gift-item-mobile-legends gift-skin-mobile-legends sewa-squad-verified-mobile-legends
weekly-diamond-pass-mobile-legends-murah
valorant valorant-filipina valorant-malaysia valorant-singapore valorant-thailand
magic-chess magic-chess-go-go-brazil magic-chess-go-go-filipina magic-chess-go-go-global
magic-chess-go-go-malaysia magic-chess-go-go-russia magic-chess-go-go-thailand
modern-warships life-after devil-may-cry-peak-of-combat dragon-nest-m-classic-sea-only
dragon-raja punishing-gray-raven goddess-of-victory-nikke ensemble-stars-music
mu-origin-2 mu-origin-3 ragnarok-idle-adventure-plus ys-6-mobile-vng au2
tarisland tarisland-via-link hyper-front eternal-city city-of-crime-gang-wars
lumia-saga point-blank point-blank-voucher""".split()

COLS, ROWS, TILE, LABEL = 6, 9, 150, 32
CW, CH = TILE, TILE + LABEL
per_sheet = COLS * ROWS

for s in range((len(SLUGS) + per_sheet - 1) // per_sheet):
    chunk = SLUGS[s * per_sheet:(s + 1) * per_sheet]
    W, H = COLS * CW, ROWS * CH
    im = Image.new("RGB", (W, H), (24, 24, 28))
    d = ImageDraw.Draw(im)
    for j, slug in enumerate(chunk):
        cx, cy = (j % COLS) * CW, (j // COLS) * CH
        d.rectangle([cx + 1, cy + 1, cx + CW - 2, cy + CH - 2], outline=(60, 60, 66))
        try:
            icon = Image.open(os.path.join(BRANDS, slug + ".webp")).convert("RGB").resize((TILE - 10, TILE - 10), Image.LANCZOS)
            im.paste(icon, (cx + 5, cy + 5))
        except Exception:
            d.text((cx + 8, cy + 60), "MISSING", font=font(14), fill=(255, 80, 80))
        d.text((cx + 5, cy + TILE + 4), slug[:24], font=font(13), fill=(240, 240, 240))
    im.save(f"{OUT}/sheet-{s+1:02d}.jpg", "JPEG", quality=75)
    print(f"sheet-{s+1:02d}.jpg: {len(chunk)} brands")
