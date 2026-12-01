#!/usr/bin/env python3
import os, sys, time
pidfile = "/tmp/mount-dev.pid"
try:
    with open(pidfile) as f:
        os.kill(int(f.read().strip()), 15)
    time.sleep(1)
except Exception:
    pass
if os.fork() > 0:
    sys.exit(0)
os.setsid()
if os.fork() > 0:
    sys.exit(0)
os.chdir("/home/z/my-project/mount-repo")
for key, value in {
    "APP_ENV": "production", "APP_URL": "http://localhost:3003", "PORT": "3003",
    "GIN_MODE": "release", "TRUST_PROXY": "false",
    "PAYMENT_MODE": "test", "KASERA_API_KEY": "kp_test_localmock",
    "KASERA_BASE_URL": "http://127.0.0.1:9099/v1",
    "KASERA_WEBHOOK_SECRET": "ksr_test_whsec_mountstorelocal",
    "CLOUDFLARE_TURNSTILE_EXPECTED_HOSTNAME": "localhost,127.0.0.1",
    "BOT_ENABLED": "true",
}.items():
    os.environ[key] = value
with open("/tmp/mount-dev.log", "ab", 0) as log:
    os.dup2(log.fileno(), 1)
    os.dup2(log.fileno(), 2)
    fd = os.open("/dev/null", os.O_RDONLY)
    os.dup2(fd, 0)
with open(pidfile, "w") as f:
    f.write(str(os.getpid()))
os.execv("/home/z/my-project/mount-repo/bin/mountstore", ["mountstore"])
