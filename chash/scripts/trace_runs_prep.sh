#!/usr/bin/env bash
# Fetch the clusters chosen by scripts/select_clusters.py (first 5M requests), check
# them against the survey's checksums, and predict the database reads of the
# cluster runs: same requests, 2.4M warm-up and 600k measured requests (60 s at
# 40,000/s, then 30 s at 20,000/s), one server, and a cache of at least 64 MB.
#   usage: trace_runs_prep.sh <tracetool> <value sizes> <survey sha256> <trace dir> <out csv> cluster...
set -eu
TOOL=$1 SIZES=$2 SUMS=$3 DIR=$4 OUT=$5
shift 5
MIRROR=https://cache-datasets.s3.amazonaws.com/cache_trace_twitter_memcache/original
mkdir -p "$DIR"
"$TOOL" -header > "$OUT"
for name in "$@"; do
  c=${name#cluster}
  f=$DIR/c$c.head5M.csv
  [ -s "$f" ] || { curl -sf "$MIRROR/$name.sort.zst" | zstd -dc 2>/dev/null | head -n 5000000 > "$f"; } || true
  want=$(awk -v n="$name" '$1==n {print $2}' "$SUMS")
  got=$(sha256sum < "$f" | cut -d' ' -f1)
  [ "$want" = "$got" ] || { echo "$name: checksum mismatch" >&2; exit 1; }
  "$TOOL" -survey "$name" -sizes-in "$SIZES" -windows 1 -warm 2400000 -measure 600000 -min-cap $((64 << 20)) < "$f" >> "$OUT"
  echo "$name ok, largest value $(awk -F, '$4+0>m {m=$4+0} END {print m}' "$f") bytes" >&2
done
