#!/usr/bin/env bash
# Runs every LookAsideDynamic configuration given (default: all dyn_*.cfg),
# writing <cfg>.out. Bug variants must report a violation; ok variants none.
cd "$(dirname "$0")"
J=${JAVA:-~/tools/jdk-21.0.13.1+2/Contents/Home/bin/java}
for c in ${@:-dyn_*.cfg}; do
  n=${c%.cfg}
  "$J" -XX:+UseParallelGC -cp ${TLA2TOOLS:-~/tools/tla2tools.jar} tlc2.TLC -workers auto -deadlock -config "$n.cfg" LookAsideDynamic.tla > "$n.out" 2>&1
  r=$(grep -m1 -oE 'No error has been found|is violated' "$n.out")
  s=$(grep -oE '[0-9]+ distinct states found' "$n.out" | tail -1)
  echo "$n: ${r:-?} ($s)"
done
