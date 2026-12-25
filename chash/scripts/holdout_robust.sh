#!/usr/bin/env bash
# The held-out comparison again, with value sizes known only from the past and with TTLs.
#   usage: holdout_robust.sh <tracetool> <value sizes> <out dir> [parallel]
set -u
export TOOL=$1 SIZES=$2 OUT=$3
export MIRROR=https://cache-datasets.s3.amazonaws.com/cache_trace_twitter_memcache/original
mkdir -p "$OUT"
one() {
  curl -sf "$MIRROR/cluster$1.sort.zst" | zstd -dc 2>/dev/null | tail -n +50000001 | head -n 5000000 |
    "$TOOL" -survey "cluster$1" -sizes-in "$SIZES" -windows 1 -robust -explore 0.1,0.25,0.5 > "$OUT/cluster$1.csv" 2> "$OUT/cluster$1.log"
}
export -f one
seq 1 54 | xargs -P "${4:-5}" -I{} bash -c 'one {}'
{ "$TOOL" -robust -explore 0.25 -header; for c in $(seq 1 54); do cat "$OUT/cluster$c.csv"; done; } > "$OUT/robust.csv"
echo "=== ROBUST DONE $(date)"
