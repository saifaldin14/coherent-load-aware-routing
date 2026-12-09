#!/usr/bin/env bash
# Paper evaluation queue on the rift cluster, in priority order (run detached
# on the front-end):
#   setsid -f bash paper_queue.sh > /tmp/chash-paper/queue.log 2>&1 < /dev/null
# Finished runs (same experiment, scheme and condition) are skipped, so the
# queue can be restarted and reuses earlier results.
#
# Schemes: published baselines (memento, chbl-e0.25, pegasus, dchoices, and
# memento+gutter for failures); strengthened baselines (+shed: our shedding;
# +upd: our in-place updates; pegasus+upd is the strongest); our designs
# (sel = v1, sel2 = v2, sel3 = v2 + coalescing + admission); oracle (v1 policy
# on exact popularity).
set -u
cd ~/chash-mh
export BIN=~/chash-mh/bin2
H=~/chash-mh/paper_cluster.sh
OUT=/tmp/chash-paper/res
T=/tmp/sa29ali-traces
V=192.168.42.103
E=192.168.42.102
C=192.168.42.104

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
BASE=memento,chbl-e0.25,pegasus,dchoices
STRONG=pegasus+upd,memento+upd

restart "$V"
# 1. Main comparison (the Gate 2 question): alpha 0.99.
bench main "$P4C" "$P4A" -specs sel2,$STRONG,$BASE,chbl-e0.25+shed,memento+shed,sel,oracle,sel3 \
  -alphas 0.99 -rates 16000,20000,24000 -reps 3
# 2. Twitter traces.
bench trace "$P4C" "$P4A" -specs sel2,$STRONG,$BASE,chbl-e0.25+shed,sel3,memento+adm -rates 20000 -reps 3 \
  -workloads trace:c34=$T/c34.head5M.csv,trace:c18=$T/c18.head5M.csv,trace:c26=$T/c26.head5M.csv
# 3. Write ratio.
bench writes "$P4C" "$P4A" -specs sel2,$STRONG,memento,chbl-e0.25,pegasus -alphas 0.99 -rates 20000 -reads 0.8,0.9,0.99 -reps 2
# 4. Failures of the hottest server.
bench fail "$P4C" "$P4A" -specs sel2,pegasus+upd,memento,memento+gutter,chbl-e0.25,pegasus -alphas 0.99 -rates 20000 -reps 3 \
  -events crash-hot,gray-hot -event-at 10 -dur 40
# 5. Lower skew.
bench main "$P4C" "$P4A" -specs sel2,$STRONG,$BASE,chbl-e0.25+shed,memento+shed -alphas 0.9 -rates 20000 -reps 3
# 6. Real database.
if ! /tmp/sa29ali-build/pg/bin/pg_ctl -D /tmp/sa29ali-pg/data status > /dev/null; then
  PG_CPUS=0 bash ~/chash-mh/pg_setup.sh start
else
  bash ~/chash-mh/pg_setup.sh stop
  PG_CPUS=0 bash ~/chash-mh/pg_setup.sh start
fi
restart "$V" PG=postgres://postgres@localhost:5433/postgres STORE_CONC=32
bench pg "$P4C" "$P4A" -specs sel2,pegasus+upd,memento,chbl-e0.25,pegasus -alphas 0.99 -rates 22000 -reps 3 -backend-mode pg
restart "$V"
# 7. High skew, read-mostly.
bench skew12 "$P4C" "$P4A" -specs sel2,pegasus+upd,memento,chbl-e0.25,pegasus,dchoices -alphas 1.2 -reads 0.99 -rates 26000 -reps 3
# 8. Number of proxies.
restart "$V $E"
P8C=$P4C,$E:9000,$E:9010,$E:9020,$E:9030
P8A=$P4A,$E:9001,$E:9011,$E:9021,$E:9031
bench proxies "$P8C" "$P8A" -specs sel2,pegasus+upd,chbl-e0.25,dchoices -alphas 0.99 -rates 20000 -reps 2 -nproxies 1,2,4,8
# 9. Popularity shift.
restart "$V"
bench flash "$P4C" "$P4A" -specs sel2,pegasus+upd,memento,chbl-e0.25,pegasus -alphas 0.99 -rates 20000 -reps 2 \
  -events flash -event-at 20 -dur 60
echo "=== QUEUE DONE $(date)"
