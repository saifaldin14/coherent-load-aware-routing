#!/usr/bin/env bash
# Validation of the CPU-quota cap on one memcached (paper/REGISTRATIONS.md, "Real
# memcached under overload"). Run on the cache host; prints one JSON line per test.
#   usage: cap_validate.sh <mccal binary> [memcached prefix] [quota ...]
set -u
MCCAL=$1
MC=${2:-$HOME/chash-mh/memcached}
shift $(($# > 1 ? 2 : 1))
export XDG_RUNTIME_DIR=/run/user/$(id -u)
ADDR=127.0.0.1:11999

for q in "${@:-2.6%}"; do
  LD_LIBRARY_PATH=$MC/lib setsid systemd-run --user --scope -q -p CPUQuota=$q -p CPUQuotaPeriodSec=10ms \
    taskset -c 0 "$MC/bin/memcached" -p 11999 -U 0 -l 127.0.0.1 -m 64 -t 1 > /dev/null 2>&1 < /dev/null &
  M=$!
  sleep 1
  taskset -c 8-15 "$MCCAL" -addr $ADDR -conns 32 -ops 20000 -keys 2000 2> /dev/null |
    python3 -c 'import json,sys; [print(json.dumps({"quota": sys.argv[1], "test": "saturation", "op": r["op"], "ops_per_s": round(r["ops_per_s"])})) for r in json.load(sys.stdin)]' "$q"
  for conns in 8 64; do
    for rate in 500 1000 1500; do
      taskset -c 8-15 "$MCCAL" -addr $ADDR -conns $conns -rate $rate -dur 8s -keys 2000 |
        python3 -c 'import json,sys; r=json.load(sys.stdin); print(json.dumps({"quota": sys.argv[1], "test": "fixed_rate", "conns": int(sys.argv[2]), **r}))' "$q" $conns
    done
  done
  kill $M
  sleep 1
done
