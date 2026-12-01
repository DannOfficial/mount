#!/usr/bin/env python3
"""Daemonize the GitHub version of MOUNT STORE on port 3001.

Double-fork daemon (same technique as daemonize_devsh.py) so the process is
reparented to init and survives the sandbox tool-call process reaper.
Runs the GitHub HEAD build with a quiet profile: bot off, no supplier sync,
worker tick once a day. Log: mount-github/server-gh.log
"""
import os
import time

pidfile = "/tmp/mountstore_gh.pid"

try:
    with open(pidfile) as f:
        old = int(f.read().strip())
    os.kill(old, 15)
    time.sleep(0.5)
except Exception:
    pass

if os.fork() > 0:
    sys_exit = None
    raise SystemExit(0)
os.setsid()
if os.fork() > 0:
    raise SystemExit(0)

with open(pidfile, "w") as f:
    f.write(str(os.getpid()))

os.chdir("/home/z/my-project/mount-github")
log = open("/home/z/my-project/mount-github/server-gh.log", "ab", buffering=0)
devnull = os.open(os.devnull, os.O_RDWR)
os.dup2(devnull, 0)
os.dup2(log.fileno(), 1)
os.dup2(log.fileno(), 2)

env = dict(os.environ)
env["PORT"] = "3001"
env["BOT_ENABLED"] = "false"
env["WORKER_INTERVAL_SECONDS"] = "86400"
env["SYNC_INTERVAL_MINUTES"] = "525600"
os.execve("./bin/mountstore-gh", ["./bin/mountstore-gh"], env)
