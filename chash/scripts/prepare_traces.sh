#!/usr/bin/env bash
# Recreates the two trace inputs of the paper (RQ4): the first 5 million
# requests of Twitter cache clusters 34 and 7 (Yang et al., OSDI 2020), from the
# public copies at CMU PDL, and checks them against the SHA-256 of the files the
# experiments used.
#   TRACES=/tmp/traces bash scripts/prepare_traces.sh
# Needs curl and zstd. The queue scripts read the files from $TRACES.
set -eu
T=${TRACES:-/tmp/traces}
URL=https://ftp.pdl.cmu.edu/pub/datasets/twemcacheWorkload/open_source
mkdir -p "$T"
sum() { if command -v sha256sum > /dev/null; then sha256sum "$1"; else shasum -a 256 "$1"; fi | cut -d' ' -f1; }
for c in 34:b45f015943436773128ce7106bc31e866f1c9b8c066ed51e2f9b46b53d94c79a \
         7:0215d1d3963b03c15d077c8bb8b541433f0f04c7d09141450ae6e7ea50313ff7; do
  n=${c%%:*}
  want=${c#*:}
  f="$T/c$n.head5M.csv"
  if [ ! -s "$f" ] || [ "$(sum "$f")" != "$want" ]; then
    echo "downloading cluster $n (streams until 5M lines)"
    # head closes the pipe after 5M lines, so curl and zstd stop early.
    curl -s "$URL/cluster$n.sort.zst" | zstd -dc 2> /dev/null | head -n 5000000 > "$f" || true
  fi
  got=$(sum "$f")
  if [ "$got" = "$want" ]; then
    echo "c$n.head5M.csv ok"
  else
    echo "c$n.head5M.csv: checksum $got, expected $want" >&2
    exit 1
  fi
done
