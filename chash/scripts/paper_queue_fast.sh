#!/usr/bin/env bash
# Deadline ordering of the remaining paper runs. Replaces paper_queue_pk.sh and
# the flash stage of paper_queue.sh:
#   1. CORE: the runs needed for the Gate 3 decision, most decisive first, with
#      fewer reps/specs where the answer is not in doubt ("=== CORE DONE").
#   2. FILL: the original full run lists; finished runs are skipped, so this only
#      adds the trimmed reps/specs and can be stopped at any time.
#   setsid -f bash paper_queue_fast.sh <bench-pid-to-wait-for> > /tmp/chash-paper/queue_fast.log 2>&1 < /dev/null
set -u
cd ~/chash-mh
H=~/chash-mh/paper_cluster.sh
OUT=/tmp/chash-paper/res
T=/tmp/sa29ali-traces
V=192.168.42.103
E=192.168.42.102
C=192.168.42.104

if [ -n "${1:-}" ]; then
  while kill -0 "$1" 2>/dev/null; do sleep 10; done
fi
echo "=== start $(date)"

restart() {
  bash $H stop > /dev/null
  sleep 2
  env NCACHE=33 PPH=4 PROXY_HOSTS="$1" CACHE=$C "${@:2}" bash $H start | tail -3
}

bench() {
  local exp=$1 pc=$2 pa=$3
  shift 3
  echo "=== $exp $* $(date)"
  taskset -c 4-31 $BIN/bench -exp "$exp" -out $OUT -sizes $BIN/value_sizes_cluster34.txt \
    -proxies "$pc" -proxy-admins "$pa" -keys 1000000 -cache-svc 500us -backend-conc 128 \
    -workers 1024 -tau 30 -warm 60 -dur 30 "$@"
}

P4C=$V:9000,$V:9010,$V:9020,$V:9030
P4A=$V:9001,$V:9011,$V:9021,$V:9031
P8C=$P4C,$E:9000,$E:9010,$E:9020,$E:9030
P8A=$P4A,$E:9001,$E:9011,$E:9021,$E:9031
SINGLE=memento,memento+upd,pegasus+upd,evcache
TR12=trace:c7=$T/c7.head5M.csv,trace:c26=$T/c26.head5M.csv,trace:c29=$T/c29.head5M.csv,trace:c45=$T/c45.head5M.csv
TR20=trace:c34=$T/c34.head5M.csv,trace:c18=$T/c18.head5M.csv

export BIN=~/chash-mh/bin3
restart "$V"
# ---- CORE ----
# Decoupled write popularity: the decisive per-key test.
bench decoupled "$P4C" "$P4A" -specs pk,$SINGLE -alphas 0.99 -reads 0.8 -rates 20000 -reps 3 \
  -workloads zipfw:0.99:0,zipfw:1.2:0,zipfw:0.99:1
bench decoupled "$P4C" "$P4A" -specs pk-oracle -alphas 0.99 -reads 0.8 -rates 20000 -reps 3 -workloads zipfw:0.99:0
# Main Zipf comparison (baselines already measured).
bench main "$P4C" "$P4A" -specs pk -alphas 0.99 -rates 16000,20000,24000 -reps 3
bench main "$P4C" "$P4A" -specs evcache -alphas 0.99 -rates 20000,24000 -reps 3
bench main "$P4C" "$P4A" -specs pk-oracle -alphas 0.99 -rates 20000 -reps 3
bench main "$P4C" "$P4A" -specs sel2s -alphas 0.99 -rates 24000 -reps 3
bench writes "$P4C" "$P4A" -specs pk,evcache -alphas 0.99 -rates 20000 -reads 0.8,0.9 -reps 2
bench decoupled "$P4C" "$P4A" -specs pk,$SINGLE -alphas 0.99 -reads 0.94 -rates 20000 -reps 2 -workloads zipfw:0.99:0
bench trace "$P4C" "$P4A" -specs pk,$SINGLE -rates 12000 -reps 2 -workloads $TR12
bench trace "$P4C" "$P4A" -specs pk,evcache -rates 20000 -reps 2 -workloads $TR20
restart "$V $E"
bench stale "$P8C" "$P8A" -specs chbl-e0.25+naive,chbl-e0.25,dchoices+naive,dchoices,pkg+naive,pkg \
  -alphas 0.99 -reads 0.9 -rates 20000 -reps 1 -nproxies 4,8
bench stale "$P8C" "$P8A" -specs pk -alphas 0.99 -reads 0.9 -rates 20000 -reps 1 -nproxies 8
echo "=== CORE DONE $(date)"

# ---- FILL (original full lists) ----
restart "$V"
bench decoupled "$P4C" "$P4A" -specs pk,$SINGLE,sel2,pk-oracle -alphas 0.99 -reads 0.8 -rates 20000 -reps 3 \
  -workloads zipfw:0.99:1,zipfw:0.99:0,zipfw:1.2:0
bench trace "$P4C" "$P4A" -specs pk,$SINGLE,sel2,chbl-e0.25 -rates 12000 -reps 3 -workloads $TR12
bench main "$P4C" "$P4A" -specs pk,evcache,pk-oracle -alphas 0.99 -rates 16000,20000,24000 -reps 3
bench main "$P4C" "$P4A" -specs sel2s -alphas 0.99 -rates 20000,24000 -reps 3
bench writes "$P4C" "$P4A" -specs sel2s,pk,evcache -alphas 0.99 -rates 20000 -reads 0.8,0.9 -reps 2
bench decoupled "$P4C" "$P4A" -specs pk,$SINGLE,sel2 -alphas 0.99 -reads 0.94 -rates 20000 -reps 3 -workloads zipfw:0.99:0
bench trace "$P4C" "$P4A" -specs pk,evcache -rates 20000 -reps 3 -workloads $TR20
restart "$V $E"
bench stale "$P8C" "$P8A" -specs chbl-e0.25+naive,chbl-e0.25,dchoices+naive,dchoices,pkg+naive,pkg,pk \
  -alphas 0.99 -reads 0.9 -rates 20000 -reps 2 -nproxies 1,4,8
export BIN=~/chash-mh/bin2
restart "$V"
bench flash "$P4C" "$P4A" -specs sel2,pegasus+upd,memento,chbl-e0.25,pegasus -alphas 0.99 -rates 20000 -reps 2 \
  -events flash -event-at 20 -dur 60
restart "$V"
echo "=== FAST QUEUE DONE $(date)"
