// Command sproxy is the selective cache router (paper prototype). It is a
// look-aside routing proxy in front of memcached-protocol cache servers and a
// backing database:
//
//   - reads: meta-get with a vivify lease; the lease winner reads the database
//     and fills with a CAS-guarded set; others read the database unfilled;
//   - writes: database write, then delete on every server that may hold a
//     copy of the key (home, replicas, recently retired replicas, or the
//     servers a load-bounded scheme spread the key to);
//   - placement: any router scheme (whole-key or load-bounded), or a plan
//     pushed by the controller (scheme "plan"): hot keys get replicas on
//     fixed rendezvous candidates and reads are split by the plan's weights;
//   - shedding: reads of keys whose merged-sketch estimate is below the
//     server's threshold bypass the cache (database read, no fill);
//   - failures: a failed cache operation on a replicated key is retried on
//     another replica; other keys go to a gutter pool if configured;
//   - D-Choices / PKG baselines (schemes "dchoices", "pkg").
//
// Every request updates a local count-min sketch and top-K list that the
// controller collects (SKETCH) and merges.
package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"math"
	"math/rand"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"chash/internal/hashing"
	"chash/internal/mc"
	"chash/internal/proto"
	"chash/internal/shadow"
	"chash/internal/sketch"
	"chash/router"
)

const maxServers = 256

var cacheIdle = flag.Int("cache-idle", 64, "idle connections kept per cache server; a proxy opens and closes connections beyond this")

