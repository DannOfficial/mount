#!/usr/bin/env python3
"""Supervisor daemon untuk MOUNT STORE (Go app) di port 3000.

Double-fork agar lepas dari process tree tool shell -> bertahan antar tool call
dan antar pesan (selama sandbox tidak di-recycle; saat recycle/reboot,
.zscripts/dev.sh akan menjalankan server lagi otomatis via start.sh).
Loop auto-restart: kalau server mati, naikkan lagi setelah 2 detik.
"""
import os, sys, time, subprocess, signal

LOG = '/home/z/my-project/mount-store/logs/server.log'
PID = '/tmp/mountstore-supervisor.pid'

# ---- daemonize (double fork) ----
if os.fork() > 0:
    sys.exit(0)
os.setsid()
if os.fork() > 0:
    sys.exit(0)
sys.stdout.flush(); sys.stderr.flush()
devnull = os.open(os.devnull, os.O_RDWR)
os.dup2(devnull, 0); os.dup2(devnull, 1); os.dup2(devnull, 2)

with open(PID, 'w') as f:
    f.write(str(os.getpid()))

logf = open(LOG, 'a', buffering=1)

env = dict(os.environ)
env['PORT'] = '3000'
env['APP_ENV'] = 'development'
env['APP_URL'] = 'http://localhost:3000'

def log(msg):
    logf.write(time.strftime('[%Y-%m-%d %H:%M:%S] ') + msg + '\n')

# matikan instance lama (via pid file server) bila ada
def kill_old():
    try:
        with open('/tmp/mountstore-server.pid') as f:
            old = int(f.read().strip())
        os.kill(old, signal.SIGTERM)
        time.sleep(1)
    except Exception:
        pass

kill_old()
log('supervisor started, launching mountstore...')

while True:
    try:
        with open(LOG, 'a') as lf:
            p = subprocess.Popen(
                ['/home/z/my-project/bin/mountstore'],
                cwd='/home/z/my-project/mount-store',
                env=env,
                stdout=lf,
                stderr=subprocess.STDOUT,
                preexec_fn=os.setsid,
            )
        with open('/tmp/mountstore-server.pid', 'w') as f:
            f.write(str(p.pid))
        log('mountstore pid=%d' % p.pid)
        rc = p.wait()
        log('mountstore exited rc=%s; restart dalam 2 detik' % rc)
    except Exception as e:
        log('error: %s' % e)
    time.sleep(2)
