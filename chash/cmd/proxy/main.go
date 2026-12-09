// Command proxy is the routing proxy of the look-aside cache tier. It maps
// every key to a cache server with the configured scheme (A1-A9, LRH), fills
// misses from the backing store, and applies the views pushed by the
// membership service to its router.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"chash/internal/hashing"
	"chash/internal/proto"
	"chash/router"
)

const maxServers = 256

// pool keeps at most maxIdle idle connections; the rest are closed, so a
// burst of concurrent requests does not leave thousands of buffered
// connections (and their memory) behind.
type pool struct {
	addr    string
	maxIdle int
	mu      sync.Mutex
	free    []*proto.Conn
}

func (p *pool) closeAll() {
	p.mu.Lock()
	free := p.free
	p.free = nil
	p.mu.Unlock()
	for _, c := range free {
		c.Close()
	}
}

func (p *pool) get(timeout time.Duration) (*proto.Conn, error) {
	p.mu.Lock()
	if n := len(p.free); n > 0 {
		c := p.free[n-1]
		p.free = p.free[:n-1]
		p.mu.Unlock()
		return c, nil
	}
	p.mu.Unlock()
	return proto.Dial(p.addr, timeout)
}

func (p *pool) put(c *proto.Conn) {
	p.mu.Lock()
	if len(p.free) < p.maxIdle {
		p.free = append(p.free, c)
		c = nil
	}
	p.mu.Unlock()
	if c != nil {
		c.Close()
	}
}

type proxy struct {
	mu      sync.RWMutex
	r       router.Router
	bal     router.Balancer
	scheme  string
	opts    router.Options
	view    map[int]string
	viewVer int
	events  []string

	poolMu sync.Mutex
	pools  map[int]*pool

	backend        *pool
	cacheTimeout   time.Duration
	backendTimeout time.Duration

	gets, sets, hits, misses, backendCalls, cacheErrors atomic.Int64
	perServer                                           [maxServers]atomic.Int64
}

func (p *proxy) poolFor(id int) *pool {
	p.poolMu.Lock()
	defer p.poolMu.Unlock()
	pl, ok := p.pools[id]
	addr := p.view[id]
	if !ok || (addr != "" && pl.addr != addr) {
		pl = &pool{addr: addr, maxIdle: 64}
		p.pools[id] = pl
	}
	return pl
}

func (p *proxy) route(h uint64) int {
	if p.bal != nil {
		p.mu.Lock()
		s := p.bal.Route(h)
		p.mu.Unlock()
		return s
	}
	p.mu.RLock()
	s := -1
	if p.r != nil {
		s = p.r.Lookup(h)
	}
	p.mu.RUnlock()
	return s
}

// cacheGet returns (value, hit, err). Any error is treated as a miss.
func (p *proxy) cacheGet(id int, key string, dst []byte) ([]byte, bool, error) {
	pl := p.poolFor(id)
	c, err := pl.get(p.cacheTimeout)
	if err != nil {
		return dst, false, err
	}
	_ = c.C.SetDeadline(time.Now().Add(p.cacheTimeout))
	c.W.WriteString("G " + key + " 0\n")
	if err = c.Flush(); err == nil {
		var line string
		if line, err = c.ReadLine(); err == nil {
			if line == "N" {
				pl.put(c)
				return dst, false, nil
			}
			var n int
			if n, err = proto.ParseLen(line); err == nil {
				if dst, err = c.ReadPayload(n, dst); err == nil {
					pl.put(c)
					return dst, true, nil
				}
			}
		}
	}
	c.Close()
	return dst, false, err
}

func (p *proxy) cacheSet(id int, key string, val []byte) error {
	pl := p.poolFor(id)
	c, err := pl.get(p.cacheTimeout)
	if err != nil {
		return err
	}
	_ = c.C.SetDeadline(time.Now().Add(p.cacheTimeout))
	c.W.WriteString("S " + key + " " + strconv.Itoa(len(val)) + "\n")
	c.W.Write(val)
	if err = c.Flush(); err == nil {
		if _, err = c.ReadLine(); err == nil {
			pl.put(c)
			return nil
		}
	}
	c.Close()
	return err
}

func (p *proxy) backendCall(line string, payload []byte, dst []byte) ([]byte, error) {
	p.backendCalls.Add(1)
	c, err := p.backend.get(time.Second)
	if err != nil {
		return dst, err
	}
	_ = c.C.SetDeadline(time.Now().Add(p.backendTimeout))
	c.W.WriteString(line)
	if payload != nil {
		c.W.Write(payload)
	}
	if err = c.Flush(); err == nil {
		var resp string
		if resp, err = c.ReadLine(); err == nil {
			if resp[0] == 'V' {
				var n int
				if n, err = proto.ParseLen(resp); err == nil {
					dst, err = c.ReadPayload(n, dst)
				}
			}
			if err == nil {
				p.backend.put(c)
				return dst, nil
			}
		}
	}
	c.Close()
	return dst, err
}

