#!/usr/bin/env bash
cd /home/z/my-project/mount-repo
set -a; source ./.env; set +a
export APP_ENV=production
export APP_URL=http://localhost:3003
export PORT=3003
export GIN_MODE=release
export TRUST_PROXY=false
export PAYMENT_MODE=test
export KASERA_API_KEY=kp_test_localmock
export KASERA_BASE_URL=http://127.0.0.1:9099/v1
export KASERA_WEBHOOK_SECRET=ksr_test_whsec_mountstorelocal
export CLOUDFLARE_TURNSTILE_SITE_KEY=0x4AAAAAAGSbz1MGSACfyqtz
export CLOUDFLARE_TURNSTILE_SECRET_KEY=0x4AAAAAAGSbzwfkrgpwKZlYfkzFDwoFP8g
export CLOUDFLARE_TURNSTILE_EXPECTED_HOSTNAME=localhost,127.0.0.1
export BOT_ENABLED=true
mkdir -p storage
nohup /tmp/mountstore-test-bin >> /tmp/mount-dev.log 2>&1 &
echo $! > /tmp/mount-dev.pid
sleep 3
curl -s -o /dev/null -w "healthz: %{http_code}\n" http://localhost:3003/healthz
