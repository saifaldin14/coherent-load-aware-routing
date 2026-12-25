#!/usr/bin/env bash
# Why delete misses, and the adaptive policy's sensitivity, on the first 5M requests of
# every Twitter cluster.   usage: causes_traces.sh <tracetool> <value sizes> <out dir> [parallel]
set -u
export TOOL=$1 SIZES=$2 OUT=$3
export MIRROR=https://cache-datasets.s3.amazonaws.com/cache_trace_twitter_memcache/original
mkdir -p "$OUT"
one() {
  curl -sf "$MIRROR/cluster$1.sort.zst" | zstd -dc 2>/dev/null | head -n 5000000 |
    "$TOOL" -survey "cluster$1" -sizes-in "$SIZES" -windows 1 -causes -explore 0.1,0.25,0.5 > "$OUT/cluster$1.csv" 2> "$OUT/cluster$1.log"
}
export -f one
seq 1 54 | xargs -P "${4:-5}" -I{} bash -c 'one {}'
{ "$TOOL" -causes -explore 0.25 -header; for c in $(seq 1 54); do cat "$OUT/cluster$c.csv"; done; } > "$OUT/causes.csv"
echo "=== CAUSES DONE $(date)"