func (p *proxy) handleClient(conn net.Conn) {
	pc := proto.NewConn(conn)
	defer pc.Close()
	var val, buf []byte
	for {
		line, err := pc.ReadLine()
		if err != nil {
			return
		}
		f := strings.Fields(line)
		switch {
		case len(f) == 3 && f[0] == "G":
			p.gets.Add(1)
			key := f[1]
			s := p.route(hashing.String(key))
			if s >= 0 && s < maxServers {
				p.perServer[s].Add(1)
			}
			var hit bool
			var cerr error
			val, hit, cerr = p.cacheGet(s, key, val)
			if cerr != nil {
				p.cacheErrors.Add(1)
			}
			if hit {
				p.hits.Add(1)
				err = pc.WriteValue('H', val, len(val))
				break
			}
			p.misses.Add(1)
			val, err = p.backendCall("G "+key+" "+f[2]+"\n", nil, val)
			if err != nil {
				err = pc.WriteLine("E backend: " + err.Error())
				break
			}
			if cerr == nil {
				fill := append([]byte(nil), val...)
				go func() {
					if p.cacheSet(s, key, fill) != nil {
						p.cacheErrors.Add(1)
					}
				}()
			}
			err = pc.WriteValue('M', val, len(val))
		case len(f) == 3 && f[0] == "S":
			p.sets.Add(1)
			n, _ := strconv.Atoi(f[2])
			if buf, err = pc.ReadPayload(n, buf); err != nil {
				return
			}
			key := f[1]
			if _, err = p.backendCall(line+"\n", buf, nil); err != nil {
				err = pc.WriteLine("E backend: " + err.Error())
				break
			}
			// Write-through: the cache server that serves this request gets
			// the new value.
			s := p.route(hashing.String(key))
			if s >= 0 && s < maxServers {
				p.perServer[s].Add(1)
			}
			if p.cacheSet(s, key, buf) != nil {
				p.cacheErrors.Add(1)
			}
			err = pc.WriteLine("O")
		default:
			err = pc.WriteLine("E bad request")
		}
		if err == nil {
			err = pc.Flush()
		}
		if err != nil {
			return
		}
	}
}

// applyView diffs the new view against the router and applies removals then
// additions (in ascending ID order).
func (p *proxy) applyView(line string) {
	f := strings.Fields(line)
	if len(f) < 2 || f[0] != "VIEW" {
		return
	}
	ver, _ := strconv.Atoi(f[1])
	view := map[int]string{}
	for _, m := range f[2:] {
		kv := strings.SplitN(m, "=", 2)
		id, _ := strconv.Atoi(kv[0])
		view[id] = kv[1]
	}
	p.poolMu.Lock()
	p.mu.Lock()
	p.view = view
	p.poolMu.Unlock()
	var added, removed []int
	if p.r != nil {
		cur := map[int]bool{}
		for _, id := range p.r.Servers() {
			cur[id] = true
			if _, ok := view[id]; !ok {
				removed = append(removed, id)
			}
		}
		for id := range view {
			if !cur[id] {
				added = append(added, id)
			}
		}
		sort.Ints(added)
		for _, id := range removed {
			if err := p.r.Remove(id); err != nil {
				log.Printf("remove %d: %v", id, err)
			}
		}
		for _, id := range added {
			if err := p.r.Add(id); err != nil {
				log.Printf("add %d: %v", id, err)
			}
		}
	}
	p.viewVer = ver
	p.events = append(p.events, fmt.Sprintf("%d %d +%v -%v", time.Now().UnixMilli(), ver, added, removed))
	p.mu.Unlock()
}

func (p *proxy) subscribe(addr string) {
	for {
		c, err := proto.Dial(addr, time.Second)
		if err != nil {
			time.Sleep(200 * time.Millisecond)
			continue
		}
		if c.WriteLine("SUB") == nil && c.Flush() == nil {
			for {
				line, err := c.ReadLine()
				if err != nil {
					break
				}
				p.applyView(line)
			}
		}
		c.Close()
		time.Sleep(100 * time.Millisecond)
	}
}

