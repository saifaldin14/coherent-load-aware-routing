#!/bin/sh
# Adds a one-way egress delay with tc netem (needs CAP_NET_ADMIN), then runs
# the container's command. NETEM_DELAY=250us gives about 0.5 ms RTT per hop.
if [ -n "$NETEM_DELAY" ]; then
  if tc qdisc replace dev eth0 root netem delay "$NETEM_DELAY" 2>/dev/null; then
    echo "netem: eth0 delay $NETEM_DELAY"
  else
    echo "netem: could not configure delay" >&2
  fi
fi
exec "$@"
