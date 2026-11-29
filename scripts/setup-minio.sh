#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
ENV_FILE="$ROOT_DIR/Services/catalog-service/.env"

SAVED_MINIO_ENDPOINT="${MINIO_ENDPOINT-}"
SAVED_MINIO_ACCESS_KEY="${MINIO_ACCESS_KEY-}"
SAVED_MINIO_SECRET_KEY="${MINIO_SECRET_KEY-}"
SAVED_MINIO_BUCKET="${MINIO_BUCKET-}"
SAVED_MINIO_PUBLIC_BUCKET="${MINIO_PUBLIC_BUCKET-}"

if [[ -f "$ENV_FILE" ]]; then
  # shellcheck disable=SC1090
  . "$ENV_FILE"
fi

if [[ -n "$SAVED_MINIO_ENDPOINT" ]]; then MINIO_ENDPOINT="$SAVED_MINIO_ENDPOINT"; fi
if [[ -n "$SAVED_MINIO_ACCESS_KEY" ]]; then MINIO_ACCESS_KEY="$SAVED_MINIO_ACCESS_KEY"; fi
if [[ -n "$SAVED_MINIO_SECRET_KEY" ]]; then MINIO_SECRET_KEY="$SAVED_MINIO_SECRET_KEY"; fi
if [[ -n "$SAVED_MINIO_BUCKET" ]]; then MINIO_BUCKET="$SAVED_MINIO_BUCKET"; fi
if [[ -n "$SAVED_MINIO_PUBLIC_BUCKET" ]]; then MINIO_PUBLIC_BUCKET="$SAVED_MINIO_PUBLIC_BUCKET"; fi

MINIO_ENDPOINT="${MINIO_ENDPOINT:-localhost:9000}"
MINIO_ACCESS_KEY="${MINIO_ACCESS_KEY:-minioadmin}"
MINIO_SECRET_KEY="${MINIO_SECRET_KEY:-minioadmin}"
MINIO_BUCKET="${MINIO_BUCKET:-lahzicart-media}"
MINIO_PUBLIC_BUCKET="${MINIO_PUBLIC_BUCKET:-true}"

case "$(printf '%s' "$MINIO_PUBLIC_BUCKET" | tr '[:upper:]' '[:lower:]')" in
  true|1|yes) PUBLIC_BUCKET=true ;;
  false|0|no) PUBLIC_BUCKET=false ;;
  *)
    echo "MINIO_PUBLIC_BUCKET must be true or false" >&2
    exit 1
    ;;
esac

if ! command -v mc >/dev/null 2>&1; then
  echo "mc is required to configure MinIO" >&2
  exit 1
fi

if [[ "$MINIO_ENDPOINT" == http://* || "$MINIO_ENDPOINT" == https://* ]]; then
  MINIO_URL="$MINIO_ENDPOINT"
else
  MINIO_URL="http://$MINIO_ENDPOINT"
fi

for _ in $(seq 1 30); do
  if mc alias set lahzicart "$MINIO_URL" "$MINIO_ACCESS_KEY" "$MINIO_SECRET_KEY" >/dev/null 2>&1; then
    break
  fi
  sleep 1
done

if ! mc alias list lahzicart >/dev/null 2>&1; then
  echo "Could not connect to MinIO at $MINIO_URL" >&2
  exit 1
fi

mc mb --ignore-existing "lahzicart/$MINIO_BUCKET"
if [[ "$PUBLIC_BUCKET" == true ]]; then
  mc anonymous set download "lahzicart/$MINIO_BUCKET"
else
  mc anonymous set none "lahzicart/$MINIO_BUCKET"
fi

echo "MinIO bucket ready: $MINIO_BUCKET"
