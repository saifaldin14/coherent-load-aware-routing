#!/usr/bin/env bash
# Update or delete (registered in paper/REGISTRATIONS.md):
#   1. trace: the selected Twitter clusters on real memcached, read by the registered
#      replay rules (1 s refill window), 5 paired runs;
#   2. udz: update-all on the emulated tier, with CH + updates and CoLA from the same
#      binaries as paired controls, 10 runs;
#   3. survey_traces.sh again (needs it in ~/chash-mh).
#   setsid -f bash paper_queue_ud.sh cluster... > /tmp/chash-paper/queue_ud.log 2>&1 < /dev/null
# Runs already in <exp>_summary.csv are skipped, so it can be restarted.
set -u
cd ~/chash-mh
export BIN=${BIN:-~/chash-mh/bin14}
H=~/chash-mh/paper_cluster.sh
OUT=${OUT:-/tmp/chash-paper/res_ud}
T=${TRACES:-/tmp/sa29ali-traces}
V=${PROXY_HOST1:-192.168.42.103}
E=${PROXY_HOST2:-192.168.42.102}
C=${CACHE_HOST:-192.168.42.104}
mkdir -p "$OUT"
restart() { bash $H stop > /dev/null; sleep 2; env NCACHE=33 PPH=4 PROXY_HOSTS="$V $E" CACHE=$C "$@" bash $H start || { echo "=== START FAILED"; exit 1; }; }
P8C=$V:9000,$V:9010,$V:9020,$V:9030,$E:9000,$E:9010,$E:9020,$E:9030
P8A=$V:9001,$V:9011,$V:9021,$V:9031,$E:9001,$E:9011,$E:9021,$E:9031
bench() {
  local exp=$1 svc=$2 conc=$3; shift 3
  echo "=== $exp $* $(date)"
  taskset -c 4-31 $BIN/bench -exp "$exp" -out "$OUT" -sizes $BIN/value_sizes_cluster34.txt -proxies "$P8C" -proxy-admins "$P8A" \
    -keys 1000000 -cache-svc "$svc" -backend-conc "$conc" -workers 1024 -tau 30 -warm 60 -dur 30 -nproxies 4 "$@"
}

echo "=== start $(date)"
restart MEMCACHED=1
TS=memento,memento+wait,memento+upd,memento+updall
# One server: split over 16, the caches are a few MB each and memcached strands
# most of it in one 1 MB page per item-size class.
# 512 store slots: write-heavy clusters offer up to 40,000 writes/s during warm-up.
for name in "$@"; do
  c=${name#cluster}
  bench trace 13us 512 -specs $TS -ns 1 -min-cache $((64 << 20)) -rates 20000 -reps 5 -trace-rules -refill-window 1 -workloads "trace:c$c=$T/c$c.head5M.csv"
done
echo "=== TRACE DONE $(date)"

US=memento+upd,memento+updall,memento+updall+shed,cola
restart
bench udz 500us 128 -specs $US -alphas 0.99 -reads 0.9,0.8,0.95,0.99 -rates 20000 -reps 10
bench udz 500us 128 -specs $US -alphas 1.2 -reads 0.9 -rates 20000 -reps 10
bench udz 500us 128 -specs $US -alphas 0.99 -reads 0.9 -rates 24000 -reps 10
bash $H stop > /dev/null
echo "=== UD RUNS DONE $(date)"

# 3. The offline survey again, with the exploratory read-since-stored policy.
bash survey_traces.sh $BIN/tracetool $BIN/value_sizes_cluster34.txt /tmp/chash-paper/survey2 8
echo "=== UD QUEUE DONE $(date)"
