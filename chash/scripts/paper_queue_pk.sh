#!/usr/bin/env bash
# Per-key write treatment evaluation (paper Phase 6b). Waits for
# paper_queue.sh to finish, then runs with the bin3 binaries and appends to
# the same result files (finished runs are skipped on re-run):
#   setsid -f bash paper_queue_pk.sh > /tmp/chash-paper/queue_pk.log 2>&1 < /dev/null
#
# Schemes: pk (per-key choice among N/D/U/R_m), pk-oracle (per-key plan from
# exact popularity), single-policy designs (memento = delete everywhere,
# memento+upd = update hot keys, pegasus+upd = replicate+update hot keys,
# evcache = 2 copies of every key, writes to both), sel2 (our uniform-rule v2);
# for the staleness study, load-balanced schemes as deployed (+naive: only
# the primary copy is invalidated) and with our candidate-set invalidation.
set -u
cd ~/chash-mh
export BIN=~/chash-mh/bin3
H=~/chash-mh/paper_cluster.sh
OUT=/tmp/chash-paper/res
T=/tmp/sa29ali-traces
V=192.168.42.103
E=192.168.42.102
C=192.168.42.104

until grep -q "QUEUE DONE" /tmp/chash-paper/queue.log 2>/dev/null; do sleep 60; done
echo "=== paper_queue.sh finished $(date)"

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
SINGLE=memento,memento+upd,pegasus+upd,evcache

restart "$V"
# 1. Per-key on the main Zipf comparison (alpha 0.99, writes follow reads).
bench main "$P4C" "$P4A" -specs pk,evcache,pk-oracle -alphas 0.99 -rates 16000,20000,24000 -reps 3
# v2 diagnosis: v2 with popularity shedding only (no stop-filling stage).
bench main "$P4C" "$P4A" -specs sel2s -alphas 0.99 -rates 20000,24000 -reps 3
bench writes "$P4C" "$P4A" -specs sel2s,pk,evcache -alphas 0.99 -rates 20000 -reads 0.8,0.9 -reps 2
# 2. Decoupled write popularity (the heterogeneity sweep).
bench decoupled "$P4C" "$P4A" -specs pk,$SINGLE,sel2,pk-oracle -alphas 0.99 -reads 0.8 -rates 20000 -reps 3 \
  -workloads zipfw:0.99:1,zipfw:0.99:0,zipfw:1.2:0
bench decoupled "$P4C" "$P4A" -specs pk,$SINGLE,sel2 -alphas 0.99 -reads 0.94 -rates 20000 -reps 3 \
  -workloads zipfw:0.99:0
# 3. Write-heavy Twitter traces (at 12k req/s: at 20k, c26 overloads every
# scheme), and the read-heavy controls at 20k.
bench trace "$P4C" "$P4A" -specs pk,$SINGLE,sel2,chbl-e0.25 -rates 12000 -reps 3 \
  -workloads trace:c7=$T/c7.head5M.csv,trace:c26=$T/c26.head5M.csv,trace:c29=$T/c29.head5M.csv,trace:c45=$T/c45.head5M.csv
bench trace "$P4C" "$P4A" -specs pk,evcache -rates 20000 -reps 3 \
  -workloads trace:c34=$T/c34.head5M.csv,trace:c18=$T/c18.head5M.csv

# 4. Staleness of load-balanced routing vs number of proxies (S1).
restart "$V $E"
P8C=$P4C,$E:9000,$E:9010,$E:9020,$E:9030
P8A=$P4A,$E:9001,$E:9011,$E:9021,$E:9031
bench stale "$P8C" "$P8A" -specs chbl-e0.25+naive,chbl-e0.25,dchoices+naive,dchoices,pkg+naive,pkg,pk \
  -alphas 0.99 -reads 0.9 -rates 20000 -reps 2 -nproxies 1,4,8
restart "$V"
echo "=== PK QUEUE DONE $(date)"
