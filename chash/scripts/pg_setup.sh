#!/usr/bin/env bash
# Create and start the PostgreSQL instance used as the real backing database
# (user space, no root). Run on the front-end node.
#
#   PGBIN=/tmp/sa29ali-build/pg/bin bash pg_setup.sh init    # initdb + load kv
#   PGBIN=... bash pg_setup.sh start | stop
#
# The server is pinned to PG_CPUS cores so that the database, not the
# client, is the scarce resource. Table kv(k text primary key, ver bigint,
# v bytea) holds every synthetic key (reps 0..REPS-1) with a 256-byte value.
set -eu
PGBIN=${PGBIN:-/tmp/sa29ali-build/pg/bin}
PGDATA=${PGDATA:-/tmp/sa29ali-pg/data}
PGPORT=${PGPORT:-5433}
PG_CPUS=${PG_CPUS:-0-1}
KEYS=${KEYS:-1000000}
REPS=${REPS:-3}
export PATH=$PGBIN:$PATH

start() {
  taskset -c "$PG_CPUS" pg_ctl -D "$PGDATA" -l "$PGDATA/../pg.log" -o "-p $PGPORT" -w start
}

case "${1:-}" in
init)
  mkdir -p "$(dirname "$PGDATA")"
  initdb -D "$PGDATA" -U postgres --auth=trust > /dev/null
  cat >> "$PGDATA/postgresql.conf" <<EOF
listen_addresses = 'localhost'
max_connections = 200
shared_buffers = 4GB
synchronous_commit = off
max_wal_size = 8GB
checkpoint_timeout = 30min
EOF
  start
  psql -p "$PGPORT" -U postgres -q <<EOF
CREATE TABLE kv (k text PRIMARY KEY, ver bigint NOT NULL DEFAULT 0, v bytea NOT NULL);
INSERT INTO kv (k, v)
  SELECT format('r%s:k%s', r, lpad(i::text, 8, '0')), decode(repeat('00', 256), 'hex')
  FROM generate_series(0, $REPS - 1) r, generate_series(0, $KEYS - 1) i;
VACUUM ANALYZE kv;
EOF
  psql -p "$PGPORT" -U postgres -Atc "SELECT count(*), pg_size_pretty(pg_total_relation_size('kv')) FROM kv"
  ;;
start) start ;;
stop) pg_ctl -D "$PGDATA" -m fast stop ;;
*) echo "usage: $0 init|start|stop" >&2; exit 2 ;;
esac
