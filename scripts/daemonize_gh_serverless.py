#!/usr/bin/env python3
"""Daemonize the GitHub version of MOUNT STORE in SERVERLESS mode on port 3002.

This mirrors the production (Vercel) code path: SERVERLESS=1 makes main.go
seed /tmp/mountstore/mount_store.db from the embedded catalog seed (5195
products, 17 categories), disable the bot, and skip supplier sync. Log:
mount-github/server-gh-sl.log
"""
import os
import time

pidfile = "/tmp/mountstore_gh_sl.pid"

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

os.chdir("/home/z/my-project/mount-github")
log = open("/home/z/my-project/mount-github/server-gh-sl.log", "ab", buffering=0)
devnull = os.open(os.devnull, os.O_RDWR)
os.dup2(devnull, 0)
os.dup2(log.fileno(), 1)
os.dup2(log.fileno(), 2)

env = dict(os.environ)
env["SERVERLESS"] = "1"
env["PORT"] = "3002"
env["WORKER_INTERVAL_SECONDS"] = "86400"
os.execve("./bin/mountstore-gh", ["./bin/mountstore-gh"], env)
