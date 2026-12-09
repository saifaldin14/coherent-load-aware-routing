#!/usr/bin/env bash
# Local testbed for the paper prototype: membership, emulated store, P
# selective proxies, the controller and NCACHE cache servers on this machine.
# It runs in the foreground; stop it with Ctrl-C (all children are stopped).
#
#   go build -o /tmp/chbin/ ./cmd/...
#   BIN=/tmp/chbin NCACHE=17 P=2 bash scripts/paper_local.sh
#   MEMCACHED=1 ... uses real memcached (>= 1.6) instead of the emulated cache servers
#   /tmp/chbin/bench -proxies 127.0.0.1:9000,127.0.0.1:9010 -proxy-admins 127.0.0.1:9001,127.0.0.1:9011 ...
set -u
BIN=${BIN:-/tmp/chbin}
NCACHE=${NCACHE:-17}
P=${P:-2}
LOG=${LOG:-/tmp/chash-paper-local}
mkdir -p "$LOG"
trap 'kill 0' EXIT INT TERM
"$BIN/membership" -listen :9100 -timeout 1500ms > "$LOG/membership.log" 2>&1 &
"$BIN/backend" -listen :9200 -service 5ms -concurrency 32 ${PG:+-pg "$PG"} > "$LOG/backend.log" 2>&1 &
sleep 0.5
PADM=""
for ((i = 0; i < P; i++)); do
  "$BIN/sproxy" -listen :$((9000 + 10 * i)) -admin :$((9001 + 10 * i)) -membership 127.0.0.1:9100 \
    -backend 127.0.0.1:9200 > "$LOG/sproxy$i.log" 2>&1 &
  PADM="$PADM${PADM:+,}127.0.0.1:$((9001 + 10 * i))"
done
"$BIN/controller" -admin :9400 -membership 127.0.0.1:9100 -proxies "$PADM" > "$LOG/controller.log" 2>&1 &
for ((i = 0; i < NCACHE; i++)); do
  if [ "${MEMCACHED:-0}" = 1 ]; then
    # Real memcached (one thread each) behind the admin/membership shim.
    memcached -p $((11300 + i)) -U 0 -l 127.0.0.1 -m 64 -t 1 > "$LOG/memcached$i.log" 2>&1 &
    "$BIN/mcshim" -id $i -memcached 127.0.0.1:$((11300 + i)) -admin :$((9301 + 2 * i)) \
      -membership 127.0.0.1:9100 > "$LOG/cache$i.log" 2>&1 &
  else
    "$BIN/cacheserver" -id $i -listen :$((9300 + 2 * i)) -admin :$((9301 + 2 * i)) \
      -membership 127.0.0.1:9100 > "$LOG/cache$i.log" 2>&1 &
  fi
done
echo "testbed up (logs in $LOG)"
wait
