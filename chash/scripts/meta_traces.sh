#!/usr/bin/env bash
# The write actions on Meta's key-value cache trace of 2024, one workload per application
# (paper/REGISTRATIONS.md, "A second company, ..."). Streams the five days; needs about 6 GB in <out dir>.
#   usage: meta_traces.sh <tracetool> <value sizes> <out dir> [parallel]
set -euo pipefail
export TOOL=$1 SIZES=$2 OUT=$3
J=${4:-4}
MIRROR=https://cache-datasets.s3.amazonaws.com/cache_dataset_txt/2022_metaKV/kvcache_202401
MID=604254471 # first op_time + 2.5 days
ulimit -n 4096
mkdir -p "$OUT/parts"
test ! -e "$OUT/meta.tmp" || { echo "Use a fresh output directory" >&2; exit 1; }
for d in 1 2 3 4 5; do curl -sf "$MIRROR/kvcache_traces_$d.csv.zst" | tee >(sha256sum | cut -d' ' -f1 > "$OUT/day$d.sha256") | zstd -dc; done |
  "$TOOL" -meta-split "$OUT/parts" -meta-mid $MID -rows 5000000 > "$OUT/parts.csv" 2> "$OUT/split.log"
echo "=== SPLIT DONE $(wc -l < "$OUT/parts.csv") parts $(date)"
run() { # variant, cache sizes, output
  export VAR=$1 FR=$2
  cut -d, -f1 "$OUT/parts.csv" | xargs -P "$J" -I{} bash -c '"$TOOL" -meta-run "$OUT/parts/{}.bin" -meta-variant "${VAR/main/}" ${EXTRA:-} -sizes-in "$SIZES" -explore "$FR" > "$OUT/{}.pol" 2>> "$OUT/run.log"'
  for p in $(cut -d, -f1 "$OUT/parts.csv"); do sed "s/^/$VAR,/" "$OUT/$p.pol"; done >> "$OUT/$3"
}
H=$("$TOOL" -policies -explore 0.25 -header)
echo "$H" > "$OUT/meta.csv"
run "" 0.1,0.25,0.5 meta.tmp
sed 's/^,//' "$OUT/meta.tmp" >> "$OUT/meta.csv"
for d in 1 2 3 4 5; do echo "kvcache_traces_$d.csv.zst $(cat "$OUT/day$d.sha256")"; done > "$OUT/meta_sha256.txt"
echo "=== META DONE $(date)"
echo "variant,$H" > "$OUT/meta_variants.csv"
for v in shuffled allsets nosets; do run $v 0.25 meta_variants.csv; done
echo "=== VARIANTS DONE $(date)"
echo "variant,$H" > "$OUT/meta_timing.csv"
for v in same prior; do run "$v" 0.25 meta_timing.csv; done
echo "=== TIMING DONE $(date)"
echo "variant,$H" > "$OUT/meta_anchored.csv"
export EXTRA=-meta-anchored
for v in main same prior allsets nosets; do run "$v" 0.25 meta_anchored.csv; done
echo "=== ANCHORED DONE $(date)"
