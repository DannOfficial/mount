#!/usr/bin/env python3
"""Make white backgrounds transparent for brand images.

Images scraped from Play Store / supplier catalogs often carry an opaque
white square background that clashes with the dark storefront. This script
flood-fills near-white pixels starting from the image edges to transparent
(preserving white INSIDE the logo), and overwrites the file in place keeping
the original format (png/webp both support alpha).
"""
import os
from PIL import Image

BRANDS = "/home/z/my-project/mount-store/web/static/images/brands"
GAMES = "/home/z/my-project/mount-store/web/static/images/games"
PAYMENTS = "/home/z/my-project/mount-store/web/static/images/payments"
THRESHOLD = 236  # pixels >= this on all channels are treated as background


def has_white_bg(img):
    w, h = img.size
    corners = [img.getpixel((0, 0)), img.getpixel((w - 1, 0)), img.getpixel((0, h - 1)), img.getpixel((w - 1, h - 1))]
    near_white = sum(1 for p in corners if p[0] >= THRESHOLD and p[1] >= THRESHOLD and p[2] >= THRESHOLD)
    return near_white >= 3


def flood_remove_white(img):
    """Remove the white background connected to the image border.
    Returns the processed image (or None when nothing to do)."""
    img = img.convert("RGBA")
    if not has_white_bg(img):
        return None  # nothing to do
    w, h = img.size
    px = img.load()
    from collections import deque
    q = deque()
    visited = bytearray(w * h)

    def push(x, y):
        idx = y * w + x
        if visited[idx]:
            return
        visited[idx] = 1
        p = px[x, y]
        if p[0] >= THRESHOLD and p[1] >= THRESHOLD and p[2] >= THRESHOLD:
            q.append((x, y))

    for x in range(w):
        push(x, 0)
        push(x, h - 1)
    for y in range(h):
        push(0, y)
        push(w - 1, y)

    removed = 0
    while q:
        x, y = q.popleft()
        px[x, y] = (255, 255, 255, 0)
        removed += 1
        if x > 0:
            push(x - 1, y)
        if x < w - 1:
            push(x + 1, y)
        if y > 0:
            push(x, y - 1)
        if y < h - 1:
            push(x, y + 1)
    return img, removed


def process_dir(directory):
    fixed, skipped = [], 0
    for name in sorted(os.listdir(directory)):
        path = os.path.join(directory, name)
        if not name.lower().endswith((".png", ".webp", ".jpg", ".jpeg")):
            continue
        try:
            img = Image.open(path)
            img.load()
        except Exception:
            skipped += 1
            continue
        if img.mode != "RGBA":
            img = img.convert("RGBA")
        if not has_white_bg(img):
            skipped += 1
            continue
        removed = flood_remove_white(img)
        if not removed:
            skipped += 1
            continue
        img, removed = removed
        if name.lower().endswith((".png", ".webp")):
            # formats with alpha: keep transparency
            img.save(path, name.split(".")[-1].lower(), lossless=True)
        else:
            # JPEG has no alpha: composite onto the storefront dark surface
            # so no white box remains behind the artwork.
            bg = Image.new("RGBA", img.size, (10, 17, 32, 255))  # #0a1120
            bg.alpha_composite(img)
            bg.convert("RGB").save(path, quality=92)
        fixed.append((name, removed))
    return fixed, skipped


total = 0
for d in (BRANDS, GAMES):
    fixed, skipped = process_dir(d)
    print(f"{d}: {len(fixed)} gambar difix, {skipped} sudah bersih")
    for name, removed in fixed[:40]:
        print("   ", name, f"({removed}px putih dihapus)")
    total += len(fixed)
print("TOTAL fixed:", total)
