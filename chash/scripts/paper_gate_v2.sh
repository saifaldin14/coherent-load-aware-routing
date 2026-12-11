#!/usr/bin/env bash
# Check CoLA before a campaign (scratch output): back-to-back runs at 20% writes
# in campaign order (3 repeats), then the other hard configurations, while
# diag.py records every cache server's queue and the controller's plan.
set -u
cd ~/chash-mh
export BIN=${BIN:-~/chash-mh/bin10}
OUT=${OUT:-/tmp/chash-paper/gate_v6}
H=~/chash-mh/paper_cluster.sh
V=192.168.42.103; E=192.168.42.102; C=192.168.42.104
P8C=$V:9000,$V:9010,$V:9020,$V:9030,$E:9000,$E:9010,$E:9020,$E:9030
P8A=$V:9001,$V:9011,$V:9021,$V:9031,$E:9001,$E:9011,$E:9021,$E:9031
mkdir -p $OUT
bash $H stop > /dev/null; sleep 2
env NCACHE=33 PPH=4 PROXY_HOSTS="$V $E" CACHE=$C bash $H start | tail -1
python3 ~/chash-mh/diag.py $OUT/poll.jsonl & P=$!
b() { taskset -c 4-31 $BIN/bench -exp stale -out $OUT -sizes $BIN/value_sizes_cluster34.txt \
  -proxies "$P8C" -proxy-admins "$P8A" -keys 1000000 -cache-svc 500us -backend-conc 128 \
  -workers 1024 -tau 30 -warm 60 -dur 30 -nproxies 4 "$@"; }
b -specs cola,pegasus+upd,memento+shed -alphas 0.99 -reads 0.8 -rates 20000 -reps 3
b -specs cola,pegasus+upd -alphas 1.2 -reads 0.9 -rates 20000 -reps 1
b -specs cola,pegasus+upd -alphas 0.99 -reads 0.9 -rates 24000 -reps 1
b -specs cola -alphas 0.99 -reads 0.9 -rates 20000 -reps 1
kill $P
bash $H stop > /dev/null
echo "=== GATE DONE $(date)"
