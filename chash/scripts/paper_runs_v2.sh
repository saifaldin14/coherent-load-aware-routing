#!/usr/bin/env bash
# Second evaluation pass: the revised router (sel2), its extension with
# per-proxy miss coalescing and sketch-based admission (sel3), and the
# ablations memento+upd and memento+adm, under the same conditions as
# paper_runs.sh. The
# baselines are not rerun; results are appended to the same CSV files.
# Waits for the first batch to finish first.
#   setsid -f bash paper_runs_v2.sh > /tmp/chash-paper/runs_v2.log 2>&1 < /dev/null
set -u
cd ~/chash-mh
export BIN=~/chash-mh/bin2
H=~/chash-mh/paper_cluster.sh
OUT=/tmp/chash-paper/res
T=/tmp/sa29ali-traces
V=192.168.42.103
E=192.168.42.102
C=192.168.42.104

until grep -q "ALL DONE" /tmp/chash-paper/runs.log 2>/dev/null; do sleep 60; done
echo "=== first batch finished $(date)"

restart() {
  bash $H stop > /dev/null
  sleep 2
  env NCACHE=33 PPH=4 PROXY_HOSTS="$1" CACHE=$C "${@:2}" bash $H start | tail -3
}

bench() {
  local exp=$1 pc=$2 pa=$3
  shift 3
  echo "=== $exp $(date)"
  taskset -c 4-31 $BIN/bench -exp "$exp" -out $OUT -sizes $BIN/value_sizes_cluster34.txt \
    -proxies "$pc" -proxy-admins "$pa" -keys 1000000 -cache-svc 500us -backend-conc 128 \
    -workers 1024 -tau 30 -warm 60 -dur 30 "$@"
}

P4C=$V:9000,$V:9010,$V:9020,$V:9030
P4A=$V:9001,$V:9011,$V:9021,$V:9031

restart "$V"
bench main "$P4C" "$P4A" -specs sel2,memento+upd,sel3 -alphas 0.99 -rates 16000,20000,24000 -reps 3
bench main "$P4C" "$P4A" -specs sel2,memento+upd,sel3 -alphas 0.9 -rates 16000,20000 -reps 3
bench skew12 "$P4C" "$P4A" -specs sel2 -alphas 1.2 -reads 0.99 -rates 26000 -reps 3
bench trace "$P4C" "$P4A" -specs sel2,memento+upd,sel3,memento+adm -rates 20000 -reps 3 \
  -workloads trace:c34=$T/c34.head5M.csv,trace:c18=$T/c18.head5M.csv,trace:c26=$T/c26.head5M.csv
bench fail "$P4C" "$P4A" -specs sel2 -alphas 0.99 -rates 20000 -reps 3 -events crash-hot,gray-hot -event-at 10 -dur 40
bench writes "$P4C" "$P4A" -specs sel2,memento+upd -alphas 0.99 -rates 20000 -reads 0.8,0.9,0.99 -reps 2
bench flash "$P4C" "$P4A" -specs sel2 -alphas 0.99 -rates 20000 -reps 2 -events flash -event-at 20 -dur 60

restart "$V $E"
P8C=$P4C,$E:9000,$E:9010,$E:9020,$E:9030
P8A=$P4A,$E:9001,$E:9011,$E:9021,$E:9031
bench proxies "$P8C" "$P8A" -specs sel2 -alphas 0.99 -rates 20000 -reps 2 -nproxies 1,2,4,8

/tmp/sa29ali-build/pg/bin/pg_ctl -D /tmp/sa29ali-pg/data status > /dev/null || PG_CPUS=0 bash ~/chash-mh/pg_setup.sh start
restart "$V" PG=postgres://postgres@localhost:5433/postgres STORE_CONC=32
bench pg "$P4C" "$P4A" -specs sel2 -alphas 0.99 -rates 22000 -reps 3 -backend-mode pg
restart "$V"
echo "=== V2 DONE $(date)"
