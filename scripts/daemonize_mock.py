#!/usr/bin/env python3
import os, sys, time
pidfile = "/tmp/mock_kasera.pid"
try:
    with open(pidfile) as f:
        os.kill(int(f.read().strip()), 15)
    time.sleep(0.4)
except Exception:
    pass
if os.fork() > 0:
    sys.exit(0)
os.setsid()
if os.fork() > 0:
    sys.exit(0)
with open("/tmp/mock-kasera.log", "ab", 0) as log:
    os.dup2(log.fileno(), 1)
    os.dup2(log.fileno(), 2)
    fd = os.open("/dev/null", os.O_RDONLY)
    os.dup2(fd, 0)
with open(pidfile, "w") as f:
    f.write(str(os.getpid()))
os.execv(sys.executable, [sys.executable, "/home/z/my-project/scripts/mock_kasera.py"])
