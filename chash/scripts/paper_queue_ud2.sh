#!/usr/bin/env bash
# The trace runs again, every scheme of a cluster on a freshly started memcached
# (paper/REGISTRATIONS.md, "Trace runs with a fresh memcached per cluster").
#   setsid -f bash paper_queue_ud2.sh cluster... > /tmp/chash-paper/queue_ud2.log 2>&1 < /dev/null
# Runs already in trace_summary.csv are skipped, so it can be restarted.
set -u
cd ~/chash-mh
export BIN=${BIN:-~/chash-mh/bin14}
H=~/chash-mh/paper_cluster.sh
OUT=${OUT:-/tmp/chash-paper/res_ud2}
T=${TRACES:-/tmp/sa29ali-traces}
V=${PROXY_HOST1:-192.168.42.103}
E=${PROXY_HOST2:-192.168.42.102}
C=${CACHE_HOST:-192.168.42.104}
mkdir -p "$OUT"
P8C=$V:9000,$V:9010,$V:9020,$V:9030,$E:9000,$E:9010,$E:9020,$E:9030
P8A=$V:9001,$V:9011,$V:9021,$V:9031,$E:9001,$E:9011,$E:9021,$E:9031
SPECS=memento,memento+wait,memento+upd,memento+updall,memento+updall+wait
echo "=== start $(date)"
for name in "$@"; do
  c=${name#cluster}
  bash $H stop > /dev/null
  sleep 2
  env NCACHE=33 PPH=4 PROXY_HOSTS="$V $E" CACHE=$C MEMCACHED=1 bash $H start || { echo "=== START FAILED"; exit 1; }
  echo "=== trace c$c $(date)"
  taskset -c 4-31 $BIN/bench -exp trace -out "$OUT" -sizes $BIN/value_sizes_cluster34.txt -proxies "$P8C" -proxy-admins "$P8A" \
    -keys 1000000 -cache-svc 13us -backend-conc 512 -workers 1024 -tau 30 -warm 60 -dur 30 -nproxies 4 \
    -specs $SPECS -ns 1 -min-cache $((64 << 20)) -rates 20000 -reps 5 -trace-rules -refill-window 1 \
    -workloads "trace:c$c=$T/c$c.head5M.csv"
done
bash $H stop > /dev/null
echo "=== UD2 QUEUE DONE $(date)"
