#!/usr/bin/env bash
# CoLA with overload shedding ("cola"): runs at the configurations where CoLA
# without shedding timed out (10% and 20% writes, alpha 1.2, 24k req/s), then
# the remaining configurations. Exp names and settings match paper_queue_coh.sh.
#   setsid -f bash paper_queue_cola.sh > /tmp/chash-paper/queue_cola.log 2>&1 < /dev/null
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

restart "$V $E"
bench stale "$P8C" "$P8A" -specs cola -alphas 0.99 -reads 0.9,0.8 -rates 20000 -reps 2 -nproxies 4
bench stale "$P8C" "$P8A" -specs cola -alphas 1.2 -reads 0.9 -rates 20000 -reps 2 -nproxies 4
bench stale "$P8C" "$P8A" -specs cola -alphas 0.99 -reads 0.9 -rates 24000 -reps 2 -nproxies 4
echo "=== PROBE DONE $(date)"
bench stale "$P8C" "$P8A" -specs cola -alphas 0.99 -reads 0.95,0.99 -rates 20000 -reps 2 -nproxies 4
bench main "$P4C" "$P4A" -specs cola -alphas 0.99 -rates 16000,20000,24000 -reps 2
bench stale "$P8C" "$P8A" -specs cola -rates 20000 -reps 2 -nproxies 4 -workloads trace:c34=$T/c34.head5M.csv
bench stale "$P8C" "$P8A" -specs cola -rates 12000 -reps 2 -nproxies 4 -workloads trace:c7=$T/c7.head5M.csv
bench stale "$P8C" "$P8A" -specs cola -alphas 0.99 -reads 0.9 -rates 20000 -reps 2 -nproxies 8
bench stale "$P8C" "$P8A" -specs cola -alphas 0.99 -reads 0.9 -rates 20000 -reps 1 -nproxies 1
restart "$V"
echo "=== COLA QUEUE DONE $(date)"
