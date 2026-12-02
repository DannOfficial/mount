#!/usr/bin/env python3
"""Hapus alert flash duplikat dari template (base.html page-alerts sudah cukup)."""
import re

FILES = [
    "web/templates/admin/banner_studio.html",
    "web/templates/admin/bot.html",
    "web/templates/admin/customer_detail.html",
    "web/templates/admin/payments.html",
    "web/templates/admin/settings.html",
    "web/templates/admin/vouchers.html",
    "web/templates/admin/wallet.html",
    "web/templates/customer/payment.html",
    "web/templates/customer/transactions.html",
    "web/templates/reseller.html",
]

# Baris penuh yang hanya berisi render flash alert (aman: baris per-baris
# riwayat login/mutasi memakai pola inline yang tidak match).
PATTERNS = [
    r'^\s*\{\{if \.Success\}\}<div class="alert alert-success">\{\{\.Success\}\}</div>\{\{end\}\}\{\{if \.Error\}\}<div class="alert alert-danger">\{\{\.Error\}\}</div>\{\{end\}\}\s*$',
    r'^\s*\{\{if \.Error\}\}<div class="alert alert-danger"[^>]*>\{\{\.Error\}\}</div>\{\{end\}\}\s*$',
    r'^\s*\{\{if \.Success\}\}<div class="alert alert-success">\{\{\.Success\}\}</div>\{\{end\}\}\s*$',
]

for path in FILES:
    with open(path) as f:
        lines = f.readlines()
    kept, removed = [], 0
    for line in lines:
        if any(re.match(p, line) for p in PATTERNS):
            removed += 1
            continue
        kept.append(line)
    # rapikan double-blank yang muncul akibat penghapusan
    text = "".join(kept)
    text = re.sub(r'\n{3,}', '\n\n', text)
    if not text.endswith('\n'):
        text += '\n'
    with open(path, 'w') as f:
        f.write(text)
    print(f"{path}: removed {removed} line(s)")
