#!/usr/bin/env bash
# Smoke reproduction (about 3 minutes, one machine): builds everything, starts
# the local testbed, and runs a short coherence experiment comparing CH-BL as
# deployed, CH-BL with local tracking, plain consistent hashing and CoLA.
# Expect: CH-BL as deployed reports stale reads; the others report 0.
#   bash scripts/smoke.sh            # results in /tmp/chash-smoke
#   MEMCACHED=1 KEYS=1000000 bash scripts/smoke.sh   # against real memcached (needs >= 8 MB per server)
#   BENCH_ARGS='-db-versions assign' bash scripts/smoke.sh   # the store orders writes (commit order)
set -eu
cd "$(dirname "$0")/.."
BIN=/tmp/chbin
OUT=${OUT:-/tmp/chash-smoke}
rm -rf "$OUT" && mkdir -p "$OUT" "$BIN"
go build -o "$BIN/" ./cmd/...
# The testbed runs in its own process group (its trap kills the whole group).
set -m
MEMCACHED=${MEMCACHED:-0} BIN=$BIN NCACHE=9 P=2 LOG=$OUT/logs bash scripts/paper_local.sh > "$OUT/testbed.log" 2>&1 &
TB=$!
set +m
trap 'kill -- -$TB 2>/dev/null; wait $TB 2>/dev/null || true' EXIT
sleep 3
"$BIN/bench" -exp smoke -out "$OUT" -sizes data/value_sizes_cluster34.txt \
  -proxies 127.0.0.1:9000,127.0.0.1:9010 -proxy-admins 127.0.0.1:9001,127.0.0.1:9011 \
  -keys ${KEYS:-100000} -ns 8 -cache-svc 500us -workers 128 -warm 10 -dur 10 -tau 10 \
  -specs chbl-e0.25+naive,chbl-e0.25,memento,cola -alphas 0.99 -reads 0.9 -rates ${RATES:-3000} -reps ${REPS:-1} \
  ${BENCH_ARGS:-}
python3 - "$OUT/smoke_summary.csv" <<'PY'
import csv, sys
rows = list(csv.DictReader(open(sys.argv[1])))
print(f"{'scheme':22} {'stale/1e6':>10} {'hit':>6} {'db reads/s':>10}")
for r in rows:
    print(f"{r['spec']:22} {float(r['stale_per_million']):10.0f} {float(r['hit']):6.3f} {float(r['db_reads']):10.0f}")
PY
echo "manifest: $OUT/smoke_manifest.jsonl ($(wc -l < "$OUT/smoke_manifest.jsonl") runs)"
