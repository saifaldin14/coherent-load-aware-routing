#!/usr/bin/env bash
# Campaign v2 with CoLA. First one CoLA run in the core configuration (rep 0,
# recorded like any other run); if it did not collapse, the whole queue runs
# with CoLA, otherwise without it (EXCLUDE) and the log says why.
#   setsid -f bash paper_queue_v2_all.sh > /tmp/chash-paper/queue_v2.log 2>&1 < /dev/null
set -u
cd ~/chash-mh
export BIN=${BIN:-~/chash-mh/bin10}
export OUT=${OUT:-/tmp/chash-paper/res_v2}
H=~/chash-mh/paper_cluster.sh
V=192.168.42.103; E=192.168.42.102; C=192.168.42.104
P8C=$V:9000,$V:9010,$V:9020,$V:9030,$E:9000,$E:9010,$E:9020,$E:9030
P8A=$V:9001,$V:9011,$V:9021,$V:9031,$E:9001,$E:9011,$E:9021,$E:9031
mkdir -p $OUT
bash $H stop > /dev/null; sleep 2
env NCACHE=33 PPH=4 PROXY_HOSTS="$V $E" CACHE=$C bash $H start | tail -3
echo "=== CoLA gate $(date)"
taskset -c 4-31 $BIN/bench -exp stale -out $OUT -sizes $BIN/value_sizes_cluster34.txt \
  -proxies "$P8C" -proxy-admins "$P8A" -keys 1000000 -cache-svc 500us -backend-conc 128 \
  -workers 1024 -tau 30 -warm 60 -dur 30 -specs cola -alphas 0.99 -reads 0.9 -rates 20000 -reps 1 -nproxies 4
ok=$(python3 - "$OUT/stale_summary.csv" <<'PY'
import csv, sys
rows = [r for r in csv.DictReader(open(sys.argv[1])) if r["spec"] == "cola"]
r = rows[-1] if rows else None
print(1 if r and float(r["hit"]) > 0.5 and float(r["throughput"]) > 15000 else 0)
PY
)
if [ "$ok" = 1 ]; then
  echo "=== CoLA gate passed: full queue $(date)"
  EXCLUDE='^$' bash ~/chash-mh/paper_queue_v2.sh
else
  echo "=== CoLA gate FAILED (collapse); running baselines only $(date)"
  EXCLUDE='^(cola|pegasus.*)$' bash ~/chash-mh/paper_queue_v2.sh
fi
