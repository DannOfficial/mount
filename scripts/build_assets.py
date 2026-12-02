#!/usr/bin/env python3
"""MOUNT STORE — pipeline aset statis.

Menyinkronkan web/static -> public/static (dilayani Vercel langsung) dan
membuat ulang SEMUA file .gz + asset-manifest.json.

PENTING: jalankan skrip ini setiap kali file di web/static berubah.
Tanpa regenerasi .gz, handler Go dan Vercel bisa menyajikan aset basi ke
browser (pernah menjadi akar bug "marquee masih double": perbaikan JS
tidak pernah sampai ke pengguna karena app.js.gz lama tetap dilayani).
"""
import gzip
import hashlib
import json
import shutil
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
WEB_STATIC = ROOT / "web" / "static"
PUBLIC_STATIC = ROOT / "public" / "static"
COMPRESSIBLE = {".css", ".js", ".svg", ".json", ".webmanifest"}


def sha256(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def main() -> None:
    if not WEB_STATIC.is_dir():
        raise SystemExit(f"folder sumber tidak ada: {WEB_STATIC}")

    # 1) Sinkronkan web/static -> public/static (Vercel menyajikan public/
    #    untuk path /static/* SEBELUM fungsi Go — public yang basi membuat
    #    seluruh perbaikan frontend tidak pernah terlihat di produksi).
    if PUBLIC_STATIC.is_dir():
        shutil.rmtree(PUBLIC_STATIC)
    shutil.copytree(WEB_STATIC, PUBLIC_STATIC)

    manifest = {"files": {}, "generatedAt": __import__("datetime").datetime.now(__import__("datetime").timezone.utc).isoformat()}

    # 2) Gzip semua aset kompresibel (best compression, deterministik).
    for path in sorted(PUBLIC_STATIC.rglob("*")):
        if not path.is_file():
            continue
        rel = path.relative_to(ROOT)
        data = path.read_bytes()
        entry = {"original": len(data), "sha256": sha256(data)}
        if path.suffix in COMPRESSIBLE:
            gz_path = path.with_suffix(path.suffix + ".gz")
            # gzip dengan mtime=0 agar output deterministik antar-build.
            compressed = gzip.compress(data, compresslevel=9, mtime=0)
            gz_path.write_bytes(compressed)
            entry["gzip"] = len(compressed)
            entry["processing"] = "gz"
        manifest["files"][str(rel)] = entry

    # 3) .gz juga di web/static (dilayani handler Go via embed).
    for path in sorted(WEB_STATIC.rglob("*.gz")):
        rel = path.relative_to(WEB_STATIC)
        src = WEB_STATIC / str(rel)[:-3]
        if src.is_file():
            path.unlink()
    for path in sorted(WEB_STATIC.rglob("*")):
        if not path.is_file() or path.suffix not in COMPRESSIBLE:
            continue
        if path.name.endswith(".test.js"):
            continue  # file uji tidak untuk produksi
        gz = path.with_suffix(path.suffix + ".gz")
        gz.write_bytes(gzip.compress(path.read_bytes(), compresslevel=9, mtime=0))

    (PUBLIC_STATIC / "asset-manifest.json").write_text(json.dumps(manifest, indent=2) + "\n")
    gz_count = len(list(PUBLIC_STATIC.rglob("*.gz")))
    print(f"OK: {len(manifest['files'])} aset tersinkron, {gz_count} file .gz dibuat ulang.")


if __name__ == "__main__":
    main()
