#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
PID_FILE="$ROOT_DIR/.minio-data/minio.pid"

if [[ ! -f "$PID_FILE" ]]; then
  echo "MinIO is not running"
  exit 0
fi

PID="$(cat "$PID_FILE")"
COMMAND="$(ps -p "$PID" -o command= 2>/dev/null || true)"
if kill -0 "$PID" >/dev/null 2>&1 && [[ "$COMMAND" == *"minio server"* ]]; then
  kill "$PID"
  for _ in $(seq 1 20); do
    if ! kill -0 "$PID" >/dev/null 2>&1; then
      break
    fi
    sleep 0.25
  done
fi
rm -f "$PID_FILE"
echo "MinIO stopped"
