#!/usr/bin/env bash
# The 8-proxy configurations of campaign v3 again, with the same binaries (bin12) and
# commands (paper/REGISTRATIONS.md, "8-proxy rerun").
#   setsid -f bash paper_queue_v3p8.sh > /tmp/chash-paper/queue_v3p8.log 2>&1 < /dev/null
set -u
cd ~/chash-mh
export BIN=${BIN:-~/chash-mh/bin12}
H=~/chash-mh/paper_cluster.sh
OUT=${OUT:-/tmp/chash-paper/res_v3p8}
V=${PROXY_HOST1:-192.168.42.103}
E=${PROXY_HOST2:-192.168.42.102}
C=${CACHE_HOST:-192.168.42.104}
mkdir -p "$OUT"
bash $H stop > /dev/null
sleep 2
env NCACHE=33 PPH=4 PROXY_HOSTS="$V $E" CACHE=$C bash $H start || { echo "=== START FAILED"; exit 1; }
P8C=$V:9000,$V:9010,$V:9020,$V:9030,$E:9000,$E:9010,$E:9020,$E:9030
P8A=$V:9001,$V:9011,$V:9021,$V:9031,$E:9001,$E:9011,$E:9021,$E:9031
taskset -c 4-31 $BIN/bench -exp stale -out "$OUT" -sizes $BIN/value_sizes_cluster34.txt \
  -proxies "$P8C" -proxy-admins "$P8A" -keys 1000000 -cache-svc 500us -backend-conc 128 \
  -workers 1024 -tau 30 -warm 60 -dur 30 -specs cola,pegasus+upd,pegasus -alphas 0.99 -reads 0.9 \
  -rates 20000 -reps 5 -nproxies 8
bash $H stop > /dev/null
echo "=== V3P8 QUEUE DONE $(date)"
