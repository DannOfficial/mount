#!/usr/bin/env python3
"""Pipeline aset statis pengganti mount-assets (Rust binary hilang saat recycle):
1. Minify CSS ringan (hapus komentar + rapatkan whitespace) — JS dibiarkan utuh.
2. Regenerasi .gz untuk semua file statis.
3. Rebuild asset-manifest.json (informatif, format sama seperti tool Rust).
4. rsync web/static -> public/static.
"""
import gzip, hashlib, json, os, re, shutil, subprocess, sys

ROOT = '/home/z/my-project'
SRC = os.path.join(ROOT, 'web', 'static')
PUB = os.path.join(ROOT, 'public', 'static')
MANIFEST = os.path.join(SRC, 'asset-manifest.json')

CSS_EXT = {'.css'}
TEXT_EXT = {'.css', '.js', '.html', '.svg', '.webmanifest', '.txt', '.json'}

def minify_css(text: str) -> str:
    text = re.sub(r'/\*.*?\*/', '', text, flags=re.S)
    text = re.sub(r'\s+', ' ', text)
    text = re.sub(r'\s*([{}:;,>])\s*', r'\1', text)
    text = text.replace(';}', '}')
    return text.strip()

def sha256(path):
    h = hashlib.sha256()
    with open(path, 'rb') as f:
        for chunk in iter(lambda: f.read(1 << 20), b''):
            h.update(chunk)
    return h.hexdigest()

def main():
    # 1-2. minify CSS + tulis ulang, gzip semua file (kecuali .gz/manifest)
    total_original = 0
    total_gzip = 0
    files = {}
    for dirpath, dirnames, filenames in os.walk(SRC):
        dirnames[:] = [d for d in dirnames if d != '.git']
        for name in sorted(filenames):
            path = os.path.join(dirpath, name)
            rel = os.path.relpath(path, SRC)
            if name.endswith('.gz') or name == 'asset-manifest.json':
                continue
            ext = os.path.splitext(name)[1].lower()
            processing = None
            if ext in CSS_EXT:
                text = open(path, 'r', encoding='utf-8').read()
                minified = minify_css(text)
                open(path, 'w', encoding='utf-8').write(minified)
                processing = 'minified+gz'
            elif ext in TEXT_EXT:
                processing = 'gz'
            gz_path = path + '.gz'
            with open(path, 'rb') as f:
                raw = f.read()
            with open(gz_path, 'wb') as f:
                with gzip.GzipFile(fileobj=f, mode='wb', compresslevel=9, mtime=0) as g:
                    g.write(raw)
            total_original += len(raw)
            total_gzip += os.path.getsize(gz_path)
            pub_rel = 'public/static/' + rel.replace(os.sep, '/')
            files[pub_rel] = {
                'sha256': sha256(path),
                'original': len(raw),
                'gzip': os.path.getsize(gz_path),
                'processing': processing or 'raw',
            }
    saved = round(100 - (100.0 * total_gzip / total_original), 1) if total_original else 0.0
    manifest = {
        'total_original': total_original,
        'total_gzip': total_gzip,
        'saved_percent': saved,
        'files': files,
    }
    with open(MANIFEST, 'w', encoding='utf-8') as f:
        json.dump(manifest, f, indent=2, sort_keys=True)
    # 4. rsync ke public/static
    os.makedirs(PUB, exist_ok=True)
    subprocess.run(['rsync', '-a', '--delete', SRC + '/', PUB + '/'], check=True)
    manifest_pub = os.path.join(PUB, 'asset-manifest.json')
    if os.path.exists(manifest_pub):
        os.remove(manifest_pub)
    shutil.copy(MANIFEST, manifest_pub)
    count = sum(len(f) for _, _, f in os.walk(PUB))
    print(f'[assets] web/static -> public/static synced ({count} files)')

if __name__ == '__main__':
    main()
