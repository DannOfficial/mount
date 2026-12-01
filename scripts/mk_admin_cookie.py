#!/usr/bin/env python3
"""Membuat session cookie admin stateless (v1.body.sig) untuk pengujian UI."""
import base64, hashlib, hmac, json, sqlite3, sys, time

SECRET = None
for line in open('/tmp/my-project/.env'):
    line = line.strip()
    if line.startswith('APP_SECRET=') and not line.startswith('#'):
        SECRET = line.split('=', 1)[1]
if not SECRET:
    sys.exit('APP_SECRET tidak ditemukan')

DB = '/tmp/my-project/storage/mount_store.db'
email = sys.argv[1] if len(sys.argv) > 1 else 'danigtps@gmail.com'
con = sqlite3.connect(DB)
row = con.execute("SELECT id, email, role, status FROM users WHERE email = ?", (email,)).fetchone()
if not row:
    sys.exit('user tidak ditemukan: ' + email)
uid, mail, role, status = row
print('user:', mail, role, status, file=sys.stderr)

csrf = hashlib.sha256(uid.encode()).hexdigest()[:32]  # dummy csrf untuk GET saja
payload = {
    't': hashlib.sha256(uid.encode()).hexdigest()[:64],   # token dummy (stateless fallback)
    'u': uid,
    'c': csrf,
    'x': int(time.time()) + 7 * 24 * 3600,
}
body = base64.urlsafe_b64encode(json.dumps(payload, separators=(',', ':')).encode()).rstrip(b'=').decode()
mac = hmac.new(SECRET.encode(), b'mount_session_v1' + body.encode(), hashlib.sha256).digest()
sig = base64.urlsafe_b64encode(mac).rstrip(b'=').decode()
cookie = f'mount_session=v1.{body}.{sig}'
open('/tmp/admin_cookie.txt', 'w').write(cookie)
print(cookie[:60] + '...', file=sys.stderr)
print('OK -> /tmp/admin_cookie.txt')
