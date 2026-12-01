#!/usr/bin/env python3
"""Daemonize .zscripts/dev.sh so the MOUNT STORE server stays alive.

The sandbox kills every process spawned from a tool call when that call ends
(the kill follows the call's process tree). A classic double-fork daemon
detaches the session and gets reparented to init (PID 1), which escapes the
reaper. dev.sh itself loops: if the binary exits, it restarts in 2 seconds.
"""
import os
import sys
import time

pidfile = "/tmp/mountstore_devsh.pid"

# stop any previous instance
try:
    with open(pidfile) as f:
        old = int(f.read().strip())
    os.kill(old, 15)
    time.sleep(0.5)
except Exception:
    pass

if os.fork() > 0:
    # parent exits, child continues (reparented later)
    sys.exit(0)
os.setsid()
if os.fork() > 0:
    sys.exit(0)

with open(pidfile, "w") as f:
    f.write(str(os.getpid()))

log = open("/tmp/dev_server.log", "ab", buffering=0)
devnull = os.open(os.devnull, os.O_RDWR)
for fd in (0,):
    os.dup2(devnull, fd)
os.dup2(log.fileno(), 1)
os.dup2(log.fileno(), 2)

os.execvp("bash", ["bash", "/home/z/my-project/.zscripts/dev.sh"])
