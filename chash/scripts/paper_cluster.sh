#!/usr/bin/env bash
# Paper testbed on the rift cluster (run on the front-end node, e.g. baron).
#
#   bash paper_cluster.sh start   # start every service (detached), print addresses
#   bash paper_cluster.sh stop    # stop everything started by "start"
#
# Layout (private 192.168.42.x network):
#   FRONT  : membership, backing store (+ PostgreSQL if PG is set), controller, bench
#   CACHE  : NCACHE cache servers (IDs 0..NCACHE-1; the highest IDs serve as gutter)
#   PROXY_HOSTS : PPH selective proxies per host
# Binaries come from $BIN (a directory on the shared home). PIDs are kept in
# /tmp/chash-paper/pids on each host.
# MEMCACHED=1 runs real memcached (one thread, pinned to its own core) behind
# cmd/mcshim instead of the emulated cache servers; MC_BIN is the memcached
# install prefix (lib/ holds libevent for hosts that lack it); MC_OPTS adds
# memcached options, and MC_CPUS is the number of cores each instance may use (default 1).
set -u
BIN=${BIN:-$HOME/chash-mh/bin}
CACHE=${CACHE:-192.168.42.104}
PROXY_HOSTS=${PROXY_HOSTS:-"192.168.42.103"}
PPH=${PPH:-4}
NCACHE=${NCACHE:-17}
STORE_SVC=${STORE_SVC:-5ms}
STORE_CONC=${STORE_CONC:-32}
PG=${PG:-}
FRONT=$(hostname -I | cut -d' ' -f1)
SSH="ssh -n -o BatchMode=yes -o ConnectTimeout=10 -o StrictHostKeyChecking=accept-new"
D=/tmp/chash-paper

stop_host() { # host
  $SSH "$1" "test -f $D/pids && kill \$(cat $D/pids) 2>/dev/null; rm -f $D/pids" || true
}

case "${1:-}" in
stop)
  # Also every host the last "start" used, so that a "stop" without the same
  # environment cannot leave services behind.
  for h in $(cat $D/hosts 2>/dev/null) $CACHE $PROXY_HOSTS; do stop_host "$h"; done
  stop_host "$FRONT"
  echo stopped
  ;;
start)
  # Refuse to start over a leftover service: a stale proxy that keeps its port
  # would silently serve part of the next runs.
  for h in $PROXY_HOSTS $CACHE $FRONT; do
    if $SSH "$h" "ss -ltn | grep -qE ':(90[0-7][01]|9100|9200|9400|93[0-9]{2}) '"; then
      echo "ERROR: service ports already in use on $h; stop the leftover process first" >&2
      exit 1
    fi
  done
  mkdir -p $D
  : > $D/pids
  echo $CACHE $PROXY_HOSTS > $D/hosts
  bg() { name=$1; shift; setsid "$@" > "$D/$name.log" 2>&1 < /dev/null & echo $! >> $D/pids; }
  bg membership "$BIN/membership" -listen :9100 -timeout 1500ms
  bg backend "$BIN/backend" -listen :9200 -service "$STORE_SVC" -concurrency "$STORE_CONC" ${PG:+-pg "$PG"}
  sleep 1
  PCLI="" PADM=""
  for h in $PROXY_HOSTS; do
    cmd="mkdir -p $D; : > $D/pids;"
    for ((i = 0; i < PPH; i++)); do
      cmd="$cmd setsid $BIN/sproxy -listen :$((9000 + 10 * i)) -admin :$((9001 + 10 * i)) -membership $FRONT:9100 -backend $FRONT:9200 > $D/sproxy$i.log 2>&1 < /dev/null & echo \$! >> $D/pids;"
      PCLI="$PCLI${PCLI:+,}$h:$((9000 + 10 * i))"
      PADM="$PADM${PADM:+,}$h:$((9001 + 10 * i))"
    done
    $SSH "$h" "$cmd"
  done
  bg controller "$BIN/controller" -admin :9400 -membership "$FRONT:9100" -proxies "$PADM"
  cmd="mkdir -p $D; : > $D/pids; IP=\$(hostname -I | cut -d' ' -f1);"
  if [ "${MEMCACHED:-0}" = 1 ]; then
    MC=${MC_BIN:-$HOME/chash-mh/memcached}
    cmd="$cmd NC=\$(nproc); for i in \$(seq 0 $((NCACHE - 1))); do"
    cmd="$cmd LD_LIBRARY_PATH=$MC/lib setsid taskset -c \$((i * ${MC_CPUS:-1} % NC))-\$((i * ${MC_CPUS:-1} % NC + ${MC_CPUS:-1} - 1)) $MC/bin/memcached -p \$((9300 + 2 * i)) -U 0 -l \$IP -m 64 -t 1 ${MC_OPTS:-} > $D/memcached\$i.log 2>&1 < /dev/null & echo \$! >> $D/pids;"
    cmd="$cmd done; sleep 1; for i in \$(seq 0 $((NCACHE - 1))); do setsid $BIN/mcshim -id \$i -memcached \$IP:\$((9300 + 2 * i)) -admin :\$((9301 + 2 * i)) -advertise-admin \$IP:\$((9301 + 2 * i)) -membership $FRONT:9100 > $D/cache\$i.log 2>&1 < /dev/null & echo \$! >> $D/pids; done"
  else
  cmd="$cmd for i in \$(seq 0 $((NCACHE - 1))); do setsid $BIN/cacheserver -id \$i -listen :\$((9300 + 2 * i)) -admin :\$((9301 + 2 * i)) -advertise \$IP:\$((9300 + 2 * i)) -advertise-admin \$IP:\$((9301 + 2 * i)) -membership $FRONT:9100 > $D/cache\$i.log 2>&1 < /dev/null & echo \$! >> $D/pids; done"
  fi
  $SSH "$CACHE" "$cmd"
  sleep 2
  echo "PROXIES=$PCLI"
  echo "PROXY_ADMINS=$PADM"
  echo "FRONT=$FRONT"
  ;;
*)
  echo "usage: $0 start|stop" >&2
  exit 2
  ;;
esac
