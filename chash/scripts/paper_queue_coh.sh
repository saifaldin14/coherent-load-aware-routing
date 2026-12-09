#!/usr/bin/env bash
# Coherent load-aware routing evaluation (paper pivot). Every run compares a
# load-aware router as deployed (+naive: a write invalidates only the key's
# primary copy) with the coherent version (a write invalidates or updates every
# server the key can be routed to), plus plain consistent hashing (memento) as
# the non-load-aware reference. Finished runs are skipped on re-run.
#   setsid -f bash paper_queue_coh.sh > /tmp/chash-paper/queue_coh.log 2>&1 < /dev/null
set -u
cd ~/chash-mh
export BIN=~/chash-mh/bin3
H=~/chash-mh/paper_cluster.sh
OUT=/tmp/chash-paper/res
T=/tmp/sa29ali-traces
V=192.168.42.103
E=192.168.42.102
C=192.168.42.104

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
# As deployed (+naive: primary-only invalidation), local tracking (default:
# each proxy invalidates the copies it created itself; D-Choices with its own
# d), coherent (+coh: shared candidate set of 3, all invalidated). PKG always
# uses 2 candidates and invalidates both, so it is coherent by construction.
# CoLA: a hot set agreed by all proxies (controller plan with epochs; replica
# choice as in Pegasus), replicas kept coherent with version-guarded in-place
# updates (pegasus+upd) or deletes (pegasus); every other key has one copy.
COLA=pegasus+upd,pegasus
ALL=chbl-e0.25+naive,chbl-e0.25,chbl-e0.25+coh,dchoices+naive,dchoices,dchoices+coh,pkg+naive,pkg
KEY=pegasus+upd,chbl-e0.25+naive,chbl-e0.25,dchoices+naive,memento

restart "$V $E"
# 1. Core comparison at 4 proxies, 10% writes, with plain CH as reference.
bench stale "$P8C" "$P8A" -specs $COLA,$ALL,memento -alphas 0.99 -reads 0.9 -rates 20000 -reps 2 -nproxies 4
# 1b. Load sweep for CoLA in the main configuration (6% writes, 4 proxies), next to
# the CH / CH-BL / D-Choices runs of the main experiment.
bench main "$P4C" "$P4A" -specs pegasus+upd,pegasus -alphas 0.99 -rates 16000,20000,24000 -reps 2
# 2. Write ratio.
bench stale "$P8C" "$P8A" -specs $KEY -alphas 0.99 -reads 0.8,0.95,0.99 -rates 20000 -reps 2 -nproxies 4
# 3. Number of proxies.
bench stale "$P8C" "$P8A" -specs $COLA,$ALL -alphas 0.99 -reads 0.9 -rates 20000 -reps 2 -nproxies 8
bench stale "$P8C" "$P8A" -specs $COLA,$ALL -alphas 0.99 -reads 0.9 -rates 20000 -reps 1 -nproxies 1
# 4. Twitter traces: read-heavy c34 (20k req/s) and write-heavy c7 (12k).
bench stale "$P8C" "$P8A" -specs $KEY -rates 20000 -reps 2 -nproxies 4 -workloads trace:c34=$T/c34.head5M.csv
bench stale "$P8C" "$P8A" -specs $KEY -rates 12000 -reps 2 -nproxies 4 -workloads trace:c7=$T/c7.head5M.csv
# 5. Skew and load.
bench stale "$P8C" "$P8A" -specs $KEY -alphas 1.2 -reads 0.9 -rates 20000 -reps 2 -nproxies 4
bench stale "$P8C" "$P8A" -specs $KEY -alphas 0.99 -reads 0.9 -rates 24000 -reps 2 -nproxies 4
# 6. Candidate-set size.
bench stale "$P8C" "$P8A" -specs chbl-e0.25+coh2,chbl-e0.25+coh4,dchoices+coh2,dchoices+coh4 -alphas 0.99 -reads 0.9 -rates 20000 -reps 2 -nproxies 4
echo "=== CORE DONE $(date)"

# Third repetitions (stop at any time).
bench main "$P4C" "$P4A" -specs pegasus+upd,pegasus -alphas 0.99 -rates 16000,20000,24000 -reps 3
bench stale "$P8C" "$P8A" -specs $COLA,$ALL,memento -alphas 0.99 -reads 0.9 -rates 20000 -reps 3 -nproxies 4
bench stale "$P8C" "$P8A" -specs $KEY -alphas 0.99 -reads 0.8,0.95,0.99 -rates 20000 -reps 3 -nproxies 4
bench stale "$P8C" "$P8A" -specs $ALL -alphas 0.99 -reads 0.9 -rates 20000 -reps 3 -nproxies 8,1,2
restart "$V"
echo "=== COH QUEUE DONE $(date)"
