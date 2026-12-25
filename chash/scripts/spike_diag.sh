#!/usr/bin/env bash
# What causes the latency spikes of installing? Single-host testbed (16 cores), cluster 43,
# memento+alloc+wait, crossing two suspects: idle connections kept by the proxies (64 or 1024)
# and the cores memcached's threads may use (one for all, or two).
#   usage: spike_diag.sh <bin dir> <sproxy> <trace csv> <out dir> <spec> <reps>
set -u
B=$1 PX=$2 TRACE=$3 OUT=$4 SPEC=$5 REPS=$6
MC=$HOME/chash-mh/memcached
mkdir -p "$OUT"; cd "$OUT"
bg() { n=$1; shift; setsid "$@" > "$n.log" 2>&1 < /dev/null & echo $! >> pids; }
for rep in $(seq "$REPS"); do for idle in 64 1024; do for cores in 0 0,1; do
  L=idle$idle-cores${cores/,/+}-r$rep
  : > pids
  bg mem taskset -c 2-15 $B/membership -listen 127.0.0.1:9100 -timeout 1500ms
  bg be taskset -c 2-15 $B/backend -listen 127.0.0.1:9200 -service 5ms -concurrency 512
  sleep 1
  for i in 0 1; do LD_LIBRARY_PATH=$MC/lib bg mc$i taskset -c $([ $i = 0 ] && echo $cores || echo 2) $MC/bin/memcached -p $((9300+2*i)) -U 0 -l 127.0.0.1 -m 64 -t 1 -c 8192 -o hashpower=21,no_lru_crawler; done
  for i in 0 1 2 3; do bg px$i taskset -c 2-15 $PX -cache-idle $idle -listen 127.0.0.1:$((9000+10*i)) -admin 127.0.0.1:$((9001+10*i)) -membership 127.0.0.1:9100 -backend 127.0.0.1:9200; done
  bg ctl taskset -c 2-15 $B/controller -admin 127.0.0.1:9400 -membership 127.0.0.1:9100 -proxies 127.0.0.1:9001,127.0.0.1:9011,127.0.0.1:9021,127.0.0.1:9031
  sleep 1
  for i in 0 1; do bg sh$i taskset -c 2-15 $B/mcshim -id $i -memcached 127.0.0.1:$((9300+2*i)) -admin 127.0.0.1:$((9301+2*i)) -advertise-admin 127.0.0.1:$((9301+2*i)) -membership 127.0.0.1:9100; done
  sleep 2
  taskset -c 2-15 $B/bench -exp write -out "$L" -sizes $B/value_sizes_cluster34.txt \
    -proxies 127.0.0.1:9000,127.0.0.1:9010,127.0.0.1:9020,127.0.0.1:9030 -proxy-admins 127.0.0.1:9001,127.0.0.1:9011,127.0.0.1:9021,127.0.0.1:9031 \
    -membership 127.0.0.1:9100 -backend 127.0.0.1:9200 -controller 127.0.0.1:9400 -keys 1000000 -cache-svc 13us -backend-conc 512 -workers 1024 -tau 30 \
    -warm 60 -dur 30 -nproxies 4 -db-versions assign -specs $SPEC -ns 1 -min-cache 67108864 -empty-start -rates 20000 -reps 1 -trace-rules -refill-window 1 \
    -workloads trace:t=$TRACE > "$L.bench.log" 2>&1
  conns=$(printf 'stats\r\nquit\r\n' | timeout 5 nc 127.0.0.1 9300 | tr -d '\r' | awk '/total_connections|rejected_connections/ {printf "%s=%s ", $2, $3}')
  echo "$L $(tail -1 "$L/write_summary.csv" | cut -d, -f13,15,17,19,36) $conns"
  kill $(cat pids); sleep 3
done; done; done
echo "=== SPIKE DIAG DONE"
