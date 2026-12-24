#!/usr/bin/env bash
# Lease waiting in the plain baselines (registered in paper/REGISTRATIONS.md).
# Waits for the TLC reruns on baron, then runs the emulated and real-memcached configurations.
#   setsid -f bash paper_queue_wait.sh > /tmp/chash-paper/queue_wait.log 2>&1 < /dev/null
set -u
cd ~/chash-mh
export BIN=${BIN:-~/chash-mh/bin13}
H=~/chash-mh/paper_cluster.sh
OUT=${OUT:-/tmp/chash-paper/res_wait}
V=${PROXY_HOST1:-192.168.42.103}
E=${PROXY_HOST2:-192.168.42.102}
C=${CACHE_HOST:-192.168.42.104}
mkdir -p "$OUT"
while ! grep -q "^DONE" /tmp/chash-paper/tlc3b.log 2>/dev/null; do sleep 60; done
echo "=== start $(date)"
restart() { bash $H stop > /dev/null; sleep 2; env NCACHE=33 PPH=4 PROXY_HOSTS="$V $E" CACHE=$C "$@" bash $H start | tail -1; }
P8C=$V:9000,$V:9010,$V:9020,$V:9030,$E:9000,$E:9010,$E:9020,$E:9030
P8A=$V:9001,$V:9011,$V:9021,$V:9031,$E:9001,$E:9011,$E:9021,$E:9031
bench() {
  local exp=$1 svc=$2; shift 2
  echo "=== $exp $* $(date)"
  taskset -c 4-31 $BIN/bench -exp "$exp" -out "$OUT" -sizes $BIN/value_sizes_cluster34.txt -proxies "$P8C" -proxy-admins "$P8A" \
    -keys 1000000 -cache-svc "$svc" -backend-conc 128 -workers 1024 -tau 30 -warm 60 -dur 30 -nproxies 4 -reps 5 "$@"
}
EM=memento+wait,memento+shed+wait,memento+upd+shed+wait
restart
bench stale 500us -specs $EM -alphas 0.99 -reads 0.9,0.8,0.95,0.99 -rates 20000
bench stale 500us -specs $EM -alphas 1.2 -reads 0.9 -rates 20000
bench stale 500us -specs $EM -alphas 0.99 -reads 0.9 -rates 24000
restart MEMCACHED=1
bench mc 13us -specs memento+wait,memento+upd+wait -alphas 0.99 -reads 0.9,0.8,0.95,0.99 -rates 20000
bench mc 13us -specs memento+wait,memento+upd+wait -alphas 1.2 -reads 0.9 -rates 20000
bash $H stop > /dev/null
echo "=== WAIT QUEUE DONE $(date)"
