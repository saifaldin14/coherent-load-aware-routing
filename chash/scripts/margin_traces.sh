#!/usr/bin/env bash
# The adaptive policy at several margins on 5M requests of every Twitter cluster.
#   usage: margin_traces.sh <tracetool> <value sizes> <out dir> <requests to skip> [parallel]
set -u
export TOOL=$1 SIZES=$2 OUT=$3 FROM=$(($4 + 1))
export MIRROR=https://cache-datasets.s3.amazonaws.com/cache_trace_twitter_memcache/original
mkdir -p "$OUT"
one() {
  curl -sf "$MIRROR/cluster$1.sort.zst" | zstd -dc 2>/dev/null | tail -n +$FROM | head -n 5000000 |
    "$TOOL" -survey "cluster$1" -sizes-in "$SIZES" -windows 1 -margin -explore 0.1,0.25,0.5 > "$OUT/cluster$1.csv" 2> "$OUT/cluster$1.log"
}
export -f one
seq 1 54 | xargs -P "${5:-5}" -I{} bash -c 'one {}'
{ "$TOOL" -margin -explore 0.25 -header; for c in $(seq 1 54); do cat "$OUT/cluster$c.csv"; done; } > "$OUT/margin.csv"
echo "=== MARGIN DONE $(date)"
