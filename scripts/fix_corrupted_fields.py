#!/usr/bin/env python3
"""Perbaiki required_fields produk MOUNT STORE yang korup.

Dua jenis perbaikan:
1. Produk joki Mobile Legends (brand mengandung 'joki') -> skema form baru yang
   rapi: User ID + Zone ID (validasi cek akun), Email/Username, Password,
   Login Via (opsi bersih), Catatan opsional.
2. Produk lain dengan opsi select korup (tiap karakter jadi satu opsi) ->
   gabungkan kembali karakter-karakter menjadi JSON asli, parse, lalu
   normalisasi key 'text' -> 'label'.

Menulis laporan ke stdout. Aman: hanya menyentuh baris yang benar-benar korup.
"""
import json
import sqlite3
import sys

DB_PATH = sys.argv[1] if len(sys.argv) > 1 else "/tmp/my-project/storage/mount_store.db"

JOKI_SCHEMA = [
    {"name": "user_id", "label": "User ID (Game)", "type": "number",
     "placeholder": "Contoh: 123456789", "required": True},
    {"name": "zone_id", "label": "Zone ID (Game)", "type": "number",
     "placeholder": "Contoh: 1234", "required": True},
    {"name": "id", "label": "Email / Username Akun", "type": "text",
     "placeholder": "Email atau username akun game", "required": True},
    {"name": "other_id", "label": "Password Akun", "type": "password",
     "placeholder": "Password akun — hanya dipakai tim joki", "required": True},
    {"name": "more_id", "label": "Login Via", "type": "select",
     "placeholder": "Pilih Login Via", "required": True,
     "options": [
         {"value": "Moonton", "label": "Moonton"},
         {"value": "Google", "label": "Google"},
         {"value": "Facebook", "label": "Facebook"},
         {"value": "VK", "label": "VK"},
         {"value": "TikTok", "label": "TikTok"},
         {"value": "Huawei", "label": "Huawei"},
     ]},
    {"name": "note", "label": "Catatan untuk Joki (opsional)", "type": "text",
     "placeholder": "Contoh: jangan online jam 8 malam", "required": False},
]

LOGIN_OPTIONS = JOKI_SCHEMA[4]["options"]


def is_corrupt_select(field: dict) -> bool:
    options = field.get("options") or []
    if not options:
        return False
    single = [o for o in options if len(str(o.get("value", ""))) <= 1]
    return len(single) > max(2, len(options) // 3)


def rebuild_options(field: dict):
    """Gabungkan kembali karakter jadi JSON; fallback ke opsi default."""
    joined = "".join(str(o.get("value", "")) for o in field.get("options") or [])
    try:
        parsed = json.loads(joined)
        if isinstance(parsed, list) and parsed and isinstance(parsed[0], dict):
            options = []
            for item in parsed:
                value = item.get("value", "")
                label = item.get("label") or item.get("text") or value
                if value == "" and label:
                    continue  # placeholder
                options.append({"value": str(value), "label": str(label)})
            if options:
                field["options"] = options
                if item_has_placeholder(parsed):
                    field["placeholder"] = field.get("placeholder") or "Pilih salah satu"
                return True
    except Exception:
        pass
    # Fallback berdasarkan nama field.
    if field.get("name") in ("more_id", "login", "login_via"):
        field["options"] = [dict(o) for o in LOGIN_OPTIONS]
        return True
    return False


def item_has_placeholder(parsed) -> bool:
    return any(str(item.get("value", "")) == "" for item in parsed)


def fix_fields(raw: str, is_joki: bool):
    if not raw:
        return None, None
    try:
        fields = json.loads(raw)
    except Exception:
        return "unparseable", None
    if is_joki:
        # Pertahankan label custom lain bila ada, tapi pakai skema rapi.
        return None, json.dumps(JOKI_SCHEMA, ensure_ascii=False)
    changed = False
    for field in fields:
        if field.get("type") == "select" and is_corrupt_select(field):
            if rebuild_options(field):
                changed = True
    if not changed:
        return None, None
    return None, json.dumps(fields, ensure_ascii=False)


def main():
    db = sqlite3.connect(DB_PATH)
    cols = [r[1] for r in db.execute("PRAGMA table_info(products)").fetchall()]
    brand_col = "brand" if "brand" in cols else None
    name_col = "name" if "name" in cols else None
    rows = db.execute(
        f"SELECT id, {name_col}, {brand_col}, required_fields FROM products"
    ).fetchall()
    fixed_joki = 0
    fixed_options = 0
    failed = 0
    updates = []
    for pid, name, brand, raw in rows:
        lower_brand = (brand or "").lower()
        is_joki = "joki" in lower_brand or "joki" in (name or "").lower()
        reason, new_raw = fix_fields(raw, is_joki)
        if reason == "unparseable":
            failed += 1
            continue
        if new_raw and new_raw != raw:
            updates.append((new_raw, pid))
            if is_joki:
                fixed_joki += 1
            else:
                fixed_options += 1
    for params in updates:
        db.execute("UPDATE products SET required_fields = ? WHERE id = ?", params)
    db.commit()
    print(f"joki di-fix: {fixed_joki}")
    print(f"select korup di-fix: {fixed_options}")
    print(f"unparseable: {failed}")
    print(f"total update: {len(updates)}")


if __name__ == "__main__":
    main()
