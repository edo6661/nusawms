#!/usr/bin/env sh
# Daily demo reset script for NusaWMS
# Recommended UTC cron schedule for 03:00 WIB (Asia/Jakarta):
#   0 20 * * * /path/to/wms/scripts/demo-daily-reset.sh >> /path/to/wms/logs/demo-reset.log 2>&1
set -eu

SCRIPT_DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
REPO_ROOT="$(CDPATH= cd -- "$SCRIPT_DIR/.." && pwd)"
LOG_DIR="$REPO_ROOT/logs"
mkdir -p "$LOG_DIR"

TIMESTAMP="$(TZ=Asia/Jakarta date '+%Y-%m-%d %H:%M:%S WIB')"
echo "[$TIMESTAMP] Starting NusaWMS daily demo reset..."

if command -v docker >/dev/null 2>&1 && docker ps --format '{{.Names}}' | grep -qx 'nusawms-backend'; then
  docker exec nusawms-backend /app/seed --reset
else
  cd "$REPO_ROOT/backend"
  go run ./cmd/seed --reset
fi

TIMESTAMP_END="$(TZ=Asia/Jakarta date '+%Y-%m-%d %H:%M:%S WIB')"
echo "[$TIMESTAMP_END] NusaWMS daily demo reset completed."
