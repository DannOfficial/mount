#!/bin/bash
# Local dev server for MOUNT STORE UI/flow testing on :3003
# - Mock Kasera gateway on :9099 (scripts/mock_kasera.py)
# - DB seeded fresh from embedded catalog
# - WhatsApp bot + workers disabled
export PATH=/home/z/my-project/tools/go/bin:$PATH
export GOROOT=/home/z/my-project/tools/go
export GOMODCACHE=/home/z/my-project/tools/gomodcache

RUNTIME=/tmp/mounttest
rm -rf "$RUNTIME"
mkdir -p "$RUNTIME"

cd /home/z/my-project/mount-repo || exit 1

export APP_ENV=development
export APP_URL=http://localhost:3003
export PORT=3003
export DB_PATH="$RUNTIME/mount_store.db"
export UPLOADS_DIR="$RUNTIME/uploads"
export BOT_ENABLED=false
export WORKER_INTERVAL_SECONDS=86400
export SYNC_INTERVAL_MINUTES=525600
export PAYMENT_MODE=live
export KASERA_API_KEY=kp_live_mock_local_test_key
export KASERA_BASE_URL=http://127.0.0.1:9099/v1
export KASERA_WEBHOOK_SECRET=ksr_test_whsec_mountstorelocal
export CLOUDFLARE_TURNSTILE_EXPECTED_HOSTNAME=localhost,127.0.0.1
export GIN_MODE=release
export SERVERLESS=1

exec /home/z/my-project/bin/mountstore-dev
