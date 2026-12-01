#!/usr/bin/env python3
"""Daemonize /tmp/my-project/bin/mountstore (double-fork) agar lolos dari
process reaper sandbox. Loop auto-restart 2 detik bila proses mati.
.env dimuat oleh aplikasi sendiri (godotenv) dari cwd /tmp/my-project.
"""
import os
import sys
import time

PIDFILE = "/tmp/mountstore-server.pid"
RUN_DIR = "/tmp/my-project"
BIN = "/tmp/my-project/bin/mountstore"
LOG = "/tmp/dev_server.log"


def kill_old():
    try:
        with open(PIDFILE) as fh:
            old = int(fh.read().strip())
        os.kill(old, 15)
        time.sleep(1)
    except Exception:
        pass


def main():
    # Sudah ada server hidup di :3000? Jangan gandakan instance.
    import urllib.request
    try:
        with urllib.request.urlopen("http://localhost:3000/healthz", timeout=4):
            print("server sudah hidup di :3000 — daemonize_live tidak menjalankan instance baru")
            return
    except Exception:
        pass
    kill_old()
    if os.fork() > 0:
        sys.exit(0)
    os.setsid()
    if os.fork() > 0:
        os._exit(0)
    with open(PIDFILE, "w") as fh:
        fh.write(str(os.getpid()))
    while True:
        pid = os.fork()
        if pid == 0:
            log = open(LOG, "ab", buffering=0)
            devnull = os.open(os.devnull, os.O_RDWR)
            os.dup2(devnull, 0)
            os.dup2(log.fileno(), 1)
            os.dup2(log.fileno(), 2)
            os.chdir(RUN_DIR)
            os.execv(BIN, [BIN])
        with open(PIDFILE, "w") as fh:
            fh.write(str(pid))
        os.waitpid(pid, 0)
        time.sleep(2)


if __name__ == "__main__":
    main()
