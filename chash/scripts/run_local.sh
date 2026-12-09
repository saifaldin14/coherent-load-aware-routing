#!/usr/bin/env bash
# Starts the whole testbed as local processes (no Docker, no netem), for
# development and quick checks. Usage: scripts/run_local.sh [num_cache_servers]
# The PIDs are written to /tmp/chash-local/pids.
set -euo pipefail
cd "$(dirname "$0")/.."
N=${1:-17}
BIN=/tmp/chash-local/bin
mkdir -p "$BIN"
go build -o "$BIN/" ./cmd/...
: > /tmp/chash-local/pids
start() { "$@" > "/tmp/chash-local/$(basename "$1")-$RANDOM.log" 2>&1 & echo $! >> /tmp/chash-local/pids; }

start "$BIN/membership" -listen :9100 -timeout 1500ms
start "$BIN/backend" -listen :9200 -service 5ms -concurrency 32
sleep 0.3
for i in $(seq 0 $((N - 1))); do
  start "$BIN/cacheserver" -id "$i" -listen ":$((9300 + 2 * i))" -admin ":$((9301 + 2 * i))" \
    -membership 127.0.0.1:9100
done
start "$BIN/proxy" -listen :9000 -admin :9001 -membership 127.0.0.1:9100 -backend 127.0.0.1:9200
sleep 1
echo "testbed up: $N cache servers; pids in /tmp/chash-local/pids"
