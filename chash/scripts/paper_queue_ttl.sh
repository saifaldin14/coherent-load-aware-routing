#!/usr/bin/env bash
# Rerun of every run whose replicas are updated in place (CoLA: "cola"; CoLA
# without shedding: "pegasus+upd") with the released prototype, in which
# in-place updates of non-home replicas keep the replica TTL. Settings match
# paper_queue_coh.sh and paper_queue_cola.sh; the other binaries are
# byte-identical to the ones used for the original runs. Results go to a fresh
# directory and replace the old rows of these two specs.
#   setsid -f bash paper_queue_ttl.sh > /tmp/chash-paper/queue_ttl.log 2>&1 < /dev/null
set -u
cd ~/chash-mh
export BIN=~/chash-mh/bin4
H=~/chash-mh/paper_cluster.sh
OUT=/tmp/chash-paper/res_ttl
T=/tmp/sa29ali-traces
V=192.168.42.103
E=192.168.42.102
C=192.168.42.104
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
S=cola,pegasus+upd

restart "$V $E"
bench stale "$P8C" "$P8A" -specs $S -alphas 0.99 -reads 0.9 -rates 20000 -reps 2 -nproxies 4
bench stale "$P8C" "$P8A" -specs $S -alphas 0.99 -reads 0.8,0.95,0.99 -rates 20000 -reps 2 -nproxies 4
bench stale "$P8C" "$P8A" -specs $S -alphas 1.2 -reads 0.9 -rates 20000 -reps 2 -nproxies 4
bench stale "$P8C" "$P8A" -specs $S -alphas 0.99 -reads 0.9 -rates 24000 -reps 2 -nproxies 4
bench stale "$P8C" "$P8A" -specs $S -rates 20000 -reps 2 -nproxies 4 -workloads trace:c34=$T/c34.head5M.csv
bench stale "$P8C" "$P8A" -specs $S -rates 12000 -reps 2 -nproxies 4 -workloads trace:c7=$T/c7.head5M.csv
bench stale "$P8C" "$P8A" -specs $S -alphas 0.99 -reads 0.9 -rates 20000 -reps 2 -nproxies 8
bench stale "$P8C" "$P8A" -specs $S -alphas 0.99 -reads 0.9 -rates 20000 -reps 1 -nproxies 1
bench main "$P4C" "$P4A" -specs $S -alphas 0.99 -rates 16000,20000,24000 -reps 2
restart "$V"
bash $H stop > /dev/null
echo "=== TTL QUEUE DONE $(date)"
