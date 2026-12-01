#!/bin/bash
# MOUNT STORE local server starter (daemonized, survives session recycle)
BIN=/home/z/my-project/bin/mountstore
DIR=/home/z/my-project/mount-store
LOG=/home/z/my-project/scripts/server.log
mkdir -p "$DIR/storage" /home/z/my-project/scripts

cd "$DIR" || exit 1
export PORT=3000
export DB_PATH="$DIR/storage/mount_store.db"
export BOT_DB="$DIR/storage/bot.db"
export BOT_WA_DB="$DIR/storage/whatsapp.db"
export BOT_ENABLED=true
export APP_URL="http://localhost:3000"

# Already running?
if curl -s -o /dev/null --max-time 5 http://localhost:3000/; then
  echo "ALREADY_UP"
  exit 0
fi

setsid nohup "$BIN" >> "$LOG" 2>&1 < /dev/null &
disown
echo "STARTED pid=$!"
