#!/usr/bin/env bash
# Run from any directory; Ctrl+C stops the foreground Go server.
set -euo pipefail

PROJECT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

export CANVAS_BACKEND_ADDR="${CANVAS_BACKEND_ADDR:-127.0.0.1:8080}"
export CANVAS_BACKEND_DATA_DIR="$PROJECT_DIR/.local/project-workbench-debug"
export GOCACHE="$PROJECT_DIR/.local/cache/go-build"
export GOMODCACHE="$PROJECT_DIR/.local/cache/go-mod"

cd "$PROJECT_DIR/backend"
printf 'Starting backend at %s (Ctrl+C to stop)\n' "$CANVAS_BACKEND_ADDR"
exec go run ./cmd/server
