#!/usr/bin/env bash
# Held-out test of the adaptive write policy (paper/REGISTRATIONS.md, "Held-out test").
# Skips the first 50M requests of each Twitter cluster and simulates the next 5M.
#   usage: holdout_traces.sh <tracetool binary> <value sizes> <out dir> [parallel]
set -u
export TOOL=$1 SIZES=$2 OUT=$3
export MIRROR=https://cache-datasets.s3.amazonaws.com/cache_trace_twitter_memcache/original
mkdir -p "$OUT"
one() {
  local c=$1
  curl -sf "$MIRROR/cluster$c.sort.zst" | zstd -dc 2>/dev/null | tail -n +50000001 | head -n 5000000 |
    tee >(sha256sum | cut -d' ' -f1 > "$OUT/cluster$c.sha256") |
    "$TOOL" -survey "cluster$c" -sizes-in "$SIZES" -windows 1 -explore 0.1,0.25,0.5 > "$OUT/cluster$c.csv" 2> "$OUT/cluster$c.log"
  echo "cluster$c lines=$(wc -l < "$OUT/cluster$c.csv") $(date +%T)"
}
export -f one
seq 1 54 | xargs -P "${4:-8}" -I{} bash -c 'one {}'
sleep 5
{ "$TOOL" -explore 0.25 -header; for c in $(seq 1 54); do cat "$OUT/cluster$c.csv"; done; } > "$OUT/holdout.csv"
for c in $(seq 1 54); do echo "cluster$c $(cat "$OUT/cluster$c.sha256")"; done > "$OUT/holdout_sha256.txt"
echo "=== HOLDOUT DONE $(date)"
