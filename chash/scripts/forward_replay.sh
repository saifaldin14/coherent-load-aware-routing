#!/usr/bin/env bash
# Usage: forward_replay.sh <bin dir> <sizes> <Twitter sha256.txt> <new scratch dir>
# Linux, 16 cores, memcached on PATH. Only loopback connections are used by the testbed.
set -euo pipefail
umask 077
bin=$1 sizes=$2 sums=$3 work=$4
out=$work/results
mkdir "$work" "$out"
ulimit -n 16384
clusters=(7 12 19 25 32 43 45 48 52 54)
specs=(memento+wait memento+updall+wait memento+alloc+wait)
bytes=268435456
mirror=https://cache-datasets.s3.amazonaws.com/cache_trace_twitter_memcache/original

prepare() {
  local c=$1 first=$work/first.csv later=$work/c$1.csv
  # The second slice ends well before EOF. Check both lengths and the known prefix hash
  # rather than treating the expected broken pipe on the compressed stream as an error.
  (
    set +o pipefail
    curl -fsSL --retry 2 "$mirror/cluster$c.sort.zst" | zstd -dc |
      awk -v a="$first" -v b="$later" 'NR<=5000000 {print >a} NR>55000000 {print >b} NR==60000000 {exit} END {if (NR!=60000000) exit 1}'
  )
  test "$(wc -l < "$first")" -eq 5000000
  test "$(wc -l < "$later")" -eq 5000000
  test "$(sha256sum < "$first" | cut -d' ' -f1)" = "$(awk -v k="cluster$c" '$1==k {print $2}' "$sums")"
  printf 'cluster%s %s\n' "$c" "$(sha256sum < "$later" | cut -d' ' -f1)" >> "$out/later_sha256.txt"
  "$bin/tracetool" -survey "cluster$c" -sizes-in "$sizes" -windows 1 -warm 2400000 \
    -explore 0 -min-cap "$bytes" < "$first" | grep ',empty,' >> "$out/early.csv"
  rm "$first"
  echo "Prepared cluster$c"
}

"$bin/tracetool" -explore 0 -header > "$out/early.csv"
for c in "${clusters[@]}"; do prepare "$c"; done
awk -F, 'BEGIN {print "cluster,choice"}
  NR>1 {best=$6; a="delete"; if ($7<best) {best=$7; a="update"}; if ($8<best) a="install"; print $1 "," a}
  END {if (NR!=11) exit 1}' "$out/early.csv" > "$out/choices.csv"
sha256sum "$out/choices.csv"

pids=()
start() {
  local log=$1
  shift
  "$@" >> "$work/$log.log" 2>&1 &
  pids+=("$!")
}
stop() {
  local pid
  for pid in "${pids[@]}"; do
    if kill -0 "$pid" 2>/dev/null; then kill "$pid"; fi
    wait "$pid" || true
  done
  pids=()
}
trap stop EXIT
trap 'exit 1' HUP INT TERM
host=127.0.0.1
membership=$host:28100 backend=$host:28200 controller=$host:28400
proxies=$host:28000,$host:28010,$host:28020,$host:28030
admins=$host:28001,$host:28011,$host:28021,$host:28031
app=(taskset -c 2-15)
run() {
  local c=$1 round=$2 spec=$3 i pid
  start membership "${app[@]}" "$bin/membership" -listen "$membership" -timeout 1500ms
  start backend "${app[@]}" "$bin/backend" -listen "$backend" -service 5ms -concurrency 512
  start cache taskset -c 0,1 memcached -l "$host" -p 28300 -U 0 -m 256 -t 1 -c 8192 -o hashpower=21,no_lru_crawler
  sleep 1
  for i in 0 1 2 3; do
    start "proxy$i" "${app[@]}" "$bin/sproxy" -listen "$host:$((28000+10*i))" -admin "$host:$((28001+10*i))" \
      -membership "$membership" -backend "$backend"
  done
  start controller "${app[@]}" "$bin/controller" -admin "$controller" -membership "$membership" -proxies "$admins"
  start shim "${app[@]}" "$bin/mcshim" -id 0 -memcached "$host:28300" -admin "$host:28301" -membership "$membership"
  sleep 2
  for pid in "${pids[@]}"; do kill -0 "$pid"; done
  # bench skips preceding rounds already in the summary. Rotate which action runs first.
  "${app[@]}" "$bin/bench" -exp forward -out "$out" -sizes "$sizes" -proxies "$proxies" -proxy-admins "$admins" \
    -membership "$membership" -backend "$backend" -controller "$controller" -backend-conc 512 -workers 1024 \
    -warm 60 -dur 30 -nproxies 4 -db-versions assign -specs "$spec" -ns 1 -gutter 0 -cache-frac 0 -min-cache "$bytes" \
    -empty-start -rates 20000 -reps "$((round+1))" -arrival-seed "$((1000+10*c+round))" \
    -trace-rules -refill-window 1 -workloads "trace:c$c=$work/c$c.csv"
  stop
}
for round in 0 1 2; do
  for c in "${clusters[@]}"; do
    for pos in 0 1 2; do run "$c" "$round" "${specs[(round+pos)%3]}"; done
  done
  test "$(wc -l < "$out/forward_summary.csv")" -eq "$((1+30*(round+1)))"
  echo "Completed round $((round+1))"
done
