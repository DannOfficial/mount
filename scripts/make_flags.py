#!/usr/bin/env python3
"""Draw circular flag badge PNGs for brand region indicators."""
import math
import os
from PIL import Image, ImageDraw

OUT = "/home/z/my-project/mount-store/web/static/images/flags"
os.makedirs(OUT, exist_ok=True)
S = 128  # canvas, rendered as small circle


def new_canvas():
    return Image.new("RGBA", (S, S), (0, 0, 0, 0))


def circle_mask_draw():
    im = new_canvas()
    d = ImageDraw.Draw(im)
    return im, d


def paste_circle(im, half=0):
    """Apply circular mask to the image."""
    mask = Image.new("L", (S, S), 0)
    md = ImageDraw.Draw(mask)
    md.ellipse([1, 1, S - 2, S - 2], fill=255)
    out = Image.new("RGBA", (S, S), (0, 0, 0, 0))
    out.paste(im, (0, 0), mask)
    # circle border for definition
    od = ImageDraw.Draw(out)
    od.ellipse([1, 1, S - 2, S - 2], outline=(255, 255, 255, 210), width=4)
    return out


def hstripes(colors):
    im = new_canvas()
    d = ImageDraw.Draw(im)
    n = len(colors)
    for i, c in enumerate(colors):
        d.rectangle([0, i * S // n, S, (i + 1) * S // n], fill=c + (255,))
    return im


def save(name, im):
    im = paste_circle(im)
    im = im.resize((96, 96), Image.LANCZOS)
    im.save(os.path.join(OUT, name + ".png"))
    print("flag:", name)


# Indonesia
save("id", hstripes([(237, 46, 56), (255, 255, 255)]))
# Vietnam
im = new_canvas(); d = ImageDraw.Draw(im)
d.rectangle([0, 0, S, S], fill=(218, 33, 40, 255))
def star(d, cx, cy, r, color, rot=-90):
    pts = []
    for i in range(10):
        rad = r if i % 2 == 0 else r * 0.4
        a = math.radians(rot + i * 36)
        pts.append((cx + rad * math.cos(a), cy + rad * math.sin(a)))
    d.polygon(pts, fill=color)
star(d, S // 2, S // 2, 34, (255, 235, 59))
save("vn", im)
# Thailand
save("th", hstripes([(165, 25, 35), (255, 255, 255), (45, 45, 130), (255, 255, 255), (165, 25, 35)]))
# Taiwan
im = new_canvas(); d = ImageDraw.Draw(im)
d.rectangle([0, 0, S, S], fill=(190, 30, 45, 255))
d.rectangle([0, 0, S // 2, S // 2], fill=(0, 40, 120, 255))
star(d, 30, 30, 22, (255, 255, 255))
save("tw", im)
# Philippines
im = new_canvas(); d = ImageDraw.Draw(im)
d.rectangle([0, 0, S, S // 2], fill=(0, 56, 168, 255))
d.rectangle([0, S // 2, S, S], fill=(206, 32, 41, 255))
d.polygon([(4, S // 2), (46, 26), (46, S - 26)], fill=(255, 255, 255, 255))
star(d, 24, S // 2, 12, (246, 190, 0))
save("ph", im)
# Malaysia (simplified: red/white stripes + blue canton with crescent)
im = new_canvas(); d = ImageDraw.Draw(im)
for i in range(14):
    c = (255, 255, 255) if i % 2 == 0 else (190, 30, 45)
    d.rectangle([0, i * S // 14, S, (i + 1) * S // 14], fill=c + (255,))
d.rectangle([0, 0, S * 3 // 5, S * 5 // 7], fill=(1, 47, 105, 255))
d.ellipse([18, 22, 62, 66], fill=(255, 255, 255, 255))
d.ellipse([28, 30, 62, 64], fill=(1, 47, 105, 255))
star(d, 50, 44, 14, (246, 200, 30))
save("my", im)
# Singapore
im = new_canvas(); d = ImageDraw.Draw(im)
d.rectangle([0, 0, S, S // 2], fill=(215, 32, 42, 255))
d.rectangle([0, S // 2, S, S], fill=(255, 255, 255, 255))
d.ellipse([14, 14, 44, 44], fill=(255, 255, 255, 255))
d.ellipse([22, 19, 46, 43], fill=(215, 32, 42, 255))
for i, (sx, sy) in enumerate([(40, 24), (48, 30), (44, 38)]):
    star(d, sx, sy, 6, (255, 255, 255))
save("sg", im)
# Brazil
im = new_canvas(); d = ImageDraw.Draw(im)
d.rectangle([0, 0, S, S], fill=(0, 130, 66, 255))
d.polygon([(S // 2, 14), (S - 16, S // 2), (S // 2, S - 14), (16, S // 2)], fill=(252, 200, 45, 255))
d.ellipse([S // 2 - 20, S // 2 - 20, S // 2 + 20, S // 2 + 20], fill=(20, 60, 140, 255))
d.arc([S // 2 - 34, S // 2 - 12, S // 2 + 34, S // 2 + 26], 20, 160, fill=(255, 255, 255), width=5)
save("br", im)
# Bangladesh
im = new_canvas(); d = ImageDraw.Draw(im)
d.rectangle([0, 0, S, S], fill=(0, 106, 78, 255))
d.ellipse([30, 24, 96, 90], fill=(244, 42, 55, 255))
save("bd", im)
# Cambodia
im = hstripes([(0, 60, 130), (205, 35, 40), (255, 255, 255), (205, 35, 40), (0, 60, 130)])
d = ImageDraw.Draw(im)
d.rectangle([44, 52, 84, 72], outline=(0, 60, 130), width=3)
d.rectangle([40, 72, 88, 78], fill=(0, 60, 130, 255))
save("kh", im)
# Russia
save("ru", hstripes([(255, 255, 255), (57, 70, 168), (205, 42, 54)]))
# Turkey
im = new_canvas(); d = ImageDraw.Draw(im)
d.rectangle([0, 0, S, S], fill=(225, 40, 55, 255))
d.ellipse([30, 34, 74, 78], fill=(255, 255, 255, 255))
d.ellipse([42, 42, 76, 76], fill=(225, 40, 55, 255))
star(d, 72, 56, 15, (255, 255, 255))
save("tr", im)
# United States (simplified)
im = new_canvas(); d = ImageDraw.Draw(im)
for i in range(13):
    c = (189, 32, 48) if i % 2 == 0 else (255, 255, 255)
    d.rectangle([0, i * S // 13, S, (i + 1) * S // 13], fill=c + (255,))
d.rectangle([0, 0, S * 2 // 5, S * 7 // 13], fill=(45, 62, 130, 255))
for gy in range(4):
    for gx in range(5):
        star(d, 10 + gx * 12, 10 + gy * 12, 4, (255, 255, 255))
save("us", im)
# Myanmar
save("mm", hstripes([(252, 200, 45), (0, 130, 66), (205, 35, 40)]))
# Korea (South)
im = new_canvas(); d = ImageDraw.Draw(im)
d.rectangle([0, 0, S, S], fill=(255, 255, 255, 255))
d.ellipse([S // 2 - 24, S // 2 - 24, S // 2 + 24, S // 2 + 24], outline=(190, 30, 45, 255), width=16)
d.arc([S // 2 - 12, S // 2 - 24, S // 2 + 12, S // 2], 180, 360, fill=(20, 60, 160), width=9)
d.arc([S // 2 - 12, S // 2, S // 2 + 12, S // 2 + 24], 0, 180, fill=(190, 30, 45), width=9)
for dx, dy in [(-1, -1), (1, -1), (-1, 1), (1, 1)]:
    x = S // 2 + dx * 44
    y = S // 2 + dy * 44
    for i in range(3):
        a = math.radians(i * 30 - 30)
        d.line([(x, y), (x + 12 * math.cos(a), y + 12 * math.sin(a))], fill=(20, 20, 20), width=3)
save("kr", im)
# European Union
im = new_canvas(); d = ImageDraw.Draw(im)
d.rectangle([0, 0, S, S], fill=(0, 51, 153, 255))
for i in range(12):
    a = math.radians(i * 30 - 90)
    star(d, S // 2 + 40 * math.cos(a), S // 2 + 40 * math.sin(a), 8, (255, 204, 0))
save("eu", im)
# Globe variants (global / sea / latam / me)
def globe(bg, line, dot=None):
    im = new_canvas(); d = ImageDraw.Draw(im)
    d.rectangle([0, 0, S, S], fill=bg + (255,))
    w = 3
    d.ellipse([18, 18, S - 18, S - 18], outline=line, width=w)
    d.ellipse([42, 18, S - 42, S - 18], outline=line, width=w)
    d.line([S // 2, 18, S // 2, S - 18], fill=line, width=w)
    d.arc([18, 34, S - 18, S - 34], 0, 180, fill=line, width=w)
    d.arc([18, 34, S - 18, S - 34], 180, 360, fill=line, width=w)
    return im

save("global", globe((22, 38, 78), (160, 205, 255)))
save("sea", globe((7, 82, 96), (140, 240, 255)))
save("latam", globe((14, 78, 46), (150, 240, 180)))
save("me", globe((84, 42, 92), (235, 190, 255)))
print("done")
