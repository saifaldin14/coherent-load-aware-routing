#!/usr/bin/env bash
# Multi-host check without Docker or netem. Run it on the front-end node of a
# cluster whose nodes share the home directory and accept key-based SSH from
# each other:
#
#   GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o bin/ ./cmd/...   (on any machine)
#   copy bin/, data/value_sizes_cluster34.txt and this script to ~/chash-mh/ on the cluster
#   CACHE_HOSTS="192.168.42.103 192.168.42.104" bash ~/chash-mh/run_multihost.sh
#
# Use addresses on the cluster's private network: node names may resolve to
# public addresses whose SSH port is closed between nodes.
#
# The membership service, backing store, proxy and load generator run on this
# host; NCACHE cache servers are spread round-robin over CACHE_HOSTS. Results go
# to ~/chash-mh/results. Every process started is stopped by PID at the end.
set -u
BIN=${BIN:-~/chash-mh/bin}
OUT=${OUT:-~/chash-mh/results}
CACHE_HOSTS=${CACHE_HOSTS:-"192.168.42.103 192.168.42.104"}
NCACHE=${NCACHE:-33}
REPS=${REPS:-5}
FRONT_IP=$(hostname -I | cut -d' ' -f1)
SSHOPT="-o BatchMode=yes -o ConnectTimeout=10 -o StrictHostKeyChecking=accept-new"
mkdir -p "$OUT" /tmp/chash-mh
PIDS=/tmp/chash-mh/pids
: > "$PIDS"
start() { setsid "$@" > "/tmp/chash-mh/$(basename "$1").log" 2>&1 < /dev/null & echo $! >> "$PIDS"; }

stop_all() {
  for h in $CACHE_HOSTS; do
    ssh $SSHOPT "$h" 'kill $(cat /tmp/chash-mh/pids) 2>/dev/null; rm -f /tmp/chash-mh/pids'
  done
  kill $(cat "$PIDS") 2>/dev/null
}
trap stop_all EXIT

start "$BIN/membership" -listen :9100 -timeout 1500ms
start "$BIN/backend" -listen :9200 -service 5ms -concurrency 32
start "$BIN/proxy" -listen :9000 -admin :9001 -membership "$FRONT_IP:9100" -backend "$FRONT_IP:9200" -cache-timeout 20ms
sleep 1

read -r -a hosts <<< "$CACHE_HOSTS"
nh=${#hosts[@]}
for ((h = 0; h < nh; h++)); do
  ids=$(seq "$h" "$nh" $((NCACHE - 1)) | tr '\n' ' ')
  ssh $SSHOPT "${hosts[$h]}" "mkdir -p /tmp/chash-mh; : > /tmp/chash-mh/pids
    IP=\$(hostname -I | cut -d' ' -f1)
    for i in $ids; do
      setsid $BIN/cacheserver -id \$i -listen :\$((9300 + 2 * i)) -admin :\$((9301 + 2 * i)) \
        -advertise \$IP:\$((9300 + 2 * i)) -advertise-admin \$IP:\$((9301 + 2 * i)) \
        -membership $FRONT_IP:9100 > /tmp/chash-mh/cache\$i.log 2>&1 < /dev/null &
      echo \$! >> /tmp/chash-mh/pids
    done"
done
sleep 2

R="$BIN/runner -proxy 127.0.0.1:9000 -proxy-admin 127.0.0.1:9001 -membership 127.0.0.1:9100
  -backend 127.0.0.1:9200 -sizes $BIN/value_sizes_cluster34.txt -out $OUT -reps $REPS -alphas 0.99 -ns 16"
$R -exp e2 -events none -dur 10 -warm 6 -warm-mult 2
$R -exp e3 -events crash -dur 22 -event-at 6 -warm 6 -warm-mult 2
echo DONE
