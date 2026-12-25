import socket,time
IP='192.168.42.104'; W=('slabs_moved','slab_reassign_running','slab_reassign_rescues','slab_reassign_busy_items','slab_reassign_evictions_nomem','slab_reassign_inline_reclaim','hash_is_expanding','lru_crawler_running','curr_connections','total_connections','evictions','direct_reclaims','rejected_connections','listen_disabled_num')
def cpu(pid):
    f=open(f'/proc/{pid}/stat').read().split(); return int(f[13])+int(f[14])
end=time.time()+6*3600; s=None; prev={}
while time.time()<end:
    try:
        if s is None:
            s=socket.create_connection((IP,9300),2); s.settimeout(5); f=s.makefile('rb'); prev={}; last=time.time()
        a=time.time(); s.sendall(b'mn\r\n'); f.readline(); ping=(time.time()-a)*1000
        s.sendall(b'stats\r\n'); d={}
        while True:
            l=f.readline().split()
            if not l: raise OSError('closed')
            if l[0]==b'END': break
            d[l[1].decode()]=l[2].decode()
        gap=(a-last)*1000
        if ping>12 or gap>80:
            ch={k:int(d.get(k,0))-int(prev.get(k,0)) for k in W if prev and d.get(k)!=prev.get(k)}
            u=(float(d['rusage_user'])+float(d['rusage_system'])-float(prev.get('rusage_user',0))-float(prev.get('rusage_system',0)))*1000
            print(time.strftime('%H:%M:%S'),f'ping={ping:.0f}ms loopgap={gap:.0f}ms mc_cpu_ms={u:.0f}',ch,flush=True)
        prev=d; last=a; time.sleep(0.04)
    except Exception as e:
        s=None; time.sleep(1)
