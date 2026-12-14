#!/usr/bin/env bash
# Writes a TLC configuration for LookAsideDynamic.tla.
# mkcfg.sh name mode bug writes changes failures proxyRestarts ctlRestarts
cat > "$1.cfg" <<EOF
SPECIFICATION Spec
CONSTANTS
  Proxies = {p1, p2}
  Readers = {r1}
  Writers = {w1}
  Mode = "$2"
  Bug = "$3"
  Grace = ${GRACE:-3}
  PlanGrace = 1
  MaxDelay = 1
  TTL = 2
  Lease = ${LEASE:-1}
  MaxReads = 2
  MaxWrites = $4
  MaxChanges = $5
  Failures = $6
  ProxyRestarts = $7
  CtlRestarts = $8
SYMMETRY Sym
INVARIANTS FreshRead TypeOK
EOF
