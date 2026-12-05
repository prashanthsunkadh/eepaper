#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

echo "==> [1/3] Building code-split React + Vite frontend..."
cd "$ROOT_DIR/web"
if [ ! -d "node_modules" ]; then
  npm install
fi
npm run build

echo "==> [2/3] Compiling Linux single-binary monoliths (amd64 & arm64)..."
cd "$ROOT_DIR/backend"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o "$ROOT_DIR/ee-paper-linux-amd64" ./cmd/eepaper
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="-s -w" -o "$ROOT_DIR/ee-paper-linux-arm64" ./cmd/eepaper
chmod +x "$ROOT_DIR/ee-paper-linux-amd64" "$ROOT_DIR/ee-paper-linux-arm64"

if [ "${1:-}" = "--all" ]; then
  echo "==> [3/3] Cross-compiling Windows binary (ee-paper.exe)..."
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o "$ROOT_DIR/ee-paper.exe" ./cmd/eepaper
fi

echo ""
echo "Build Complete!"
ls -lh "$ROOT_DIR"/ee-paper*
