#!/usr/bin/env bash
# Runs LookAsideDynamic configurations (default: all dyn_*.cfg) and writes
# <cfg>.out. ok_* configurations are checked exhaustively and must report no
# error; bug_* variants are explored by random simulation (TLC -simulate, up to
# SIM_SECONDS) and are expected to report a violation (acceptOld does not, see
# the paper's §7). BFS=1 checks bug variants exhaustively too (breadth-first,
# shortest counterexample), as for the paper's results.
cd "$(dirname "$0")"
J=${JAVA:-java}
T=${TLA2TOOLS:-tools/tla2tools.jar}   # the jar used for the paper (SHA-256 f2f243b0...)
for c in ${@:-dyn_*.cfg}; do
  n=${c%.cfg}
  case $n in
    *bug*) if [ "${BFS:-0}" = 1 ]; then
             "$J" -XX:+UseParallelGC -cp "$T" tlc2.TLC -workers auto -deadlock -config "$n.cfg" LookAsideDynamic.tla > "$n.out" 2>&1
           else
             perl -e 'alarm shift; exec @ARGV' "${SIM_SECONDS:-1200}" \
               "$J" -XX:+UseParallelGC -cp "$T" tlc2.TLC -workers auto -deadlock -simulate num=100000000 -depth 80 \
               -config "$n.cfg" LookAsideDynamic.tla > "$n.out" 2>&1
           fi ;;
    *)     "$J" -XX:+UseParallelGC -cp "$T" tlc2.TLC -workers auto -deadlock -config "$n.cfg" LookAsideDynamic.tla > "$n.out" 2>&1 ;;
  esac
  r=$(grep -m1 -oE 'No error has been found|is violated' "$n.out")
  s=$(grep -oE '[0-9,]+ distinct states found|[0-9,]+ states checked' "$n.out" | tail -1)
  echo "$n: ${r:-no violation found within the time limit} ($s)"
done
