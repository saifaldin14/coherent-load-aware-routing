import socket, json, time, sys
out = open(sys.argv[1], 'a')
def call(host, port, cmd):
    try:
        s = socket.create_connection((host, port), timeout=2); s.sendall((cmd + '\n').encode()); b = b''
        while not b.endswith(b'\n'):
            d = s.recv(1 << 20)
            if not d: break
            b += d
        s.close(); t = b.decode().strip()
        return json.loads(t[2:]) if t.startswith('J ') else t
    except Exception as e:
        return {'err': str(e)}
while True:
    rec = {'t': time.time(), 'cache': {}, 'proxy': []}
    for i in range(33):
        m = call('192.168.42.104', 9301 + 2 * i, 'STATS')
        if isinstance(m, dict) and 'ops' in m:
            rec['cache'][i] = {k: m.get(k) for k in ('ops', 'gets', 'hits', 'sets', 'dels', 'rejected', 'inflight', 'max_queue')}
    rec['plan'] = call('127.0.0.1', 9400, 'PLANDUMP')
    for port in (9001, 9011, 9021, 9031):
        m = call('192.168.42.103', port, 'STATS')
        if isinstance(m, dict):
            rec['proxy'].append({k: m.get(k) for k in ('gets', 'sets', 'hits', 'bypass', 'invalidations', 'invalidation_errors', 'updates', 'update_conflicts', 'write_failures', 'cache_errors', 'spread_reads', 'plan_hot', 'plan_extra_replicas', 'backend_calls')})
    out.write(json.dumps(rec) + '\n'); out.flush()
    time.sleep(3)
