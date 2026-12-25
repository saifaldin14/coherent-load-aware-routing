#!/usr/bin/env bash
# The paper's main finding on the trace samples in data/twitter: database reads under delete,
# update, install and the online policy. Expected output: paper/REPRODUCE.md, section A.
#   usage: quick_check.sh <tracetool binary>
set -eu
TOOL=$1
cd "$(dirname "$0")/.."
"$TOOL" -explore 0.25 -header
for c in 12 34 52; do
  "$TOOL" -survey "cluster$c" -sizes-in data/value_sizes_cluster34.txt -windows 1 -warm 50000 -measure 50000 \
    -explore 0.25 < "data/twitter/cluster$c.sample.csv" 2> /dev/null | grep ',empty,'
done
