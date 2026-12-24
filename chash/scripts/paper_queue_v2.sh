#!/usr/bin/env bash
# Campaign v2 (registered in paper/REGISTRATIONS.md before running): every read checked,
# more repeats, overhead metrics. Phase 1 runs 5 repeats of every configuration,
# phase 2 brings the headline configurations to 10 (bench skips runs already
# recorded, so the queue can be stopped and restarted at any point).
#   setsid -f bash paper_queue_v2.sh > /tmp/chash-paper/queue_v2.log 2>&1 < /dev/null
set -u
cd ~/chash-mh
export BIN=${BIN:-~/chash-mh/bin10}
H=~/chash-mh/paper_cluster.sh
OUT=${OUT:-/tmp/chash-paper/res_v2}
T=${TRACES:-/tmp/sa29ali-traces}
V=${PROXY_HOST1:-192.168.42.103}
E=${PROXY_HOST2:-192.168.42.102}
C=${CACHE_HOST:-192.168.42.104}
mkdir -p $OUT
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

COLA=cola,pegasus+upd
CORE=$COLA,pegasus,chbl-e0.25+naive,chbl-e0.25,chbl-e0.25+coh,dchoices+naive,dchoices,dchoices+coh,pkg+naive,pkg,memento,memento+shed,chbl-e0.25+shed
WR=$COLA,memento,memento+shed,chbl-e0.25+naive,chbl-e0.25,chbl-e0.25+coh,chbl-e0.25+shed,dchoices+naive
SAT=$COLA,memento,memento+shed,chbl-e0.25+naive,chbl-e0.25,chbl-e0.25+shed,dchoices+naive
PROX=$COLA,pegasus,chbl-e0.25+naive,chbl-e0.25,chbl-e0.25+coh,dchoices+naive,dchoices,dchoices+coh,pkg+naive,pkg,memento
TR=$COLA,memento,memento+shed,chbl-e0.25+naive,chbl-e0.25,dchoices+naive
LOAD=$COLA,pegasus,memento,memento+shed,dchoices,chbl-e0.25,chbl-e0.25+shed

# EXCLUDE (a regular expression) drops schemes from every list, e.g.
# EXCLUDE='^(cola|pegasus.*)$' runs the baselines only; a later run without it
# adds the missing rows (bench skips runs already recorded).
keep() { echo "$1" | tr ',' '\n' | grep -Ev "${EXCLUDE:-^$}" | paste -sd, -; }
CORE=$(keep $CORE); WR=$(keep $WR); SAT=$(keep $SAT); PROX=$(keep $PROX); TR=$(keep $TR); LOAD=$(keep $LOAD)
echo "CORE=$CORE"; echo "LOAD=$LOAD"

headline() {
  bench stale "$P8C" "$P8A" -specs $CORE -alphas 0.99 -reads 0.9 -rates 20000 -reps $1 -nproxies 4
  bench stale "$P8C" "$P8A" -specs $WR -alphas 0.99 -reads 0.8,0.95,0.99 -rates 20000 -reps $1 -nproxies 4
  bench stale "$P8C" "$P8A" -specs $SAT -alphas 1.2 -reads 0.9 -rates 20000 -reps $1 -nproxies 4
  bench stale "$P8C" "$P8A" -specs $SAT -alphas 0.99 -reads 0.9 -rates 24000 -reps $1 -nproxies 4
}

restart "$V $E"
# Phase 1: 5 repeats of everything.
headline 5
bench stale "$P8C" "$P8A" -specs $PROX -alphas 0.99 -reads 0.9 -rates 20000 -reps 5 -nproxies 8
bench stale "$P8C" "$P8A" -specs $PROX -alphas 0.99 -reads 0.9 -rates 20000 -reps 5 -nproxies 1
bench stale "$P8C" "$P8A" -specs $TR -rates 20000 -reps 5 -nproxies 4 -workloads trace:c34=$T/c34.head5M.csv
bench stale "$P8C" "$P8A" -specs $TR -rates 12000 -reps 5 -nproxies 4 -workloads trace:c7=$T/c7.head5M.csv
bench stale "$P8C" "$P8A" -specs chbl-e0.25+coh2,chbl-e0.25+coh4,dchoices+coh2,dchoices+coh4 -alphas 0.99 -reads 0.9 -rates 20000 -reps 5 -nproxies 4
bench main "$P4C" "$P4A" -specs $LOAD -alphas 0.99 -rates 16000,20000,24000 -reps 5
echo "=== PHASE 1 DONE $(date)"
# Phase 2: headline configurations to 10 repeats.
headline 10
restart "$V"
bash $H stop > /dev/null
echo "=== V2 QUEUE DONE $(date)"
