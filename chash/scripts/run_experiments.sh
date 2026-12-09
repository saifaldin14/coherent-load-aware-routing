#!/usr/bin/env bash
# Runs the live experiments (E2, E3) on the Docker testbed with tc netem, and
# the offline ones (E1, remapping, E4) with the router code. Results go to
# results/. Re-running resumes: completed live runs are skipped.
#
#   scripts/run_experiments.sh offline   # E1, remap, E4 (E4 needs an idle machine)
#   scripts/run_experiments.sh live      # E3 churn, then E2 steady state
#   scripts/run_experiments.sh extra     # E5 tight backing store, E6 capacity-limited caches, E7 no netem
#   scripts/run_experiments.sh all
set -euo pipefail
cd "$(dirname "$0")/.."
WHAT=${1:-all}
REPS=${REPS:-5}
RATE=${RATE:-8000}
mkdir -p results/live

offline() {
  go build -o /tmp/chash-bin/ ./cmd/sim ./cmd/tracetool
  /tmp/chash-bin/tracetool
  /tmp/chash-bin/sim e4 -reps "$REPS" -out results/e4_cost.csv
  /tmp/chash-bin/sim e1 -reps "$REPS" -out results/e1_balance.csv
  /tmp/chash-bin/sim remap -reps "$REPS" -out results/e3_remap.csv
  /tmp/chash-bin/sim rjpaper -out results/rjch_validation.csv
}

live() {
  local compose="docker compose -f deploy/docker-compose.yml"
  [ -f deploy/docker-compose.yml ] || deploy/gen_compose.sh 33
  docker build -t chash:latest .
  $compose up -d
  sleep 3
  local run="$compose run --rm -T runner runner -proxy proxy:9000 -proxy-admin proxy:9001
    -membership membership:9100 -backend backend:9200 -sizes data/value_sizes_cluster34.txt
    -out results/live -rate $RATE -reps $REPS -warm 6 -warm-mult 2"
  # E3: membership churn at N=16, alpha=0.99 (event at t=6 s of 22 s).
  $run -exp e3 -events join,leave,crash,burst -alphas 0.99 -ns 16 -dur 22 -event-at 6
  # E2: steady state across skew, then across tier size, then trace replay.
  # At alpha=0.6 a 2x warm-up would push the miss rate past the backing
  # store's capacity and leave a backlog, so warm up at the offered load.
  $run -exp e2 -events none -alphas 0.6 -ns 16 -dur 10 -warm 10 -warm-mult 1
  $run -exp e2 -events none -alphas 0.99,0.9,1.2 -ns 16 -dur 10
  $run -exp e2 -events none -alphas 0.99 -ns 8,32 -dur 10
  $run -exp e2 -events none -workload trace -trace data/twitter/cluster34.sample.csv -ns 16 -dur 10 -warm 10 -warm-mult 1
  $compose down
}

extra() {
  local compose="docker compose -f deploy/docker-compose.yml"
  docker build -t chash:latest .
  deploy/gen_compose.sh 33
  $compose up -d
  sleep 3
  local base="$compose run --rm -T runner runner -proxy proxy:9000 -proxy-admin proxy:9001
    -membership membership:9100 -backend backend:9200 -sizes data/value_sizes_cluster34.txt
    -rate $RATE -reps $REPS -alphas 0.99 -ns 16"
  # E5: churn with a backing store of exactly 12 x (1 / 5 ms) = 2,400 req/s
  # (about 1.4x its steady-state load) during the measurement; the warm-up uses
  # the full 32-slot store so that every scheme starts in steady state. Clients
  # keep the usual 512 connections: when the store overloads, requests wait for
  # a free connection, as in a web tier whose worker pool is exhausted.
  $base -out results/live -exp e5 -events crash,burst -dur 22 -event-at 6 -warm 10 -warm-mult 1 \
    -backend-conc 12 -backend-conc-warm 32 -backend-mode vt -schemes modulo,ring-v100,maglev,memento,chbl-e0.25,rjch-e0.25
  # E6: every cache server serves one request per 1 ms (1,000 ops/s); timeouts
  # are the measured effect here, so they do not invalidate a run.
  for r in 6000 8000; do
    $base -out results/live -exp "e6_r$r" -rate "$r" -events none -dur 10 -warm 8 -warm-mult 1 \
      -cache-svc 1ms -max-cache-err 1 -schemes ring-v100,maglev,memento,chbl-e0.05,chbl-e0.25,rjch-e0.25
  done
  $compose down
  # E7: the core runs again without netem (container RTT about 0.2 ms).
  NETEM_DELAY= deploy/gen_compose.sh 33
  $compose up -d
  sleep 3
  $base -out results/live_nonetem -exp e2 -events none -dur 10 -warm 6 -warm-mult 2
  $base -out results/live_nonetem -exp e3 -events crash -dur 22 -event-at 6 -warm 6 -warm-mult 2
  $compose down
  deploy/gen_compose.sh 33
}

case "$WHAT" in
  offline) offline ;;
  live) live ;;
  extra) extra ;;
  all) offline; live ;;
  *) echo "usage: $0 offline|live|extra|all" >&2; exit 2 ;;
esac
