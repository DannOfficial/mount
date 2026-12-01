#!/usr/bin/env python3
"""Daemonize a PRODUCTION-PARITY instance on :3004.

Uses the repo's real .env (same values as the Vercel deployment) so the boot
path, payment provider logic, and Kasera configuration match production
exactly. Only PORT, DB_PATH and APP_URL are overridden. Kasera calls go to the
REAL API with the REAL key — same as production.
"""
import os
import time

pidfile = "/tmp/mountstore_prodtest.pid"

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

runtime = "/tmp/mountprod"
os.makedirs(runtime, exist_ok=True)

env = dict(os.environ)
env.update({
    "PORT": "3004",
    "SERVERLESS": "1",
    "DB_PATH": os.path.join(runtime, "mount_store.db"),
    "UPLOADS_DIR": os.path.join(runtime, "uploads"),
    "APP_URL": "http://localhost:3004",
    "BOT_ENABLED": "false",
    "WORKER_INTERVAL_SECONDS": "86400",
    "SYNC_INTERVAL_MINUTES": "525600",
    "GIN_MODE": "release",
})

pid = os.fork()
if pid == 0:
    log = open("/tmp/dev3004.log", "ab", buffering=0)
    devnull = os.open(os.devnull, os.O_RDWR)
    os.dup2(devnull, 0)
    os.dup2(log.fileno(), 1)
    os.dup2(log.fileno(), 2)
    os.chdir("/home/z/my-project/mount-repo")
    os.execve("/home/z/my-project/bin/mountstore-dev", ["mountstore-dev"], env)

print(f"daemon spawned pid={pid}")  # noqa: T201
