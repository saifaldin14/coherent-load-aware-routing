#!/usr/bin/env bash
# CH with in-place updates (memento+upd), registered in paper/REGISTRATIONS.md before
# running. Waits until the TLC jobs on the cache host have finished, then adds
# 5 runs per configuration on the emulated tier (res_v2) and on real memcached (res_mc).
#   setsid -f bash paper_queue_upd.sh > /tmp/chash-paper/queue_upd.log 2>&1 < /dev/null
set -u
cd ~/chash-mh
export BIN=${BIN:-~/chash-mh/bin11}
H=~/chash-mh/paper_cluster.sh
D=/tmp/chash-paper
V=${PROXY_HOST1:-192.168.42.103}
E=${PROXY_HOST2:-192.168.42.102}
C=${CACHE_HOST:-192.168.42.104}
while ! grep -q "TLC DONE" $D/tlc.log 2>/dev/null; do sleep 120; done
echo "=== start $(date)"
P8C=$V:9000,$V:9010,$V:9020,$V:9030,$E:9000,$E:9010,$E:9020,$E:9030
P8A=$V:9001,$V:9011,$V:9021,$V:9031,$E:9001,$E:9011,$E:9021,$E:9031
restart() { bash $H stop > /dev/null; sleep 2; env NCACHE=33 PPH=4 PROXY_HOSTS="$V $E" CACHE=$C "$@" bash $H start | tail -3; }
bench() {
  local exp=$1 out=$2 svc=$3; shift 3
  echo "=== $exp $* $(date)"
  taskset -c 4-31 $BIN/bench -exp "$exp" -out "$out" -sizes $BIN/value_sizes_cluster34.txt -proxies "$P8C" -proxy-admins "$P8A" \
    -keys 1000000 -cache-svc "$svc" -backend-conc 128 -workers 1024 -tau 30 -warm 60 -dur 30 -nproxies 4 -specs memento+upd -reps 5 "$@"
}
restart
bench stale $D/res_v2 500us -alphas 0.99 -reads 0.9,0.8,0.95,0.99 -rates 20000
bench stale $D/res_v2 500us -alphas 1.2 -reads 0.9 -rates 20000
bench stale $D/res_v2 500us -alphas 0.99 -reads 0.9 -rates 24000
restart MEMCACHED=1
bench mc $D/res_mc 13us -alphas 0.99 -reads 0.9,0.8,0.95,0.99 -rates 20000
bench mc $D/res_mc 13us -alphas 1.2 -reads 0.9 -rates 20000
bash $H stop > /dev/null
echo "=== UPD QUEUE DONE $(date)"
