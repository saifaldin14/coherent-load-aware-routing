#!/usr/bin/env bash
# Offline survey of the 54 Twitter clusters (paper/REGISTRATIONS.md, "Update or delete").
# Streams the first 5M requests of each from the cacheMon mirror; stores no trace.
#   usage: survey_traces.sh <tracetool binary> <value sizes> <out dir> [parallel]
set -u
export TOOL=$1 SIZES=$2 OUT=$3
J=${4:-8}
export MIRROR=https://cache-datasets.s3.amazonaws.com/cache_trace_twitter_memcache/original
mkdir -p "$OUT"

one() {
  local c=$1
  curl -sf "$MIRROR/cluster$c.sort.zst" | zstd -dc 2>/dev/null | head -n 5000000 |
    tee >(sha256sum | cut -d' ' -f1 > "$OUT/cluster$c.sha256") |
    "$TOOL" -survey "cluster$c" -sizes-in "$SIZES" > "$OUT/cluster$c.csv" 2> "$OUT/cluster$c.log"
  echo "cluster$c rows=$(head -1 "$OUT/cluster$c.csv" | cut -d, -f3) $(date +%T)"
}
export -f one

seq 1 54 | xargs -P "$J" -I{} bash -c 'one {}'
sleep 5
{ "$TOOL" -header; for c in $(seq 1 54); do cat "$OUT/cluster$c.csv"; done; } > "$OUT/survey.csv"
for c in $(seq 1 54); do echo "cluster$c $(cat "$OUT/cluster$c.sha256")"; done > "$OUT/survey_sha256.txt"
echo "=== SURVEY DONE $(date)"