// configure rebuilds the router for scheme once the view reaches minVer.
func (p *proxy) configure(scheme string, minVer int) error {
	deadline := time.Now().Add(5 * time.Second)
	for {
		p.mu.RLock()
		v := p.viewVer
		p.mu.RUnlock()
		if v >= minVer {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("view version %d < %d", v, minVer)
		}
		time.Sleep(5 * time.Millisecond)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	ids := make([]int, 0, len(p.view))
	for id := range p.view {
		ids = append(ids, id)
	}
	r, err := router.New(scheme, ids, p.opts)
	if err != nil {
		return err
	}
	p.r, p.scheme = r, scheme
	p.bal, _ = r.(router.Balancer)
	p.events = nil
	// Start every run with empty connection pools.
	p.poolMu.Lock()
	for _, pl := range p.pools {
		pl.closeAll()
	}
	p.poolMu.Unlock()
	p.backend.closeAll()
	return nil
}

func (p *proxy) resetStats() {
	for _, c := range []*atomic.Int64{&p.gets, &p.sets, &p.hits, &p.misses, &p.backendCalls, &p.cacheErrors} {
		c.Store(0)
	}
	for i := range p.perServer {
		p.perServer[i].Store(0)
	}
}

func (p *proxy) stats() string {
	per := map[string]int64{}
	for i := range p.perServer {
		if v := p.perServer[i].Load(); v > 0 {
			per[strconv.Itoa(i)] = v
		}
	}
	p.mu.RLock()
	m := map[string]any{
		"scheme": p.scheme, "view_version": p.viewVer, "view_events": p.events,
		"gets": p.gets.Load(), "sets": p.sets.Load(), "hits": p.hits.Load(), "misses": p.misses.Load(),
		"backend_calls": p.backendCalls.Load(), "cache_errors": p.cacheErrors.Load(), "per_server": per,
	}
	if p.r != nil {
		m["servers"] = p.r.Servers()
	}
	p.mu.RUnlock()
	b, _ := json.Marshal(m)
	return "J " + string(b)
}

// warm stores the given keys directly in their home servers (no backend
// traffic). It pre-populates caches before a run.
func (p *proxy) warm(pc *proto.Conn, n int) error {
	type item struct {
		key  string
		size int
	}
	items := make([]item, 0, n)
	for i := 0; i < n; i++ {
		line, err := pc.ReadLine()
		if err != nil {
			return err
		}
		f := strings.Fields(line)
		if len(f) != 2 {
			continue
		}
		sz, _ := strconv.Atoi(f[1])
		items = append(items, item{f[0], sz})
	}
	var wg sync.WaitGroup
	ch := make(chan item)
	for w := 0; w < 32; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for it := range ch {
				p.mu.RLock()
				s := p.r.Lookup(hashing.String(it.key))
				p.mu.RUnlock()
				_ = p.cacheSet(s, it.key, proto.Zero[:it.size])
			}
		}()
	}
	for _, it := range items {
		ch <- it
	}
	close(ch)
	wg.Wait()
	return nil
}

func (p *proxy) handleAdmin(conn net.Conn) {
	pc := proto.NewConn(conn)
	defer pc.Close()
	for {
		line, err := pc.ReadLine()
		if err != nil {
			return
		}
		f := strings.Fields(line)
		resp := "O"
		switch {
		case len(f) == 0:
			resp = "E empty"
		case f[0] == "CONFIG" && len(f) == 3:
			minVer, _ := strconv.Atoi(f[2])
			if err := p.configure(f[1], minVer); err != nil {
				resp = "E " + err.Error()
			} else {
				p.resetStats()
			}
		case f[0] == "STATS":
			resp = p.stats()
		case f[0] == "RESETSTATS":
			p.resetStats()
		case f[0] == "WARM" && len(f) == 2:
			n, _ := strconv.Atoi(f[1])
			if err := p.warm(pc, n); err != nil {
				return
			}
		default:
			resp = "E unknown command"
		}
		if pc.WriteLine(resp) != nil || pc.Flush() != nil {
			return
		}
	}
}

func serve(addr string, h func(net.Conn)) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal(err)
	}
	for {
		c, err := ln.Accept()
		if err != nil {
			continue
		}
		go h(c)
	}
}

func main() {
	listen := flag.String("listen", ":9000", "client listen address")
	admin := flag.String("admin", ":9001", "admin listen address")
	membership := flag.String("membership", "127.0.0.1:9100", "membership service")
	backend := flag.String("backend", "127.0.0.1:9200", "backing store")
	scheme := flag.String("scheme", "ring-v100", "initial routing scheme")
	cacheTimeout := flag.Duration("cache-timeout", 20*time.Millisecond, "cache operation timeout")
	backendTimeout := flag.Duration("backend-timeout", 10*time.Second, "backing store timeout")
	flag.Parse()

	p := &proxy{
		pools: map[int]*pool{}, view: map[int]string{}, backend: &pool{addr: *backend, maxIdle: 256},
		cacheTimeout: *cacheTimeout, backendTimeout: *backendTimeout, scheme: *scheme,
	}
	go p.subscribe(*membership)
	go func() {
		// Build an initial router once the first view arrives.
		for {
			p.mu.RLock()
			ready := p.viewVer > 0 || len(p.view) > 0
			p.mu.RUnlock()
			if ready {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		p.mu.RLock()
		empty := p.r == nil && len(p.view) > 0
		p.mu.RUnlock()
		if empty {
			if err := p.configure(*scheme, 0); err != nil {
				log.Print(err)
			}
		}
	}()
	go serve(*admin, p.handleAdmin)
	log.Printf("proxy on %s (admin %s)", *listen, *admin)
	serve(*listen, p.handleClient)
}
