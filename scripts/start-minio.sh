#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
ENV_FILE="$ROOT_DIR/Services/catalog-service/.env"
DATA_DIR="$ROOT_DIR/.minio-data"
PID_FILE="$DATA_DIR/minio.pid"
LOG_FILE="$DATA_DIR/minio.log"

SAVED_MINIO_ACCESS_KEY="${MINIO_ACCESS_KEY-}"
SAVED_MINIO_SECRET_KEY="${MINIO_SECRET_KEY-}"
SAVED_MINIO_ADDRESS="${MINIO_ADDRESS-}"
SAVED_MINIO_CONSOLE_ADDRESS="${MINIO_CONSOLE_ADDRESS-}"

if [[ -f "$ENV_FILE" ]]; then
  # shellcheck disable=SC1090
  . "$ENV_FILE"
fi

if [[ -n "$SAVED_MINIO_ACCESS_KEY" ]]; then MINIO_ACCESS_KEY="$SAVED_MINIO_ACCESS_KEY"; fi
if [[ -n "$SAVED_MINIO_SECRET_KEY" ]]; then MINIO_SECRET_KEY="$SAVED_MINIO_SECRET_KEY"; fi
if [[ -n "$SAVED_MINIO_ADDRESS" ]]; then MINIO_ADDRESS="$SAVED_MINIO_ADDRESS"; fi
if [[ -n "$SAVED_MINIO_CONSOLE_ADDRESS" ]]; then MINIO_CONSOLE_ADDRESS="$SAVED_MINIO_CONSOLE_ADDRESS"; fi

if ! command -v minio >/dev/null 2>&1; then
  echo "minio is required" >&2
  exit 1
fi

if [[ -f "$PID_FILE" ]]; then
  PID="$(cat "$PID_FILE")"
  COMMAND="$(ps -p "$PID" -o command= 2>/dev/null || true)"
  if kill -0 "$PID" >/dev/null 2>&1 && [[ "$COMMAND" == *"minio server"* ]]; then
    echo "MinIO is already running"
    exit 0
  fi
  rm -f "$PID_FILE"
fi

export MINIO_ROOT_USER="${MINIO_ACCESS_KEY:-minioadmin}"
export MINIO_ROOT_PASSWORD="${MINIO_SECRET_KEY:-minioadmin}"
MINIO_ADDRESS="${MINIO_ADDRESS:-127.0.0.1:9000}"
MINIO_CONSOLE_ADDRESS="${MINIO_CONSOLE_ADDRESS:-127.0.0.1:9001}"

mkdir -p "$DATA_DIR"
cd "$ROOT_DIR"
nohup minio server .minio-data --address "$MINIO_ADDRESS" --console-address "$MINIO_CONSOLE_ADDRESS" >"$LOG_FILE" 2>&1 &
PID=$!
echo "$PID" >"$PID_FILE"

for _ in $(seq 1 30); do
  if curl -fsS --max-time 1 "http://$MINIO_ADDRESS/minio/health/live" >/dev/null 2>&1; then
    echo "MinIO started at http://$MINIO_ADDRESS"
    exit 0
  fi
  if ! kill -0 "$PID" >/dev/null 2>&1; then
    break
  fi
  sleep 1
done

rm -f "$PID_FILE"
echo "MinIO failed to start; see $LOG_FILE" >&2
exit 1
