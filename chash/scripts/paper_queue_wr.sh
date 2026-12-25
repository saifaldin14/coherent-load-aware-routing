#!/usr/bin/env bash
# Delete, update or install on real memcached (paper/REGISTRATIONS.md): one server, empty
# start, database-assigned versions, readers wait on leases, memcached restarted per cluster.
#   setsid -f bash paper_queue_wr.sh cluster... > /tmp/chash-paper/queue_wr.log 2>&1 < /dev/null
# Runs already in write_summary.csv are skipped, so it can be restarted.
set -u
cd ~/chash-mh
export BIN=${BIN:-~/chash-mh/bin16}
H=~/chash-mh/paper_cluster.sh
OUT=${OUT:-/tmp/chash-paper/res_wr}
T=${TRACES:-/tmp/sa29ali-traces}
V=${PROXY_HOST1:-192.168.42.103}
C=${CACHE_HOST:-192.168.42.104}
mkdir -p "$OUT"
PC=$V:9000,$V:9010,$V:9020,$V:9030
PA=$V:9001,$V:9011,$V:9021,$V:9031
echo "=== start $(date)"
set -- cluster43 $(printf "%s\n" "$@" | grep -vx cluster43) # first, to see whether its spikes are gone
for reps in 1 2 3 4 5; do # one run of every cluster first
for name in "$@"; do
  c=${name#cluster}
  bash $H stop > /dev/null
  sleep 2
  env NCACHE=2 PPH=4 PROXY_HOSTS="$V" CACHE=$C MEMCACHED=1 MC_CPUS=2 MC_OPTS="-c 8192 -o hashpower=21,no_lru_crawler" bash $H start || { echo "=== START FAILED"; exit 1; }
  echo "=== write c$c $(date)"
  taskset -c 4-31 $BIN/bench -exp write -out "$OUT" -sizes $BIN/value_sizes_cluster34.txt -proxies "$PC" -proxy-admins "$PA" \
    -keys 1000000 -cache-svc 13us -backend-conc 512 -workers 1024 -tau 30 -warm 60 -dur 30 -nproxies 4 -db-versions assign \
    -specs memento+wait,memento+updall+wait,memento+alloc+wait,memento+adapt+wait -ns 1 -min-cache $((64 << 20)) -empty-start \
    -rates 20000 -reps $reps -trace-rules -refill-window 1 -workloads "trace:c$c=$T/c$c.head5M.csv"
done
echo "=== WR REP $reps DONE $(date)"
done
bash $H stop > /dev/null
echo "=== WR QUEUE DONE $(date)"
