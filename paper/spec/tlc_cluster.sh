#!/usr/bin/env bash
# TLA+ reruns for the updated LookAsideDynamic model (lease-bounded fills,
# rejoin). Waits for the cluster campaign, then runs the large correct
# configurations on baron and everything else on herald (3 at a time there,
# so TLC's disk queues fit). Each run is capped at 36 h. Outputs: ~/chash-mh/spec3/*.out
set -u
S=$HOME/chash-mh/spec3
while ! grep -q "V3C DONE" /tmp/chash-paper/queue_v3c.log 2>/dev/null; do sleep 120; done
echo "=== start $(date)"
run() { # host parallel workers heap cfgs...
  local h=$1 par=$2 w=$3 x=$4; shift 4
  ssh -n -o BatchMode=yes $h "cd $S && printf '%s\n' $* | xargs -P $par -I{} sh -c 'timeout 36h java -Xmx${x}g -XX:+UseParallelGC -cp tools/tla2tools.jar tlc2.TLC -workers $w -deadlock -metadir /tmp/tlc-sa29ali/{} -config {}.cfg LookAsideDynamic.tla > {}.out 2>&1; rm -rf /tmp/tlc-sa29ali/{}; echo {} \$(grep -m1 -oE \"No error has been found|is violated|Error: when writing\" {}.out) \$(date)'"
}
run 192.168.42.101 3 10 16 dyn_ok_fail_delete dyn_ok_plan_update dyn_ok_rejoin_delete &
run 192.168.42.104 3 10 16 dyn_bug_lateLease dyn_ok_plan_delete dyn_bug_noGrace dyn_bug_tightGrace dyn_bug_earlyRetire \
  dyn_bug_restartTrust dyn_bug_noQuiet dyn_bug_ackAfterFail dyn_bug_acceptOld dyn_bug_slowPlans dyn_bug_updNoTTL &
wait
echo "=== TLC3 DONE $(date)"
