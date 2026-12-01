#!/usr/bin/env python3
import os
import sys

pidfile = "/tmp/e2e/server_orig.pid"
log = "/tmp/e2e/server_orig.log"

if os.fork() > 0:
    sys.exit(0)
os.setsid()
if os.fork() > 0:
    sys.exit(0)

with open(pidfile, "w") as f:
    f.write(str(os.getpid()))

logf = open(log, "ab", buffering=0)
devnull = os.open(os.devnull, os.O_RDWR)
for fd in (0,):
    os.dup2(devnull, fd)
os.dup2(logf.fileno(), 1)
os.dup2(logf.fileno(), 2)

env = dict(os.environ)
env.update({
    "PORT": "3901",
    "APP_URL": "http://127.0.0.1:3901",
    "APP_ENV": "development",
    "APP_SECRET": "test-secret-32-characters-minimum-ok!",
    "DB_PATH": "./storage/mount_store.db",
    "ADMIN_EMAIL": "admin@test.id",
    "ADMIN_PASSWORD": "TestAdmin123!",
    "ADMIN_NAME": "E2E-Admin",
    "PAYMENT_MODE": "live",
    "WORKER_INTERVAL_SECONDS": "3600",
    "SYNC_INTERVAL_MINUTES": "525600",
    "BOT_ENABLED": "false",
})
os.chdir("/tmp/e2e")
os.execve("/tmp/mountstore-orig", ["/tmp/mountstore-test"], env)
