#!/usr/bin/env bash
# After campaign v3: CoLA with store-assigned versions (registered with v3).
set -u
cd ~/chash-mh
export BIN=~/chash-mh/bin12
H=~/chash-mh/paper_cluster.sh; OUT=/tmp/chash-paper/res_v3
V=192.168.42.103; E=192.168.42.102; C=192.168.42.104
while ! grep -q "V3 QUEUE DONE" /tmp/chash-paper/queue_v3.log 2>/dev/null; do sleep 120; done
bash $H stop > /dev/null; sleep 2
env NCACHE=33 PPH=4 PROXY_HOSTS="$V $E" CACHE=$C bash $H start | tail -1
P8C=$V:9000,$V:9010,$V:9020,$V:9030,$E:9000,$E:9010,$E:9020,$E:9030
P8A=$V:9001,$V:9011,$V:9021,$V:9031,$E:9001,$E:9011,$E:9021,$E:9031
taskset -c 4-31 $BIN/bench -exp dbver -out $OUT -sizes $BIN/value_sizes_cluster34.txt -proxies $P8C -proxy-admins $P8A \
  -keys 1000000 -cache-svc 500us -backend-conc 128 -workers 1024 -tau 30 -warm 60 -dur 30 \
  -specs cola -alphas 0.99 -reads 0.9 -rates 20000 -reps 5 -nproxies 4 -db-versions assign
bash $H stop > /dev/null
echo "=== V3B DONE $(date)"