type pool struct {
	addr    string
	maxIdle int
	dial    func(addr string) (*proto.Conn, error) // nil = TCP (tests use in-memory connections)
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
	if p.dial != nil {
		return p.dial(p.addr)
	}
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

// hotKey is one replicated key of the plan: its servers (home first) and the
// read weights over them.
type hotKey struct {
	S   []int     `json:"s"`
	W   []float64 `json:"w"`
	cum []float64
}

// Plan is what the controller (or the offline oracle) pushes.
type Plan struct {
	Ver     int                `json:"ver"`
	Hot     map[string]*hotKey `json:"hot"`     // key digest (decimal) -> replicas
	Retired map[string][]int   `json:"retired"` // servers that may still hold copies
	Theta   map[string]float32 `json:"theta"`   // server id -> shedding threshold (sketch units)
	Upd     []string           `json:"upd"`     // hot keys whose writes update copies in place
	Byp     []string           `json:"byp"`     // write-dominated keys that are not cached
	NoFill  []int              `json:"nofill"`  // overloaded servers: reads do not fill on a miss
	Adm     map[string]float32 `json:"adm"`     // server id -> admission threshold (sketch units)
	All     bool               `json:"all"`     // writers maintain every server (controller just started or reset)

	hot     map[uint64]*hotKey
	retired map[uint64][]int
	theta   [maxServers]float32
	upd     map[uint64]bool
	byp     map[uint64]bool
	nofill  [maxServers]bool
	adm     [maxServers]float32
}

func (pl *Plan) compile() error {
	pl.hot = make(map[uint64]*hotKey, len(pl.Hot))
	for k, v := range pl.Hot {
		h, err := strconv.ParseUint(k, 10, 64)
		if err != nil || len(v.S) == 0 || len(v.S) != len(v.W) {
			return fmt.Errorf("bad hot entry %q", k)
		}
		v.cum = make([]float64, len(v.W))
		t := 0.0
		for i, w := range v.W {
			t += w
			v.cum[i] = t
		}
		for i := range v.cum {
			v.cum[i] /= t
		}
		pl.hot[h] = v
	}
	pl.retired = make(map[uint64][]int, len(pl.Retired))
	for k, v := range pl.Retired {
		h, err := strconv.ParseUint(k, 10, 64)
		if err != nil {
			return err
		}
		pl.retired[h] = v
	}
	for k, v := range pl.Theta {
		id, err := strconv.Atoi(k)
		if err != nil || id < 0 || id >= maxServers {
			return fmt.Errorf("bad theta server %q", k)
		}
		pl.theta[id] = v
	}
	set := func(xs []string) (map[uint64]bool, error) {
		m := make(map[uint64]bool, len(xs))
		for _, x := range xs {
			h, err := strconv.ParseUint(x, 10, 64)
			if err != nil {
				return nil, err
			}
			m[h] = true
		}
		return m, nil
	}
	var err error
	if pl.upd, err = set(pl.Upd); err != nil {
		return err
	}
	if pl.byp, err = set(pl.Byp); err != nil {
		return err
	}
	for k, v := range pl.Adm {
		id, err := strconv.Atoi(k)
		if err != nil || id < 0 || id >= maxServers {
			return fmt.Errorf("bad adm server %q", k)
		}
		pl.adm[id] = v
	}
	for _, id := range pl.NoFill {
		if id >= 0 && id < maxServers {
			pl.nofill[id] = true
		}
	}
	return nil
}

// spreadMap remembers the non-home servers a load-bounded scheme sent each
// key to, so writes can invalidate those copies.
type spreadMap struct {
	shards [64]struct {
		mu sync.Mutex
		m  map[uint64]spreadEntry
	}
}

type spreadEntry struct {
	servers []int
	at      int64
}

func newSpreadMap() *spreadMap {
	s := &spreadMap{}
	for i := range s.shards {
		s.shards[i].m = map[uint64]spreadEntry{}
	}
	return s
}

func (s *spreadMap) add(h uint64, srv int) {
	sh := &s.shards[h&63]
	sh.mu.Lock()
	e := sh.m[h]
	found := false
	for _, x := range e.servers {
		if x == srv {
			found = true
			break
		}
	}
	if !found {
		e.servers = append(e.servers, srv)
	}
	e.at = time.Now().Unix()
	sh.m[h] = e
	sh.mu.Unlock()
}

func (s *spreadMap) get(h uint64) []int {
	sh := &s.shards[h&63]
	sh.mu.Lock()
	defer sh.mu.Unlock()
	return append([]int(nil), sh.m[h].servers...)
}

func (s *spreadMap) prune(maxAge int64) {
	now := time.Now().Unix()
	for i := range s.shards {
		sh := &s.shards[i]
		sh.mu.Lock()
		for h, e := range sh.m {
			if now-e.at > maxAge {
				delete(sh.m, h)
			}
		}
		sh.mu.Unlock()
	}
}

func (s *spreadMap) reset() {
	for i := range s.shards {
		s.shards[i].mu.Lock()
		s.shards[i].m = map[uint64]spreadEntry{}
		s.shards[i].mu.Unlock()
	}
}

const (
	kindWhole = iota
	kindBalancer
	kindPlan
	kindChoices
	kindReplAll // EVCache-style: every key on 2 copies, writes update both
)

type counters struct {
	gets, sets, hits, misses, backendCalls, cacheErrors      atomic.Int64
	bypass, failover, gutterOps, leaseOther, fillsRejected   atomic.Int64
	invalidations, invalidationErrors, replicaReads, planned atomic.Int64
	busy, leaseGiveUp, keyBypass, updates, updateConflicts   atomic.Int64
	spreadReads                                              atomic.Int64
	admRejected, coalesced, writeFailures                    atomic.Int64
}

type sproxy struct {
	mu      sync.RWMutex
	r       router.Router
	bal     router.Balancer
	balMu   sync.Mutex
	scheme  string
	kind    int
	view    map[int]string
	viewVer int
	inView  [maxServers]bool
	members []int
	events  []string

	poolMu sync.Mutex
	pools  map[int]*pool
	gutter []*pool

	backend        *pool
	cacheTimeout   time.Duration
	backendTimeout time.Duration
	leaseTTL       int
	zWait          time.Duration
	zRetries       int
	replicaTTL     int
	gutterTTL      int

	plan atomic.Pointer[Plan]
	// planAt is when the current plan arrived (unix ns; 0 = set directly, as in
	// the checker). A plan older than planGrace is not trusted: reads go to
	// the home server and writes invalidate every member, since replicas
	// added by newer plans are unknown.
	planAt    atomic.Int64
	planMu    sync.Mutex // serialises plan installation (version check and store)
	planGrace time.Duration
	// Test hooks (protocol checker): in-memory connections, fills in the
	// reader's goroutine, and a callback after the database commit.
	dialer   func(addr string) (*proto.Conn, error)
	syncFill bool
	onCommit func()
	coalesce atomic.Bool
	naive    atomic.Bool // as-deployed load balancing: invalidate only the primary copy
	// updAll: every write updates the home copy in place, whatever the plan
	// says (a missing copy stays missing; other copies are maintained as usual).
	updAll atomic.Bool
	// alloc: every write installs its value in the home server, present or not
	// (see allocToken). Needs a store that assigns versions.
	alloc atomic.Bool
	// samp, when on, records the requests of 1/shadow.Rate of the keys for the
	// controller's shadow caches (admin command SAMPLES).
	samp    atomic.Bool
	sampMu  sync.Mutex
	sampN   int // requests since the last SAMPLES, sampled or not
	sampLog []byte
	// coh > 0: coherent load-aware routing. Reads go to one of the key's first
	// coh candidates (a set every proxy agrees on) and writes invalidate all
	// of them.
	coh     atomic.Int32
	admit   atomic.Bool
	flights *flightGroup
	rates   atomic.Pointer[sketch.Rates]
	shed    atomic.Bool
	cms     *sketch.Counter
	topk    *sketch.TopK
	spread  *spreadMap
	choices atomic.Pointer[map[uint64]int] // dchoices: head key -> d

	c counters
	// per-server operations sent (load signal for the controller), reads and hits
	ops, srvGets, srvHits, srvByp [maxServers]atomic.Int64
	win                           [2][maxServers]atomic.Int64 // dchoices/pkg local load (current/previous second)
	winIdx                        atomic.Int32
}

func (p *sproxy) poolFor(id int) *pool {
	p.poolMu.Lock()
	defer p.poolMu.Unlock()
	pl, ok := p.pools[id]
	addr := p.view[id]
	if !ok || (addr != "" && pl.addr != addr) {
		pl = &pool{addr: addr, maxIdle: max(64, *cacheIdle), dial: p.dialer}
		p.pools[id] = pl
	}
	return pl
}

// ---------------------------------------------------------------- cache I/O

func (p *sproxy) withConn(pl *pool, f func(c *proto.Conn) error) error {
	return p.withConnT(pl, p.cacheTimeout, f)
}

func (p *sproxy) withConnT(pl *pool, timeout time.Duration, f func(c *proto.Conn) error) error {
	c, err := pl.get(timeout)
	if err != nil {
		return err
	}
	_ = c.C.SetDeadline(time.Now().Add(timeout))
	if err = f(c); err != nil {
		if errors.Is(err, mc.ErrBusy) {
			p.c.busy.Add(1)
			pl.put(c)
		} else {
			c.Close()
		}
		return err
	}
	pl.put(c)
	return nil
}

func (p *sproxy) count(id int) {
	if id >= 0 && id < maxServers {
		p.ops[id].Add(1)
		p.win[p.winIdx.Load()][id].Add(1)
	}
}

func (p *sproxy) cacheGet(pl *pool, id int, key string, dst []byte) ([]byte, mc.GetResult, error) {
	return p.cacheGetL(pl, id, key, dst, p.leaseTTL)
}

func (p *sproxy) cacheGetL(pl *pool, id int, key string, dst []byte, lease int) ([]byte, mc.GetResult, error) {
	var r mc.GetResult
	p.count(id)
	err := p.withConn(pl, func(c *proto.Conn) error {
		var err error
		dst, r, err = mc.Get(c, key, lease, dst)
		return err
	})
	if id >= 0 && id < maxServers && err == nil {
		p.srvGets[id].Add(1)
		if r.Hit {
			p.srvHits[id].Add(1)
		}
	}
	return dst, r, err
}

func (p *sproxy) cacheFill(pl *pool, id int, key string, val []byte, cas uint64, ttl int) {
	p.count(id)
	err := p.withConn(pl, func(c *proto.Conn) error {
		ok, err := mc.Set(c, key, val, cas, ttl)
		if len(val) >= 8 {
			dbg(key, "fill ver=%d cas=%d ok=%v err=%v", binary.LittleEndian.Uint64(val), cas, ok, err)
		}
		if err == nil && !ok {
			p.c.fillsRejected.Add(1)
		}
		return err
	})
	if err != nil {
		p.c.cacheErrors.Add(1)
	}
}

// cacheDelete invalidates key on server id. A failed delete is retried a
// few times before the write is acknowledged and then in the background, so
// an invalidation is only lost if the server stays unreachable (and a
// crashed server restarts empty).
func (p *sproxy) cacheDelete(id int, key string) error {
	p.c.invalidations.Add(1)
	// Cache servers never reject deletes, they queue them, so a delete waits
	// up to 10 cache timeouts for its reply instead of being retried after
	// one: a busy server's queue is longer than the read timeout, and each
	// premature retry would add another queued delete.
	del := func() error {
		p.count(id)
		return p.withConnT(p.poolFor(id), 10*p.cacheTimeout, func(c *proto.Conn) error { return mc.Delete(c, key) })
	}
	err := del()
	// No background retries: the write that needed this delete is reported as
	// failed and never acknowledged, so the copy is not stale with respect to
	// any acknowledged write, and the next acknowledged write of the key
	// removes it. Retries would only queue more deletes on a server that is
	// already behind (a server still executes a delete whose client gave up).
	return err
}

// backendWrite sends a write to the backing store and returns its reply line.
func (p *sproxy) backendWrite(line string, payload []byte) (string, error) {
	p.c.backendCalls.Add(1)
	c, err := p.backend.get(time.Second)
	if err != nil {
		return "", err
	}
	_ = c.C.SetDeadline(time.Now().Add(p.backendTimeout))
	c.W.WriteString(line)
	c.W.Write(payload)
	var resp string
	if err = c.Flush(); err == nil {
		if resp, err = c.ReadLine(); err == nil {
			if len(resp) > 0 && resp[0] == 'E' {
				err = fmt.Errorf("backend: %s", resp)
			} else {
				p.backend.put(c)
				return resp, nil
			}
		}
	}
	c.Close()
	return "", err
}

func (p *sproxy) backendCall(line string, payload []byte, dst []byte) ([]byte, error) {
	p.c.backendCalls.Add(1)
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
			switch resp[0] {
			case 'V':
				var n int
				if n, err = proto.ParseLen(resp); err == nil {
					dst, err = c.ReadPayload(n, dst)
				}
			case 'E':
				err = fmt.Errorf("backend: %s", resp)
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

// ---------------------------------------------------------------- routing

// candidates returns the first d servers of h's rendezvous list over members
// (the same order as policy.Candidates, which the controller uses).
func candidates(h uint64, d int, members []int) []int {
	if d > len(members) {
		d = len(members)
	}
	type sc struct {
		s     int
		score uint64
	}
	best := make([]sc, 0, d+1)
	for _, s := range members {
		x := sc{s, hashing.Mix(h, hashing.Mix(uint64(s), 0xca11))}
		if len(best) == d && x.score <= best[d-1].score {
			continue
		}
		i := sort.Search(len(best), func(i int) bool { return best[i].score < x.score })
		best = append(best, sc{})
		copy(best[i+1:], best[i:])
		best[i] = x
		if len(best) > d {
			best = best[:d]
		}
	}
	out := make([]int, len(best))
	for i, x := range best {
		out[i] = x.s
	}
	return out
}

func (p *sproxy) localLoad(id int) int64 {
	i := p.winIdx.Load()
	return p.win[i][id].Load() + p.win[1-i][id].Load()
}

func (p *sproxy) choicesFor(h uint64) int {
	if m := p.choices.Load(); m != nil {
		if d, ok := (*m)[h]; ok {
			return d
		}
	}
	return 2
}

// route picks the server for a read and returns the plan entry if the key
// is replicated (for failover).
func (p *sproxy) route(h uint64, rng *rand.Rand) (int, *hotKey) {
	p.mu.RLock()
	kind, r, members := p.kind, p.r, p.members
	p.mu.RUnlock()
	if r == nil {
		return -1, nil
	}
	switch kind {
	case kindBalancer:
		c := int(p.coh.Load())
		bb, bounded := p.bal.(router.BoundedBalancer)
		p.balMu.Lock()
		var s int
		if c > 0 && bounded {
			s = bb.RouteBounded(h, c)
		} else {
			s = p.bal.Route(h)
		}
		p.balMu.Unlock()
		if s != r.Lookup(h) {
			p.spread.add(h, s)
			p.c.spreadReads.Add(1)
		}
		return s, nil
	case kindPlan:
		if pl := p.plan.Load(); pl != nil && !p.planStale() {
			if hk := pl.hot[h]; hk != nil {
				p.c.planned.Add(1)
				u := rng.Float64()
				for i, c := range hk.cum {
					if u <= c && p.inView[hk.S[i]] {
						if i > 0 {
							p.c.replicaReads.Add(1)
						}
						return hk.S[i], hk
					}
				}
				for _, s := range hk.S { // the chosen replica has departed
					if p.inView[s] {
						return s, hk
					}
				}
			}
		}
		return r.Lookup(h), nil
	case kindChoices:
		d := p.choicesFor(h)
		if c := int(p.coh.Load()); c > 0 && d > c {
			d = c
		}
		cs := candidates(h, d, members)
		best := cs[0]
		for _, s := range cs[1:] {
			if p.localLoad(s) < p.localLoad(best) {
				best = s
			}
		}
		if best != cs[0] {
			p.c.spreadReads.Add(1)
		}
		return best, nil
	case kindReplAll:
		cs := candidates(h, 2, members)
		s := cs[rng.Intn(len(cs))]
		if s != cs[0] {
			p.c.spreadReads.Add(1)
		}
		return s, nil
	}
	return r.Lookup(h), nil
}

// installPlan adopts pl unless it is not newer than the current plan: a
// delayed or duplicated older plan must neither replace a newer one nor
// refresh the time the proxy last heard from the controller.
func (p *sproxy) installPlan(pl *Plan) bool {
	p.planMu.Lock()
	defer p.planMu.Unlock()
	if cur := p.plan.Load(); cur != nil && pl.Ver <= cur.Ver {
		return false
	}
	p.plan.Store(pl)
	p.planAt.Store(time.Now().UnixNano())
	return true
}

// planStale reports whether the proxy has no plan it may trust: none received
// yet (for example after a restart) or one older than planGrace. Either way
// it does not know the replica sets other proxies may read from.
func (p *sproxy) planStale() bool {
	if p.planGrace <= 0 {
		return false
	}
	at := p.planAt.Load()
	return at == 0 || time.Since(time.Unix(0, at)) > p.planGrace
}

// copies lists every server that may hold key h (for invalidation).
func (p *sproxy) copies(h uint64) []int {
	p.mu.RLock()
	kind, r, members, bal := p.kind, p.r, p.members, p.bal
	p.mu.RUnlock()
	if r == nil {
		return nil
	}
	if p.naive.Load() && (kind == kindChoices || kind == kindBalancer) {
		// As deployed: the writer invalidates only the key's primary server.
		if kind == kindChoices {
			return candidates(h, 1, members)
		}
		return []int{r.Lookup(h)}
	}
	if c := int(p.coh.Load()); c > 0 {
		if bb, ok := bal.(router.BoundedBalancer); ok && kind == kindBalancer {
			return bb.Candidates(h, c)
		}
		if kind == kindChoices {
			return candidates(h, max(c, 2), members)
		}
	}
	if kind == kindChoices {
		return candidates(h, p.choicesFor(h), members)
	}
	if kind == kindReplAll {
		return candidates(h, 2, members)
	}
	out := []int{r.Lookup(h)}
	add := func(xs []int) {
		for _, x := range xs {
			dup := false
			for _, y := range out {
				if y == x {
					dup = true
					break
				}
			}
			if !dup {
				out = append(out, x)
			}
		}
	}
	switch kind {
	case kindBalancer:
		add(p.spread.get(h))
	case kindPlan:
		if p.planStale() {
			add(members)
		}
		if pl := p.plan.Load(); pl != nil && pl.All {
			add(members)
		}
		if pl := p.plan.Load(); pl != nil {
			if hk := pl.hot[h]; hk != nil {
				add(hk.S)
			}
			add(pl.retired[h])
		}
	}
	return out
}

// shouldShed reports whether a read of h at server s bypasses the cache.
func (p *sproxy) shouldShed(h uint64, s int) bool {
	if !p.shed.Load() || s < 0 || s >= maxServers {
		return false
	}
	pl := p.plan.Load()
	rt := p.rates.Load()
	if pl == nil || rt == nil || pl.theta[s] <= 0 {
		return false
	}
	return rt.Estimate(h) < pl.theta[s]
}

// ---------------------------------------------------------------- requests

func (p *sproxy) read(key string, size string, rng *rand.Rand, val []byte) ([]byte, byte, error) {
	h := hashing.String(key)
	p.cms.Add(h)
	p.topk.Offer(h, false, p.cms.Estimate(h))
	p.c.gets.Add(1)
	s, hk := p.route(h, rng)
	dbRead := func() ([]byte, byte, error) {
		p.c.misses.Add(1)
		if p.coalesce.Load() {
			v, err := p.flights.do(h, func() ([]byte, error) {
				return p.backendCall("G "+key+" "+size+"\n", nil, nil)
			})
			return append(val[:0], v...), 'M', err
		}
		v, err := p.backendCall("G "+key+" "+size+"\n", nil, val)
		return v, 'M', err
	}
	if s < 0 {
		return dbRead()
	}
	pln := p.plan.Load()
	if pln != nil && pln.byp[h] {
		p.c.keyBypass.Add(1)
		return dbRead()
	}
	if p.shouldShed(h, s) {
		p.c.bypass.Add(1)
		p.srvByp[s].Add(1)
		return dbRead()
	}
	lease := p.leaseTTL
	if pln != nil && p.shed.Load() && pln.nofill[s] {
		// Overloaded server: serve hits, but a miss neither takes a lease
		// nor fills, saving the fill operation.
		lease = 0
	}
	if lease > 0 && pln != nil && p.admit.Load() && s >= 0 && s < maxServers && pln.adm[s] > 0 {
		// Admission (TinyLFU-style): fill a miss only if the key is at least
		// as popular as an item that just survives in this server's LRU.
		if rt := p.rates.Load(); rt != nil && rt.Estimate(h)+float32(p.cms.Estimate(h)) < pln.adm[s] {
			lease = 0
			p.c.admRejected.Add(1)
		}
	}
	ttl := 0
	if hk != nil && s != hk.S[0] {
		ttl = p.replicaTTL
	}
	pl := p.poolFor(s)
	v, res, err := p.cacheGetL(pl, s, key, val, lease)
	if err != nil {
		p.c.cacheErrors.Add(1)
		// Pre-detection masking: a replicated key tries another live replica;
		// other keys use the gutter pool if there is one.
		failed := s
		pl = nil
		if hk != nil {
			for _, x := range hk.S {
				if x != failed && p.inView[x] {
					p.c.failover.Add(1)
					pl, s, ttl = p.poolFor(x), x, p.replicaTTL
					if x == hk.S[0] {
						ttl = 0
					}
					break
				}
			}
		} else if len(p.gutter) > 0 {
			p.c.gutterOps.Add(1)
			pl, s, ttl = p.gutter[hashing.Reduce(h, len(p.gutter))], -1, p.gutterTTL
		}
		if pl != nil {
			if v, res, err = p.cacheGet(pl, s, key, val); err != nil {
				p.c.cacheErrors.Add(1)
				pl = nil
			}
		}
		if pl == nil {
			return dbRead()
		}
	}
	// Another client holds the fill lease: wait briefly and retry, as with
	// Facebook's leases, instead of sending every reader to the database.
	for try := 0; res.Other && try < p.zRetries; try++ {
		p.c.leaseOther.Add(1)
		time.Sleep(p.zWait)
		var e2 error
		if v, res, e2 = p.cacheGet(pl, s, key, val); e2 != nil {
			p.c.cacheErrors.Add(1)
			return dbRead()
		}
	}
	if res.Hit {
		p.c.hits.Add(1)
		if debugKey != "" && len(v) >= 8 {
			dbg(key, "hit srv=%d ver=%d cas=%d", s, binary.LittleEndian.Uint64(v), res.CAS)
		}
		return v, 'H', nil
	}
	dbg(key, "miss srv=%d win=%v other=%v cas=%d", s, res.Win, res.Other, res.CAS)
	if res.Other {
		p.c.leaseOther.Add(1)
		p.c.leaseGiveUp.Add(1)
	}
	v, kind, err := dbRead()
	if err != nil {
		return v, 'E', err
	}
	if res.Win {
		fill := append([]byte(nil), v...)
		if p.syncFill {
			p.cacheFill(pl, s, key, fill, res.CAS, ttl)
		} else {
			go p.cacheFill(pl, s, key, fill, res.CAS, ttl)
		}
	}
	return v, kind, nil
}

func (p *sproxy) write(key string, line string, payload []byte) error {
	h := hashing.String(key)
	p.cms.Add(h)
	p.topk.Offer(h, true, p.cms.Estimate(h))
	p.c.sets.Add(1)
	allocAt, token := -1, uint64(0)
	if p.alloc.Load() && len(payload) >= 8 && !testBugLateToken {
		allocAt, token = p.allocToken(h, key)
	}
	resp, err := p.backendWrite(line, payload)
	if err != nil {
		return err
	}
	if testBugLateToken && p.alloc.Load() {
		allocAt, token = p.allocToken(h, key)
	}
	assigned := false
	// A store that orders writes itself returns the version it assigned
	// ("O <ver>"); the payload carries it from here on, so in-place updates
	// compare and install the store's version.
	if v, ok := strings.CutPrefix(resp, "O "); ok && len(payload) >= 8 {
		if ver, perr := strconv.ParseUint(strings.TrimSpace(v), 10, 64); perr == nil {
			binary.LittleEndian.PutUint64(payload, ver)
			assigned = true
		}
	}
	if !assigned && !testBugClientVersions {
		token = 0 // without commit-ordered versions installing is unsafe
	}
	if p.onCommit != nil {
		p.onCommit()
	}
	if debugKey != "" && len(payload) >= 8 {
		pl := p.plan.Load()
		dbg(key, "write committed ver=%d upd=%v", binary.LittleEndian.Uint64(payload), pl != nil && pl.upd[h])
	}
	cs := p.copies(h)
	upd := map[int]bool{}
	// Non-home replica copies keep the replica TTL when updated in place, so
	// a copy left on a server that leaves the key's replica set expires
	// before writers stop invalidating that server (retired set).
	updTTL := map[int]int{}
	if pl := p.plan.Load(); pl != nil && pl.upd[h] && len(payload) >= 8 {
		// Hot key: update its live copies in place (version-guarded); retired
		// replicas are still deleted.
		p.mu.RLock()
		if p.r != nil {
			upd[p.r.Lookup(h)] = true
		}
		p.mu.RUnlock()
		if hk := pl.hot[h]; hk != nil {
			for _, x := range hk.S {
				upd[x] = true
				if x != hk.S[0] {
					updTTL[x] = p.replicaTTL
				}
			}
		}
	}
	if (p.updAll.Load() || p.alloc.Load()) && len(payload) >= 8 {
		p.mu.RLock()
		if p.r != nil {
			upd[p.r.Lookup(h)] = true
		}
		p.mu.RUnlock()
	}
	p.mu.RLock()
	replAll := p.kind == kindReplAll
	p.mu.RUnlock()
	if replAll && len(payload) >= 8 {
		for _, s := range cs {
			upd[s] = true
		}
	}
	// failed records a copy that may still hold an older version: its server
	// stays in the view but neither the update nor the delete succeeded. Such
	// a write is reported as failed, so it is never acknowledged.
	var failed atomic.Bool
	var wg sync.WaitGroup
	for _, s := range cs {
		wg.Add(1)
		do := func(f func()) { go f() }
		if p.syncFill { // protocol checker: one goroutine per client
			do = func(f func()) { f() }
		}
		do(func() {
			defer wg.Done()
			if s == allocAt && p.install(s, key, payload, token) {
				return
			}
			if upd[s] {
				if p.cacheUpdate(s, key, payload, updTTL[s]) == nil {
					return
				}
				// The update failed (for example the server rejected it as
				// busy): fall through to the ordinary invalidation, one delete
				// with bounded retries. Deletes are never rejected, so retrying
				// them in a tight loop would pile work onto a server that is
				// already overloaded; if the delete fails too, the write is
				// reported as failed below.
			}
			if p.cacheDelete(s, key) != nil {
				p.c.invalidationErrors.Add(1)
				p.mu.RLock()
				gone := s >= maxServers || !p.inView[s]
				p.mu.RUnlock()
				if !gone {
					failed.Store(true)
				}
			}
		})
	}
	wg.Wait()
	if failed.Load() {
		p.c.writeFailures.Add(1)
		return errInvalidation
	}
	return nil
}

// errInvalidation reports a committed write whose cache maintenance did not
// finish, so it must not be acknowledged (some copy may still be old).
var errInvalidation = errors.New("write committed but cache maintenance failed; not acknowledged")

var errPlaceholder = errors.New("update: lease placeholder")

// testBugPlaceholder re-introduces a fixed bug (overwriting a lease
// placeholder) so the protocol checker can show it finds it. Tests only.
var testBugPlaceholder bool

// testBugLateToken takes the allocate token after the commit, and
// testBugClientVersions installs without commit-ordered versions. Tests only.
var testBugLateToken, testBugClientVersions bool

// flightGroup merges concurrent database reads of the same key within one
// proxy. A reader never joins a read that was issued before it arrived
// (that read could predate a write acknowledged to it); instead, readers that
// arrive while a read is in flight form the next group, whose single read is
// issued when the current one returns. At most two reads per key are
// outstanding and every reader gets a value read after it arrived.
type flightGroup struct {
	mu        sync.Mutex
	m         map[uint64]*flight
	coalesced *atomic.Int64
}

type flight struct {
	done chan struct{}
	val  []byte
	err  error
	next *flight
	fn   func() ([]byte, error)
}

func (g *flightGroup) do(h uint64, fn func() ([]byte, error)) ([]byte, error) {
	g.mu.Lock()
	f := g.m[h]
	if f == nil {
		f = &flight{done: make(chan struct{}), fn: fn}
		g.m[h] = f
		g.mu.Unlock()
		g.run(h, f)
		return f.val, f.err
	}
	if f.next == nil {
		f.next = &flight{done: make(chan struct{}), fn: fn}
	}
	nx := f.next
	g.mu.Unlock()
	g.coalesced.Add(1)
	<-nx.done
	return nx.val, nx.err
}

// run performs f's read, publishes it, and starts the next group (if any).
func (g *flightGroup) run(h uint64, f *flight) {
	f.val, f.err = f.fn()
	g.mu.Lock()
	nx := f.next
	if nx != nil {
		g.m[h] = nx
	} else {
		delete(g.m, h)
	}
	g.mu.Unlock()
	close(f.done)
	if nx != nil {
		go g.run(h, nx)
	}
}

var debugKey = os.Getenv("SPROXY_DEBUG_KEY")

var traceMu sync.Mutex
var traceBuf []string

// dbg records an event for the traced key in memory (dumped by TRACE), so
// tracing barely changes timing.
func dbg(key, format string, args ...any) {
	if debugKey != "" && key == debugKey {
		ev := strconv.FormatInt(time.Now().UnixMicro(), 10) + " " + fmt.Sprintf(format, args...)
		traceMu.Lock()
		if len(traceBuf) < 200000 {
			traceBuf = append(traceBuf, ev)
		}
		traceMu.Unlock()
	}
}

// sample records one request for the shadow caches: arrival time (us), hash,
// item bytes and whether it is a write.
func (p *sproxy) sample(key string, size int, write bool) {
	h := hashing.String(key)
	hit := shadow.Sampled(h, shadow.Rate)
	p.sampMu.Lock()
	defer p.sampMu.Unlock()
	p.sampN++
	if !hit || len(p.sampLog) > 1<<22 {
		return
	}
	w := uint64(0)
	if write {
		w = 1
	}
	p.sampLog = binary.LittleEndian.AppendUint64(p.sampLog, uint64(time.Now().UnixMicro()))
	p.sampLog = binary.LittleEndian.AppendUint64(p.sampLog, h)
	p.sampLog = binary.LittleEndian.AppendUint64(p.sampLog, uint64(len(key)+size+48)<<1|w)
}

// allocToken returns the key's home server and a CAS token for whatever it holds:
// the cached copy's, or that of a lease placeholder this call creates. It
// returns token 0 if another client holds the lease or the server did not answer.
//
// The token must be taken before the database commit. Any write that maintains
// this server between the token and the install changes the item, so the install
// fails. Any write that maintained it before the token committed before ours, so
// with versions assigned in commit order ours is newer. A write that commits after
// ours maintains the server itself before it is acknowledged.
func (p *sproxy) allocToken(h uint64, key string) (int, uint64) {
	p.mu.RLock()
	r := p.r
	p.mu.RUnlock()
	if r == nil {
		return -1, 0
	}
	s := r.Lookup(h)
	_, res, err := p.cacheGetL(p.poolFor(s), s, key, nil, p.leaseTTL)
	if err != nil || !(res.Hit || res.Win) {
		return s, 0
	}
	return s, res.CAS
}

// install stores a committed value if the item still has the token.
func (p *sproxy) install(s int, key string, val []byte, token uint64) bool {
	if token == 0 {
		return false
	}
	var ok bool
	p.count(s)
	err := p.withConnT(p.poolFor(s), 10*p.cacheTimeout, func(c *proto.Conn) (err error) {
		ok, err = mc.Set(c, key, val, token, 0)
		return err
	})
	if err == nil && ok {
		p.c.updates.Add(1)
		return true
	}
	return false
}

// cacheUpdate writes val (whose first 8 bytes are its version) into the copy
// on server id if that copy is older, using a CAS loop: read the copy and its
// CAS token; if it is absent there is nothing to update; if it holds an
// older version, store val conditionally on the token; if it is a lease
// placeholder, fail so the caller deletes it. A concurrent writer or fill changes the token and forces a retry,
// so a copy's version never moves backwards and a fill that raced with this
// write is rejected. It returns an error (caller falls back to delete) after
// repeated conflicts or on any failure.
func (p *sproxy) cacheUpdate(id int, key string, val []byte, ttl int) error {
	ver := binary.LittleEndian.Uint64(val)
	pl := p.poolFor(id)
	var buf []byte
	for attempt := 0; attempt < 3; attempt++ {
		var res mc.GetResult
		var err error
		p.count(id)
		err = p.withConnT(pl, 10*p.cacheTimeout, func(c *proto.Conn) error {
			buf, res, err = mc.Get(c, key, 0, buf)
			return err
		})
		if err != nil {
			return err
		}
		if !res.Hit && !res.Win && !res.Other && res.CAS == 0 {
			p.c.updates.Add(1)
			return nil // no copy
		}
		dbg(key, "upd ver=%d attempt=%d mg hit=%v other=%v cas=%d cached=%d", ver, attempt, res.Hit, res.Other, res.CAS, func() uint64 {
			if len(buf) >= 8 {
				return binary.LittleEndian.Uint64(buf)
			}
			return 0
		}())
		if testBugPlaceholder && !res.Hit && res.CAS != 0 {
			buf = make([]byte, 8) // mutation: treat a placeholder as version 0
			res.Hit = true
		}
		if !res.Hit || len(buf) < 8 {
			// A lease placeholder carries no version: a newer write may have
			// committed while no copy existed, so writing ours could install
			// an old value. Delete it instead (the pending fill then fails).
			return errPlaceholder
		}
		if binary.LittleEndian.Uint64(buf) >= ver {
			p.c.updates.Add(1)
			return nil // the copy is already as new
		}
		var ok bool
		p.count(id)
		err = p.withConnT(pl, 10*p.cacheTimeout, func(c *proto.Conn) error {
			ok, err = mc.Set(c, key, val, res.CAS, ttl)
			return err
		})
		if err != nil {
			return err
		}
		dbg(key, "upd ver=%d ms cas=%d ok=%v", ver, res.CAS, ok)
		if ok {
			p.c.updates.Add(1)
			return nil
		}
		p.c.updateConflicts.Add(1)
	}
	return errors.New("update: repeated conflicts")
}

func (p *sproxy) handleClient(conn net.Conn) {
	pc := proto.NewConn(conn)
	defer pc.Close()
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	var val, buf []byte
	for {
		line, err := pc.ReadLine()
		if err != nil {
			return
		}
		f := strings.Fields(line)
		switch {
		case len(f) == 3 && f[0] == "G":
			if p.samp.Load() {
				n, _ := strconv.Atoi(f[2])
				p.sample(f[1], n, false)
			}
			var kind byte
			val, kind, err = p.read(f[1], f[2], rng, val)
			if err != nil {
				err = pc.WriteLine("E " + err.Error())
				break
			}
			err = pc.WriteValue(kind, val, len(val))
		case len(f) == 3 && f[0] == "S":
			n, _ := strconv.Atoi(f[2])
			if buf, err = pc.ReadPayload(n, buf); err != nil {
				return
			}
			if p.samp.Load() {
				p.sample(f[1], n, true)
			}
			var before uint64
			if len(buf) >= 8 {
				before = binary.LittleEndian.Uint64(buf)
			}
			if werr := p.write(f[1], line+"\n", buf); werr != nil {
				err = pc.WriteLine("E " + werr.Error())
				break
			}
			if len(buf) >= 8 && binary.LittleEndian.Uint64(buf) != before {
				// The store assigned the version: tell the client which one.
				err = pc.WriteLine("O " + strconv.FormatUint(binary.LittleEndian.Uint64(buf), 10))
			} else {
				err = pc.WriteLine("O")
			}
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

// ---------------------------------------------------------------- membership

func (p *sproxy) applyView(line string) {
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
	p.setMembersLocked()
	p.viewVer = ver
	p.events = append(p.events, fmt.Sprintf("%d %d +%v -%v", time.Now().UnixMilli(), ver, added, removed))
	p.mu.Unlock()
}

func (p *sproxy) setMembersLocked() {
	members := make([]int, 0, len(p.view))
	for i := range p.inView {
		p.inView[i] = false
	}
	for id := range p.view {
		if id >= 0 && id < maxServers {
			p.inView[id] = true
			members = append(members, id)
		}
	}
	sort.Ints(members)
	p.members = members
}

func (p *sproxy) subscribe(addr string) {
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

// configure rebuilds the router once the view reaches minVer. Scheme "plan"
// uses memento homes plus the pushed plan; "dchoices"/"pkg" use rendezvous
// candidates with local-load choice.
// configure sets the routing scheme. trusted reports that every cache server
// was emptied before this call (the harness's CONFIG), so an empty plan is
// accurate; otherwise (process start) the proxy holds no plan until the
// controller's first one and falls back as planStale describes.
func (p *sproxy) configure(scheme string, minVer int, trusted bool) error {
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
	base, kind := scheme, kindWhole
	switch scheme {
	case "plan":
		base, kind = "memento", kindPlan
	case "dchoices", "pkg":
		base, kind = "memento", kindChoices
	case "evcache":
		base, kind = "memento", kindReplAll
	}
	r, err := router.New(base, ids, router.Options{})
	if err != nil {
		return err
	}
	p.r, p.scheme, p.kind = r, scheme, kind
	p.bal = nil
	if b, ok := r.(router.Balancer); ok {
		p.bal, p.kind = b, kindBalancer
	}
	p.setMembersLocked()
	p.events = nil
	// CONFIG is the experiment harness's reconfiguration, issued after every
	// cache server was emptied, so no replica exists anywhere: an empty plan
	// is accurate and trusted until the controller's first plan. A proxy
	// process that starts has no plan: other proxies may be reading replicas
	// it does not know, so it reads homes only and maintains every server
	// (planStale) until the controller's first plan arrives.
	if trusted {
		empty := &Plan{}
		_ = empty.compile()
		p.plan.Store(empty)
		p.planAt.Store(time.Now().UnixNano())
	} else {
		p.plan.Store(nil)
		p.planAt.Store(0)
	}
	p.rates.Store(nil)
	p.choices.Store(nil)
	p.spread.reset()
	p.poolMu.Lock()
	for _, pl := range p.pools {
		pl.closeAll()
	}
	p.poolMu.Unlock()
	p.backend.closeAll()
	return nil
}

// choicesLoop advances the local-load window every second and, for
// "dchoices", refreshes the head set from the local top-K: keys with share
// p >= 1/(5n) get d = min(n, max(2, ceil(2 p n))) choices; other keys keep 2.
func (p *sproxy) choicesLoop() {
	for range time.Tick(time.Second) {
		old := p.winIdx.Load()
		var reqs int64
		for i := range p.win[old] {
			reqs += p.win[old][i].Load()
		}
		nw := 1 - old
		for i := range p.win[nw] {
			p.win[nw][i].Store(0)
		}
		p.winIdx.Store(nw)
		p.mu.RLock()
		scheme, n := p.scheme, len(p.members)
		p.mu.RUnlock()
		if scheme != "dchoices" || n == 0 {
			continue
		}
		items := p.topk.Take()
		total := 0.0
		for _, it := range items {
			total += float64(it.Count)
		}
		den := math.Max(float64(reqs), total)
		if den == 0 {
			continue
		}
		m := map[uint64]int{}
		for _, it := range items {
			share := float64(it.Count) / den
			if share >= 1/(5*float64(n)) {
				m[it.H] = min(n, max(2, int(math.Ceil(2*share*float64(n)))))
			}
		}
		p.choices.Store(&m)
	}
}

// ---------------------------------------------------------------- admin

func (p *sproxy) resetStats() {
	c := &p.c
	for _, x := range []*atomic.Int64{&c.gets, &c.sets, &c.hits, &c.misses, &c.backendCalls, &c.cacheErrors,
		&c.bypass, &c.failover, &c.gutterOps, &c.leaseOther, &c.fillsRejected, &c.invalidations,
		&c.invalidationErrors, &c.replicaReads, &c.planned, &c.busy, &c.leaseGiveUp,
		&c.keyBypass, &c.updates, &c.updateConflicts, &c.admRejected, &c.coalesced, &c.spreadReads, &c.writeFailures} {
		x.Store(0)
	}
}

func (p *sproxy) stats() string {
	c := &p.c
	p.mu.RLock()
	m := map[string]any{
		"scheme": p.scheme, "view_version": p.viewVer, "view_events": p.events,
		"gets": c.gets.Load(), "sets": c.sets.Load(), "hits": c.hits.Load(), "misses": c.misses.Load(),
		"backend_calls": c.backendCalls.Load(), "cache_errors": c.cacheErrors.Load(), "bypass": c.bypass.Load(),
		"failover": c.failover.Load(), "gutter_ops": c.gutterOps.Load(), "lease_other": c.leaseOther.Load(),
		"fills_rejected": c.fillsRejected.Load(), "invalidations": c.invalidations.Load(),
		"invalidation_errors": c.invalidationErrors.Load(), "replica_reads": c.replicaReads.Load(),
		"planned_reads": c.planned.Load(), "busy": c.busy.Load(), "lease_give_up": c.leaseGiveUp.Load(),
		"key_bypass": c.keyBypass.Load(), "updates": c.updates.Load(), "update_conflicts": c.updateConflicts.Load(),
		"adm_rejected": c.admRejected.Load(), "coalesced": c.coalesced.Load(), "spread_reads": c.spreadReads.Load(), "write_failures": c.writeFailures.Load(), "members": p.members,
	}
	p.mu.RUnlock()
	if pl := p.plan.Load(); pl != nil {
		m["plan_ver"] = pl.Ver
		m["plan_hot"] = len(pl.hot)
		extra := 0
		for _, hk := range pl.hot {
			extra += len(hk.S) - 1
		}
		m["plan_extra_replicas"] = extra
		th := 0
		for _, t := range pl.theta {
			if t > 0 {
				th++
			}
		}
		m["shedding_servers"] = th
	}
	if ch := p.choices.Load(); ch != nil {
		m["head_keys"] = len(*ch)
	}
	b, _ := json.Marshal(proto.AddResource(m))
	return "J " + string(b)
}

// sketchFrame returns the local sketch delta, top-K and per-server counters
// [ops, gets, hits, bypassed reads] since the previous call:
// u32 len + sparse CMS | u32 len + items | u32 len + JSON counters.
func (p *sproxy) sketchFrame() []byte {
	sp := p.cms.TakeSparse()
	items := sketch.EncodeItems(p.topk.Take())
	ops := map[string][4]int64{}
	for i := 0; i < maxServers; i++ {
		o, g, h, b := p.ops[i].Swap(0), p.srvGets[i].Swap(0), p.srvHits[i].Swap(0), p.srvByp[i].Swap(0)
		if o != 0 || g != 0 || b != 0 {
			ops[strconv.Itoa(i)] = [4]int64{o, g, h, b}
		}
	}
	js, _ := json.Marshal(ops)
	out := make([]byte, 0, 12+len(sp)+len(items)+len(js))
	for _, part := range [][]byte{sp, items, js} {
		out = binary.LittleEndian.AppendUint32(out, uint32(len(part)))
		out = append(out, part...)
	}
	return out
}

// warm stores the given keys directly in their home servers (no backend
// traffic), with a version-0 value.
func (p *sproxy) warm(pc *proto.Conn, n int) error {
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
				_ = p.withConn(p.poolFor(s), func(c *proto.Conn) error {
					_, err := mc.Set(c, it.key, proto.Zero[:it.size], 0, 0)
					return err
				})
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

func (p *sproxy) setOpt(kv string) error {
	k, v, ok := strings.Cut(kv, "=")
	if !ok {
		return fmt.Errorf("bad option %q", kv)
	}
	switch k {
	case "shed":
		p.shed.Store(v == "1")
	case "coalesce":
		p.coalesce.Store(v == "1")
	case "naive":
		p.naive.Store(v == "1")
	case "updall":
		p.updAll.Store(v == "1")
	case "alloc":
		p.alloc.Store(v == "1")
	case "sample":
		p.sampMu.Lock()
		p.sampN, p.sampLog = 0, nil
		p.sampMu.Unlock()
		p.samp.Store(v == "1")
	case "coh":
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return fmt.Errorf("bad coh %q", v)
		}
		p.coh.Store(int32(n))
	case "adm":
		p.admit.Store(v == "1")
	case "lease":
		p.leaseTTL, _ = strconv.Atoi(v)
	case "zwait":
		d, err := time.ParseDuration(v)
		if err != nil {
			return err
		}
		p.zWait = d
	case "zretries":
		p.zRetries, _ = strconv.Atoi(v)
	case "plan_grace":
		d, err := time.ParseDuration(v)
		if err != nil {
			return err
		}
		p.planGrace = d
	case "replica_ttl":
		p.replicaTTL, _ = strconv.Atoi(v)
	case "gutter_ttl":
		p.gutterTTL, _ = strconv.Atoi(v)
	case "cache_timeout":
		d, err := time.ParseDuration(v)
		if err != nil {
			return err
		}
		p.cacheTimeout = d
	case "gutter":
		for _, g := range p.gutter {
			g.closeAll()
		}
		p.gutter = nil
		if v != "" && v != "none" {
			for _, a := range strings.Split(v, ",") {
				p.gutter = append(p.gutter, &pool{addr: a, maxIdle: 64})
			}
		}
	default:
		return fmt.Errorf("unknown option %q", k)
	}
	return nil
}

func (p *sproxy) handleAdmin(conn net.Conn) {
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
			if err := p.configure(f[1], minVer, true); err != nil {
				resp = "E " + err.Error()
			} else {
				p.resetStats()
				p.sketchFrame() // discard counts from the previous run
			}
		case f[0] == "OPT":
			for _, kv := range f[1:] {
				if err := p.setOpt(kv); err != nil {
					resp = "E " + err.Error()
				}
			}
		case f[0] == "STATS":
			resp = p.stats()
		case f[0] == "TRACE":
			traceMu.Lock()
			out := strings.Join(traceBuf, "\n")
			traceBuf = nil
			traceMu.Unlock()
			pc.W.WriteString(out + "\n")
			resp = "END"
		case f[0] == "RESETSTATS":
			p.resetStats()
		case f[0] == "SAMPLES":
			p.sampMu.Lock()
			n, log := p.sampN, p.sampLog
			p.sampN, p.sampLog = 0, nil
			p.sampMu.Unlock()
			pc.W.WriteString("B " + strconv.Itoa(len(log)) + " " + strconv.Itoa(n) + "\n")
			pc.W.Write(log)
			if pc.Flush() != nil {
				return
			}
			continue
		case f[0] == "SKETCH":
			fr := p.sketchFrame()
			pc.W.WriteString("B " + strconv.Itoa(len(fr)) + "\n")
			pc.W.Write(fr)
			if pc.Flush() != nil {
				return
			}
			continue
		case (f[0] == "PLAN" || f[0] == "RATES") && len(f) == 2:
			n, _ := strconv.Atoi(f[1])
			buf, err := pc.ReadPayload(n, nil)
			if err != nil {
				return
			}
			if f[0] == "PLAN" {
				pl := &Plan{}
				if err := json.Unmarshal(buf, pl); err != nil {
					resp = "E " + err.Error()
				} else if err := pl.compile(); err != nil {
					resp = "E " + err.Error()
				} else if !p.installPlan(pl) {
					resp = "E old plan"
				}
			} else if rt, err := sketch.DecodeRates(buf); err != nil {
				resp = "E " + err.Error()
			} else {
				p.rates.Store(rt)
			}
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
	scheme := flag.String("scheme", "memento", "initial scheme")
	cacheTimeout := flag.Duration("cache-timeout", 20*time.Millisecond, "cache operation timeout")
	backendTimeout := flag.Duration("backend-timeout", 10*time.Second, "backing store timeout")
	width := flag.Int("sketch-width", 1<<18, "count-min sketch width")
	topk := flag.Int("topk", 256, "top-K heavy hitters tracked per proxy")
	flag.Parse()

	p := &sproxy{
		pools: map[int]*pool{}, view: map[int]string{}, backend: &pool{addr: *backend, maxIdle: 512},
		cacheTimeout: *cacheTimeout, backendTimeout: *backendTimeout, scheme: *scheme,
		leaseTTL: 1, replicaTTL: 60, gutterTTL: 10, planGrace: 2 * time.Second, zWait: 2 * time.Millisecond, zRetries: 0,
		cms: sketch.NewCounter(*width), topk: sketch.NewTopK(*topk), spread: newSpreadMap(),
	}
	p.flights = &flightGroup{m: map[uint64]*flight{}, coalesced: &p.c.coalesced}
	go p.subscribe(*membership)
	go func() {
		for {
			p.mu.RLock()
			ready := len(p.view) > 0
			p.mu.RUnlock()
			if ready {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		p.mu.RLock()
		empty := p.r == nil
		p.mu.RUnlock()
		if empty {
			if err := p.configure(*scheme, 0, false); err != nil {
				log.Print(err)
			}
		}
	}()
	go p.choicesLoop()
	go func() {
		for range time.Tick(30 * time.Second) {
			p.spread.prune(120)
		}
	}()
	go serve(*admin, p.handleAdmin)
	log.Printf("sproxy on %s (admin %s)", *listen, *admin)
	serve(*listen, p.handleClient)
}
