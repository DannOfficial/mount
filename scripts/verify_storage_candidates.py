#!/usr/bin/env python3
import shutil, sqlite3, sys, os, tempfile

CANDS = {
    "fresh_20261129": "/tmp/my-project/storage-fresh-20261129",
    "backup_wal_20261129": "/tmp/my-project/storage-backup-20261129",
    "restore_tmp2_20261128": "/tmp/my-project/restore_tmp2/mount-store/storage",
}

def verify(name, src):
    tmp = tempfile.mkdtemp(prefix=f"verify_{name}_")
    try:
        for f in os.listdir(src):
            if f.endswith((".db", "-wal", "-shm")):
                shutil.copy2(os.path.join(src, f), os.path.join(tmp, f))
        results = {}
        for dbname in ("mount_store.db", "bot.db", "whatsapp.db"):
            p = os.path.join(tmp, dbname)
            if not os.path.exists(p):
                results[dbname] = "MISSING"
                continue
            con = sqlite3.connect(p)
            try:
                ic = con.execute("PRAGMA integrity_check").fetchone()[0]
                tables = [r[0] for r in con.execute(
                    "SELECT name FROM sqlite_master WHERE type='table' ORDER BY name").fetchall()]
                counts = {}
                for t in tables:
                    try:
                        counts[t] = con.execute(f'SELECT COUNT(*) FROM "{t}"').fetchone()[0]
                    except Exception as e:
                        counts[t] = f"ERR:{e}"
                results[dbname] = {"integrity": ic, "tables": counts}
            finally:
                con.close()
        return results
    finally:
        shutil.rmtree(tmp, ignore_errors=True)

for name, src in CANDS.items():
    if not os.path.isdir(src):
        print(f"== {name}: DIR MISSING ==")
        continue
    print(f"== {name} ({src}) ==")
    try:
        res = verify(name, src)
        for dbname, info in res.items():
            if info == "MISSING":
                print(f"  {dbname}: MISSING")
                continue
            print(f"  {dbname}: integrity={info['integrity']}")
            for t, c in sorted(info["tables"].items()):
                if c not in (0, "0"):
                    print(f"    {t}: {c}")
    except Exception as e:
        print(f"  VERIFY ERROR: {e}")
    print()
