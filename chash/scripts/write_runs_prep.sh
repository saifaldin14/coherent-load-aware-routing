#!/usr/bin/env bash
# Fetch the clusters of paper_queue_wr.sh, check them against the survey's checksums, and
# predict their database reads on the requests the runs measure (empty start, one server).
#   usage: write_runs_prep.sh <tracetool> <value sizes> <survey sha256> <trace dir> <out csv> cluster...
set -eu
TOOL=$1 SIZES=$2 SUMS=$3 DIR=$4 OUT=$5
shift 5
MIRROR=https://cache-datasets.s3.amazonaws.com/cache_trace_twitter_memcache/original
"$TOOL" -explore 0.25 -header > "$OUT"
for name in "$@"; do
  c=${name#cluster} f=$DIR/c${name#cluster}.head5M.csv
  [ -s "$f" ] || { curl -sf "$MIRROR/$name.sort.zst" | zstd -dc 2>/dev/null | head -n 5000000 > "$f"; } || true
  [ "$(awk -v n="$name" '$1==n {print $2}' "$SUMS")" = "$(sha256sum < "$f" | cut -d' ' -f1)" ] || { echo "$name: checksum mismatch" >&2; exit 1; }
  "$TOOL" -survey "$name" -sizes-in "$SIZES" -windows 1 -warm 2400000 -measure 600000 -min-cap $((64 << 20)) -explore 0.25 < "$f" | grep ',empty,' >> "$OUT"
done
