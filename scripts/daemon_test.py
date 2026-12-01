import os, sys, time

# Double-fork daemon: lepas dari process group/session, jadi anak init
if os.fork() > 0:
    sys.exit(0)
os.setsid()
if os.fork() > 0:
    sys.exit(0)
# detach stdio
sys.stdout.flush(); sys.stderr.flush()
devnull = os.open(os.devnull, os.O_RDWR)
os.dup2(devnull, 0); os.dup2(devnull, 1); os.dup2(devnull, 2)

# heartbeat ke file supaya bisa dicek apakah masih hidup
while True:
    with open('/tmp/daemon_hb.txt', 'a') as f:
        f.write(time.strftime('%H:%M:%S') + '\n')
    time.sleep(5)
