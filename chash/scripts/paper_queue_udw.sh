#!/usr/bin/env bash
# Update-all with lease waiting on the trace clusters (paper/REGISTRATIONS.md,
# "Update-all with lease waiting"). Waits for paper_queue_ud.sh to finish.
#   setsid -f bash paper_queue_udw.sh cluster... > /tmp/chash-paper/queue_udw.log 2>&1 < /dev/null
set -u
cd ~/chash-mh
export BIN=${BIN:-~/chash-mh/bin14}
H=~/chash-mh/paper_cluster.sh
OUT=${OUT:-/tmp/chash-paper/res_ud}
T=${TRACES:-/tmp/sa29ali-traces}
V=${PROXY_HOST1:-192.168.42.103}
E=${PROXY_HOST2:-192.168.42.102}
C=${CACHE_HOST:-192.168.42.104}
while ! grep -q "UD QUEUE DONE\|START FAILED" /tmp/chash-paper/queue_ud.log 2>/dev/null; do sleep 120; done
echo "=== start $(date)"
P8C=$V:9000,$V:9010,$V:9020,$V:9030,$E:9000,$E:9010,$E:9020,$E:9030
P8A=$V:9001,$V:9011,$V:9021,$V:9031,$E:9001,$E:9011,$E:9021,$E:9031
for name in "$@"; do
  c=${name#cluster}
  # A fresh memcached per cluster: a lowered memory limit does not release
  # memory at once, so a first run would inherit the previous cluster's.
  bash $H stop > /dev/null
  sleep 2
  env NCACHE=33 PPH=4 PROXY_HOSTS="$V $E" CACHE=$C MEMCACHED=1 bash $H start || { echo "=== START FAILED"; exit 1; }
  taskset -c 4-31 $BIN/bench -exp trace -out "$OUT" -sizes $BIN/value_sizes_cluster34.txt -proxies "$P8C" -proxy-admins "$P8A" \
    -keys 1000000 -cache-svc 13us -backend-conc 512 -workers 1024 -tau 30 -warm 60 -dur 30 -nproxies 4 \
    -specs memento+updall+wait -ns 1 -min-cache $((64 << 20)) -rates 20000 -reps 5 -trace-rules -refill-window 1 \
    -workloads "trace:c$c=$T/c$c.head5M.csv"
done
bash $H stop > /dev/null
echo "=== UDW QUEUE DONE $(date)"
