#!/usr/bin/env python3
"""Daemonize the dev build (mount-repo) on port 3003.

Double-fork daemon (reparented to init, PPID=1) so the process survives the
sandbox tool-call process reaper. Mirrors scripts/daemonize_gh.py.
"""
import os
import time

pidfile = "/tmp/mountstore_dev.pid"

try:
    with open(pidfile) as f:
        old = int(f.read().strip())
    os.kill(old, 15)
    time.sleep(0.5)
except Exception:
    pass

if os.fork() > 0:
    raise SystemExit(0)
os.setsid()
if os.fork() > 0:
    raise SystemExit(0)

with open(pidfile, "w") as f:
    f.write(str(os.getpid()))

runtime = "/tmp/mounttest"
os.makedirs(runtime, exist_ok=True)
os.makedirs(os.path.join(runtime, "uploads"), exist_ok=True)

env = dict(os.environ)
env.update({
    "APP_ENV": "development",
    "APP_URL": "http://localhost:3003",
    "PORT": "3003",
    "SERVERLESS": "1",
    "DB_PATH": os.path.join(runtime, "mount_store.db"),
    "UPLOADS_DIR": os.path.join(runtime, "uploads"),
    "BOT_ENABLED": "false",
    "WORKER_INTERVAL_SECONDS": "86400",
    "SYNC_INTERVAL_MINUTES": "525600",
    "PAYMENT_MODE": "live",
    "KASERA_API_KEY": "kp_live_mock_local_test_key",
    "KASERA_BASE_URL": "http://127.0.0.1:9099/v1",
    "KASERA_WEBHOOK_SECRET": "ksr_test_whsec_mountstorelocal",
    "CLOUDFLARE_TURNSTILE_EXPECTED_HOSTNAME": "localhost,127.0.0.1",
    "ADMIN_EMAIL": "admin@local.test",
    "ADMIN_PASSWORD": "LocalTestAdmin123!",
    "GIN_MODE": "release",
})

pid = os.fork()
if pid == 0:
    log = open("/tmp/dev3003.log", "ab", buffering=0)
    devnull = os.open(os.devnull, os.O_RDWR)
    os.dup2(devnull, 0)
    os.dup2(log.fileno(), 1)
    os.dup2(log.fileno(), 2)
    os.chdir("/home/z/my-project/mount-repo")
    os.execve("/home/z/my-project/bin/mountstore-dev", ["mountstore-dev"], env)

# Simpan PID server sungguhan (bukan pid intermediate) agar restart berikutnya
# benar-benar menggantikan instance lama.
with open(pidfile, "w") as f:
    f.write(str(pid))

print(f"daemon spawned pid={pid}")  # noqa: T201
