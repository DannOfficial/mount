#!/usr/bin/env python3
"""Generate a valid ms_cf_gate cookie for local testing (reads APP_SECRET from env file, never prints it)."""
import hmac, hashlib, time, sys, os

ENV_PATH = "/tmp/my-project/.env"
OUT = "/tmp/test_cookie.txt"


def read_env_key(key: str) -> str:
    with open(ENV_PATH, "r", encoding="utf-8") as fh:
        for line in fh:
            line = line.strip()
            if line.startswith(key + "="):
                return line.split("=", 1)[1].strip().strip('"').strip("'")
    return ""


def main():
    secret = read_env_key("APP_SECRET")
    if not secret:
        print("APP_SECRET not found", file=sys.stderr)
        sys.exit(1)
    expiry = int(time.time()) + 30 * 24 * 3600
    sig = hmac.new(secret.encode(), f"cf-gate:{expiry}".encode(), hashlib.sha256).hexdigest()
    cookie = f"ms_cf_gate={expiry}.{sig}"
    with open(OUT, "w") as fh:
        fh.write(cookie)
    os.chmod(OUT, 0o600)
    print("cookie written to", OUT)


if __name__ == "__main__":
    main()
