#!/usr/bin/env bash
# Campaign v3 (registered in paper/REGISTRATIONS.md before running): reruns, with the
# protocol fixes (bin12), every scheme whose behaviour the fixes can change or
# that is new, in every configuration the paper uses it. Results in res_v3;
# the analysis merges them with campaign v2 (scripts/merge_results.py).
#   setsid -f bash paper_queue_v3.sh > /tmp/chash-paper/queue_v3.log 2>&1 < /dev/null
set -u
cd ~/chash-mh
export BIN=${BIN:-~/chash-mh/bin12}
H=~/chash-mh/paper_cluster.sh
OUT=${OUT:-/tmp/chash-paper/res_v3}
T=${TRACES:-/tmp/sa29ali-traces}
V=${PROXY_HOST1:-192.168.42.103}
E=${PROXY_HOST2:-192.168.42.102}
C=${CACHE_HOST:-192.168.42.104}
mkdir -p "$OUT"
restart() {
  bash $H stop > /dev/null
  sleep 2
  env NCACHE=33 PPH=4 PROXY_HOSTS="$V $E" CACHE=$C "$@" bash $H start | tail -3
}
bench() {
  local exp=$1 pc=$2 pa=$3 svc=$4
  shift 4
  echo "=== $exp $* $(date)"
  taskset -c 4-31 $BIN/bench -exp "$exp" -out "$OUT" -sizes $BIN/value_sizes_cluster34.txt \
    -proxies "$pc" -proxy-admins "$pa" -keys 1000000 -cache-svc "$svc" -backend-conc 128 \
    -workers 1024 -tau 30 -warm 60 -dur 30 "$@"
}
P4C=$V:9000,$V:9010,$V:9020,$V:9030
P4A=$V:9001,$V:9011,$V:9021,$V:9031
P8C=$P4C,$E:9000,$E:9010,$E:9020,$E:9030
P8A=$P4A,$E:9001,$E:9011,$E:9021,$E:9031

HEAD=cola,pegasus+upd,memento+upd,memento+upd+shed
restart
# Headline configurations first, 5 runs, then the rest, then runs 6-10.
headline() {
  bench stale "$P8C" "$P8A" 500us -specs $HEAD,pegasus -alphas 0.99 -reads 0.9 -rates 20000 -reps $1 -nproxies 4
  bench stale "$P8C" "$P8A" 500us -specs $HEAD -alphas 0.99 -reads 0.8,0.95,0.99 -rates 20000 -reps $1 -nproxies 4
  bench stale "$P8C" "$P8A" 500us -specs $HEAD -alphas 1.2 -reads 0.9 -rates 20000 -reps $1 -nproxies 4
  bench stale "$P8C" "$P8A" 500us -specs $HEAD -alphas 0.99 -reads 0.9 -rates 24000 -reps $1 -nproxies 4
}
headline 5
bench stale "$P8C" "$P8A" 500us -specs cola,pegasus+upd,pegasus -alphas 0.99 -reads 0.9 -rates 20000 -reps 5 -nproxies 8
bench stale "$P8C" "$P8A" 500us -specs cola,pegasus+upd,pegasus -alphas 0.99 -reads 0.9 -rates 20000 -reps 5 -nproxies 1
bench stale "$P8C" "$P8A" 500us -specs cola,pegasus+upd,memento+upd -rates 20000 -reps 5 -nproxies 4 -workloads trace:c34=$T/c34.head5M.csv
bench stale "$P8C" "$P8A" 500us -specs cola,pegasus+upd,memento+upd -rates 12000 -reps 5 -nproxies 4 -workloads trace:c7=$T/c7.head5M.csv
bench main "$P4C" "$P4A" 500us -specs $HEAD,pegasus -alphas 0.99 -rates 16000,20000,24000 -reps 5
echo "=== EMULATED PHASE 1 DONE $(date)"
restart MEMCACHED=1
bench mc "$P8C" "$P8A" 13us -specs $HEAD -alphas 0.99 -reads 0.9,0.8,0.95,0.99 -rates 20000 -reps 5 -nproxies 4
bench mc "$P8C" "$P8A" 13us -specs $HEAD -alphas 1.2 -reads 0.9 -rates 20000 -reps 5 -nproxies 4
echo "=== MEMCACHED DONE $(date)"
restart
headline 10
bash $H stop > /dev/null
echo "=== V3 QUEUE DONE $(date)"
