#!/usr/bin/env bash
# A workload that changes, on real memcached (paper/REGISTRATIONS.md, "The change on memcached"):
# cluster 48 for 90 s and then cluster 12, and the reverse. 60 s of warm-up and 90 s measured, so the
# change comes 30 s into the measurement. Waits for paper_queue_wr.sh if that is running.
#   setsid -f bash paper_queue_sw.sh > /tmp/chash-paper/queue_sw.log 2>&1 < /dev/null
set -u
while grep -q "WR REP 1 DONE" /tmp/chash-paper/queue_wr.log 2>/dev/null && ! grep -q "WR QUEUE DONE" /tmp/chash-paper/queue_wr.log; do sleep 30; done
cd ~/chash-mh
export BIN=${BIN:-~/chash-mh/bin16}
H=~/chash-mh/paper_cluster.sh
OUT=${OUT:-/tmp/chash-paper/res_sw}
T=${TRACES:-/tmp/sa29ali-traces}
V=${PROXY_HOST1:-192.168.42.103}
C=${CACHE_HOST:-192.168.42.104}
mkdir -p "$OUT"
PC=$V:9000,$V:9010,$V:9020,$V:9030
PA=$V:9001,$V:9011,$V:9021,$V:9031
N=1800000 # requests of the first cluster: 90 s at 20,000/s
for p in "48 12" "12 48"; do
  set -- $p
  { head -n $N "$T/c$1.head5M.csv"; head -n $N "$T/c$2.head5M.csv"; } > "$T/c$1to$2.csv"
done
sha256sum "$T"/c48to12.csv "$T"/c12to48.csv
for reps in 1 2 3 4 5; do
  for w in c48to12 c12to48; do
    bash $H stop > /dev/null
    sleep 2
    env NCACHE=2 PPH=4 PROXY_HOSTS="$V" CACHE=$C MEMCACHED=1 MC_CPUS=2 MC_OPTS="-c 8192 -o hashpower=21,no_lru_crawler" bash $H start || { echo "=== START FAILED"; exit 1; }
    echo "=== switch $w $(date)"
    taskset -c 4-31 $BIN/bench -exp switch -out "$OUT" -sizes $BIN/value_sizes_cluster34.txt -proxies "$PC" -proxy-admins "$PA" \
      -keys 1000000 -cache-svc 13us -backend-conc 512 -workers 1024 -tau 30 -warm 60 -dur 90 -nproxies 4 -db-versions assign \
      -specs memento+wait,memento+updall+wait,memento+alloc+wait,memento+adapt+wait -ns 1 -min-cache $((64 << 20)) -empty-start \
      -rates 20000 -reps $reps -trace-rules -refill-window 1 -workloads "trace:$w=$T/$w.csv"
  done
  echo "=== SW REP $reps DONE $(date)"
done
bash $H stop > /dev/null
echo "=== SW QUEUE DONE $(date)"
