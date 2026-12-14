#!/usr/bin/env bash
# After campaign v3: recalibrate memcached on the cache host with the fixed
# mccal (every present-key delete finds its key).
set -u
D=/tmp/chash-paper; OUT=$D/res_v3; C=192.168.42.104
MC=$HOME/chash-mh/memcached; TOOL=$HOME/chash-mh/tools/mccal
while ! grep -q "V3B DONE" $D/queue_v3b.log 2>/dev/null; do sleep 120; done
ssh -n $C "LD_LIBRARY_PATH=$MC/lib setsid taskset -c 0 $MC/bin/memcached -p 11999 -U 0 -l 127.0.0.1 -m 256 -t 1 > /dev/null 2>&1 < /dev/null & M=\$!; sleep 1; \
  taskset -c 8-15 $TOOL -addr 127.0.0.1:11999 -conns 32 -ops 200000; kill \$M" > $OUT/mccal_cluster.json 2> $OUT/mccal_cluster.log
echo "=== V3C DONE $(date)"
