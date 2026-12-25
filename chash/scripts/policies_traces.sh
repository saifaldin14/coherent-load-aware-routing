#!/usr/bin/env bash
# Fixed actions, online policy and object-level policies on the held-out part of the Twitter
# clusters, and the sequences of two clusters (paper/REGISTRATIONS.md, "A second company, ...").
#   usage: policies_traces.sh <tracetool> <value sizes> <out dir> [parallel]
set -u
export TOOL=$1 SIZES=$2 OUT=$3
J=${4:-4}
export MIRROR=https://cache-datasets.s3.amazonaws.com/cache_trace_twitter_memcache/original
LOSE=${LOSE:-"48 30 20"} GAIN=${GAIN:-"32 39 38"} # installing loses and saves most on the held-out part
export KEEP=" $LOSE $GAIN "
mkdir -p "$OUT"
one() {
  local c=$1 keep=/dev/null
  case "$KEEP" in *" $c "*) keep=$OUT/cluster$c.csv ;; esac
  curl -sf "$MIRROR/cluster$c.sort.zst" | zstd -dc 2>/dev/null | tail -n +50000001 | head -n 5000000 |
    tee >(sha256sum | cut -d' ' -f1 > "$OUT/cluster$c.sha256") "$keep" |
    "$TOOL" -survey "cluster$c" -sizes-in "$SIZES" -windows 1 -policies -explore 0.1,0.25,0.5 > "$OUT/cluster$c.pol" 2> "$OUT/cluster$c.log"
  echo "cluster$c rows=$(wc -l < "$OUT/cluster$c.pol") $(date +%T)"
}
export -f one
seq 1 54 | xargs -P "$J" -I{} bash -c 'one {}'
sleep 5
{ "$TOOL" -policies -explore 0.25 -header; for c in $(seq 1 54); do cat "$OUT/cluster$c.pol"; done; } > "$OUT/policies.csv"
for c in $(seq 1 54); do echo "cluster$c $(cat "$OUT/cluster$c.sha256")"; done > "$OUT/policies_sha256.txt"
echo "=== POLICIES DONE $(date)"
echo "first,second,block,db_delete,db_update,db_allocate,db_adaptive,action" > "$OUT/switch.csv"
for a in $LOSE; do for b in $GAIN; do echo "$a $b"; echo "$b $a"; done; done |
  xargs -P "$J" -L1 bash -c '"$TOOL" -sizes-in "$SIZES" -switch "$OUT/cluster$0.csv,$OUT/cluster$1.csv" > "$OUT/sw_$0_$1.out" 2>> "$OUT/switch.log"'
cat "$OUT"/sw_*.out >> "$OUT/switch.csv"
echo "=== SWITCH DONE $(date)"
