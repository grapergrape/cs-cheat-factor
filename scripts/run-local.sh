#!/usr/bin/env sh
set -eu

cd "$(dirname "$0")/.."

if ! command -v go >/dev/null 2>&1; then
  echo "Go is not installed. Install Go 1.24+ or use Docker Compose." >&2
  exit 1
fi

if [ -f .env ]; then
  set -a
  # shellcheck disable=SC1091
  . ./.env
  set +a
fi

printf '%s\n' "Starting CS2 Demo Reviewer at http://${ADDR:-127.0.0.1:8080}"
exec go run ./cmd/server
