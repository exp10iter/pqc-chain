#!/data/data/com.termux/files/usr/bin/bash
set -eu

cd "$(dirname "$0")/.."

TEMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TEMP_DIR"' EXIT

STATE_FILE="$TEMP_DIR/registry.json"

echo "=== PROCESS 1: SAVE ==="
go run ./cmd/pos-recovery-test save "$STATE_FILE"

echo
echo "=== PROCESS 2: RESTART AND RESTORE ==="
go run ./cmd/pos-recovery-test load "$STATE_FILE"

echo
echo "=== ALL RECOVERY CHECKS PASSED ==="
