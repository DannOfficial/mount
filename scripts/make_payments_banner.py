#!/usr/bin/env python3
"""Rebuild banner-payments.jpg with verified Play Store e-wallet icons (v2 layout)."""
from PIL import Image, ImageDraw, ImageFont
import os

PAY = "/home/z/my-project/mount-store/web/static/images/payments"
BANNERS = "/home/z/my-project/mount-store/web/static/images/banners"

W, H = 1200, 400
banner = Image.new("RGB", (W, H))
d = ImageDraw.Draw(banner)
grad_from, grad_to = (49, 27, 76), (8, 18, 48)
for x in range(W):
    t = x / W
    d.line([(x, 0), (x, H)], fill=(
        int(grad_from[0] * (1 - t) + grad_to[0] * t),
        int(grad_from[1] * (1 - t) + grad_to[1] * t),
        int(grad_from[2] * (1 - t) + grad_to[2] * t),
    ))
for (cx, cy, rad, alpha) in [(1050, 40, 240, 22), (120, 380, 220, 16), (600, -60, 260, 12)]:
    glow = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    gd = ImageDraw.Draw(glow)
    gd.ellipse([cx - rad, cy - rad, cx + rad, cy + rad], fill=(255, 255, 255, alpha))
    banner = Image.alpha_composite(banner.convert("RGBA"), glow).convert("RGB")
    d = ImageDraw.Draw(banner)

FONTS = ["/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf",
         "/usr/share/fonts/truetype/chinese/NotoSansSC-Bold.ttf"]
def font(size):
    for f in FONTS:
        if os.path.exists(f):
            return ImageFont.truetype(f, size)
    raise RuntimeError("no font")

d.text((70, 42), "SEMUA METODE PEMBAYARAN", font=font(54), fill=(255, 255, 255))
d.text((73, 118), "QRIS - DANA - GoPay - OVO - VA - Retail", font=font(26), fill=(214, 222, 240))

# pill sized from measured text width
pill_text = "AMAN & TERVERIFIKASI"
f_pill = font(25)
bbox = f_pill.getbbox(pill_text)
tw = bbox[2] - bbox[0]
pill_w = tw + 64
d.rounded_rectangle([70, 166, 70 + pill_w, 166 + 52], radius=26, fill=(255, 255, 255))
d.text((102, 179), pill_text, font=f_pill, fill=(12, 18, 34))

ROW = ["qris.png", "dana.png", "gopay.png", "ovo.png", "shopeepay.png", "bca.png", "alfamart.png"]
SIZE = 108
GAP = 30
total_w = len(ROW) * SIZE + (len(ROW) - 1) * GAP
x0 = (W - total_w) // 2
y0 = 256
for i, name in enumerate(ROW):
    im = Image.open(os.path.join(PAY, name)).convert("RGBA").resize((SIZE, SIZE), Image.LANCZOS)
    x = x0 + i * (SIZE + GAP)
    banner.paste(im, (x, y0), im)

banner.save(os.path.join(BANNERS, "banner-payments.jpg"), "JPEG", quality=88)
print("banner-payments.jpg rebuilt:", banner.size, "| pill_w:", pill_w, "| row y:", y0, "-", y0 + SIZE)
