# Single-host testbed on elder: usage run.sh <label> <memcached extra options...>
cd /tmp/sa29ali-diag
B=~/chash-mh/bin15; MC=~/chash-mh/memcached; L=$1; shift
: > pids
bg() { n=$1; shift; setsid taskset -c 2-15 "$@" > $L.$n.log 2>&1 < /dev/null & echo $! >> pids; }
bg mem $B/membership -listen 127.0.0.1:9100 -timeout 1500ms
bg be $B/backend -listen 127.0.0.1:9200 -service 5ms -concurrency 512
sleep 1
for i in 0 1 2 3; do bg px$i $B/sproxy -listen 127.0.0.1:$((9000+10*i)) -admin 127.0.0.1:$((9001+10*i)) -membership 127.0.0.1:9100 -backend 127.0.0.1:9200; done
bg ctl $B/controller -admin 127.0.0.1:9400 -membership 127.0.0.1:9100 -proxies 127.0.0.1:9001,127.0.0.1:9011,127.0.0.1:9021,127.0.0.1:9031
for i in 0 1; do LD_LIBRARY_PATH=$MC/lib bg mc$i taskset -c $i $MC/bin/memcached -p $((9300+2*i)) -U 0 -l 127.0.0.1 -m 64 -t 1 "$@"; done
sleep 1
for i in 0 1; do bg sh$i $B/mcshim -id $i -memcached 127.0.0.1:$((9300+2*i)) -admin 127.0.0.1:$((9301+2*i)) -advertise-admin 127.0.0.1:$((9301+2*i)) -membership 127.0.0.1:9100; done
sleep 2
cat > mon.py <<'P'
import socket,time,sys
s=socket.create_connection(('127.0.0.1',9300)); f=s.makefile('rb')
keys=['slabs_moved','slab_reassign_running','lru_crawler_running','lru_crawler_starts','hash_is_expanding','hash_power_level','evictions','reclaimed','crawler_reclaimed','curr_items','lru_maintainer_juggles','slab_reassign_rescues','slab_reassign_evictions_nomem']
prev={}; t0=time.time()
while time.time()-t0<130:
    a=time.time(); s.sendall(b'stats\r\n'); d={}
    while True:
        l=f.readline().split()
        if l[0]==b'END': break
        d[l[1].decode()]=l[2].decode()
    dt=(time.time()-a)*1000
    ch={k:(prev.get(k),d.get(k)) for k in ('slabs_moved','lru_crawler_running','lru_crawler_starts','hash_is_expanding','hash_power_level','slab_reassign_running') if prev and prev.get(k)!=d.get(k)}
    if dt>15 or ch: print(f"{time.time()-t0:6.2f}s lat={dt:.0f}ms {ch}",flush=True)
    prev=d; time.sleep(0.05)
print({k:prev.get(k) for k in keys})
P
taskset -c 2-15 $B/bench -exp write -out out_$L -sizes $B/value_sizes_cluster34.txt -proxies 127.0.0.1:9000,127.0.0.1:9010,127.0.0.1:9020,127.0.0.1:9030 -proxy-admins 127.0.0.1:9001,127.0.0.1:9011,127.0.0.1:9021,127.0.0.1:9031 -membership 127.0.0.1:9100 -backend 127.0.0.1:9200 -controller 127.0.0.1:9400 -keys 1000000 -cache-svc 13us -backend-conc 512 -workers 1024 -tau 30 -warm 60 -dur 30 -nproxies 4 -db-versions assign -specs memento+alloc+wait -ns 1 -min-cache 67108864 -empty-start -rates 20000 -reps 1 -trace-rules -refill-window 1 -workloads trace:c48=/tmp/sa29ali-diag/c48.csv > $L.bench.log 2>&1 &
BP=$!
while ! grep -q ' run ' $L.bench.log; do sleep 0.2; kill -0 $BP || break; done
python3 mon.py > $L.mon.log 2>&1
wait $BP
kill $(cat pids); echo "$L done"; tail -3 $L.bench.log
