#!/usr/bin/env bash
# Real-memcached costs and database-assigned versions (registered in
# paper/REGISTRATIONS.md before running). Waits for campaign v2 to finish, then:
#   1. dbver: core configuration on the emulated tier with versions assigned by the store;
#   2. calibration: mccal against one memcached on the cache host;
#   3. mc: write ratios and alpha 1.2 on real memcached, -cache-svc from step 2.
#   setsid -f bash paper_queue_mc.sh > /tmp/chash-paper/queue_mc.log 2>&1 < /dev/null
set -u
cd ~/chash-mh
export BIN=${BIN:-~/chash-mh/bin11}
H=~/chash-mh/paper_cluster.sh
D=/tmp/chash-paper
OUT=${OUT:-$D/res_mc}
V=${PROXY_HOST1:-192.168.42.103}
E=${PROXY_HOST2:-192.168.42.102}
C=${CACHE_HOST:-192.168.42.104}
MC=${MC_BIN:-$HOME/chash-mh/memcached}
mkdir -p "$OUT"

while ! grep -q "V2 QUEUE DONE" $D/queue_v2.log 2>/dev/null; do sleep 60; done
echo "=== start $(date)"

restart() {
  bash $H stop > /dev/null
  sleep 2
  env NCACHE=33 PPH=4 PROXY_HOSTS="$V $E" CACHE=$C "$@" bash $H start | tail -3
}
bench() {
  local exp=$1 svc=$2
  shift 2
  echo "=== $exp $* $(date)"
  taskset -c 4-31 $BIN/bench -exp "$exp" -out "$OUT" -sizes $BIN/value_sizes_cluster34.txt \
    -proxies "$P8C" -proxy-admins "$P8A" -keys 1000000 -cache-svc "$svc" -backend-conc 128 \
    -workers 1024 -tau 30 -warm 60 -dur 30 -nproxies 4 -rates 20000 "$@"
}
P4C=$V:9000,$V:9010,$V:9020,$V:9030
P4A=$V:9001,$V:9011,$V:9021,$V:9031
P8C=$P4C,$E:9000,$E:9010,$E:9020,$E:9030
P8A=$P4A,$E:9001,$E:9011,$E:9021,$E:9031

# 1. Database-assigned versions (emulated tier, as campaign v2).
restart
bench dbver 500us -specs cola,memento+shed,chbl-e0.25+coh -alphas 0.99 -reads 0.9 -reps 5 -db-versions assign

# 2. Calibrate memcached on the cache host (one thread, pinned to core 0).
bash $H stop > /dev/null
ssh -n $C "LD_LIBRARY_PATH=$MC/lib setsid taskset -c 0 $MC/bin/memcached -p 11999 -U 0 -l 127.0.0.1 -m 256 -t 1 > /dev/null 2>&1 < /dev/null & M=\$!; sleep 1; \
  taskset -c 8-15 $BIN/mccal -addr 127.0.0.1:11999 -conns 32 -ops 200000; kill \$M" > $OUT/mccal_cluster.json 2> $OUT/mccal_cluster.log
SVC=$(python3 -c "import json; r={x['op']: x['service_us'] for x in json.load(open('$OUT/mccal_cluster.json'))}; print(max(1, round(r['get_hit'])))" || echo 6)
echo "=== calibrated get-hit service time ${SVC}us"

# 3. Real memcached.
restart MEMCACHED=1
MCS=cola,pegasus+upd,memento,memento+shed,chbl-e0.25+coh,chbl-e0.25+naive,chbl-e0.25
bench mc "${SVC}us" -specs $MCS -alphas 0.99 -reads 0.9,0.8,0.95,0.99 -reps 5
bench mc "${SVC}us" -specs $MCS -alphas 1.2 -reads 0.9 -reps 5
bash $H stop > /dev/null
echo "=== MC QUEUE DONE $(date)"
