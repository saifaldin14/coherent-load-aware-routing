package main

// Protocol checker: runs the router's real read and write paths (one sproxy
// instance per client, as with independent proxies) against the real cache
// storage (internal/lru, the same code as the cache server) and a versioned
// database, connected by in-memory connections. Every cache or database
// request is a scheduling point: a central scheduler lets exactly one
// request execute at a time and chooses which, so a run is one interleaving.
// Evictions (or restarts) can be injected at any scheduling point.
//
// The checker enumerates interleavings exhaustively (stateless depth-first
// search with replay) or samples them at random, and checks FreshRead: a
// read never returns a version older than one acknowledged before the read
// started. Mutations of two bugs found during development must be caught.

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"chash/internal/hashing"
	"chash/internal/lru"
	"chash/internal/proto"
	"chash/internal/sketch"
	"chash/router"
)

// ------------------------------------------------------------- scheduler

type pendingOp struct {
	desc string
	ch   chan struct{}
}

type sched struct {
	mu      sync.Mutex
	cond    *sync.Cond
	running int
	pending []*pendingOp
	// choice control
	prefix []int
	picks  []int
	nopts  []int
	rng    *rand.Rand // non-nil: random choices beyond the prefix
	// environment
	evictLeft int
	evict     func(i int) string
	nEvict    int
	trace     []string
}

func newSched() *sched {
	s := &sched{}
	s.cond = sync.NewCond(&s.mu)
	return s
}

// yield blocks the calling client until the scheduler lets its request run.
func (s *sched) yield(desc string) {
	op := &pendingOp{desc: desc, ch: make(chan struct{})}
	s.mu.Lock()
	s.pending = append(s.pending, op)
	s.running--
	s.cond.Broadcast()
	s.mu.Unlock()
	<-op.ch
}

func (s *sched) spawn(f func()) {
	s.mu.Lock()
	s.running++
	s.mu.Unlock()
	go func() {
		f()
		s.mu.Lock()
		s.running--
		s.cond.Broadcast()
		s.mu.Unlock()
	}()
}

func (s *sched) choose(n int) int {
	k := 0
	if i := len(s.picks); i < len(s.prefix) {
		k = s.prefix[i]
	} else if s.rng != nil {
		k = s.rng.Intn(n)
	}
	s.picks = append(s.picks, k)
	s.nopts = append(s.nopts, n)
	return k
}

// run lets the clients proceed until all have finished.
func (s *sched) run() {
	for {
		s.mu.Lock()
		for s.running > 0 {
			s.cond.Wait()
		}
		if len(s.pending) == 0 {
			s.mu.Unlock()
			return
		}
		sort.Slice(s.pending, func(i, j int) bool { return s.pending[i].desc < s.pending[j].desc })
		n := len(s.pending)
		if s.evictLeft > 0 {
			n += s.nEvict
		}
		k := s.choose(n)
		if k >= len(s.pending) {
			s.evictLeft--
			s.trace = append(s.trace, s.evict(k-len(s.pending)))
			s.mu.Unlock()
			continue
		}
		op := s.pending[k]
		s.pending = append(s.pending[:k], s.pending[k+1:]...)
		s.running++
		s.trace = append(s.trace, op.desc)
		s.mu.Unlock()
		close(op.ch)
	}
}

// ------------------------------------------------------------- endpoints

// memConn is an in-memory connection: a complete request is executed (after
// the scheduler admits it) and its reply buffered for reading.
type memConn struct {
	name   string // "<client> -> <endpoint>"
	sch    *sched
	exec   func(req []byte) (reply []byte, used int, desc string, ok bool)
	in     bytes.Buffer
	out    bytes.Buffer
	closed bool
}

func (c *memConn) Write(b []byte) (int, error) {
	c.in.Write(b)
	for {
		rep, used, desc, ok := c.exec(c.in.Bytes())
		if !ok {
			break
		}
		_ = rep
		c.sch.yield(c.name + " " + desc)
		rep, used, _, _ = c.exec(c.in.Bytes()) // execute when admitted
		c.out.Write(rep)
		c.in.Next(used)
	}
	return len(b), nil
}

func (c *memConn) Read(b []byte) (int, error) {
	if c.out.Len() == 0 {
		return 0, errors.New("memconn: read with no reply")
	}
	return c.out.Read(b)
}
func (c *memConn) Close() error                     { c.closed = true; return nil }
func (c *memConn) LocalAddr() net.Addr              { return nil }
func (c *memConn) RemoteAddr() net.Addr             { return nil }
func (c *memConn) SetDeadline(time.Time) error      { return nil }
func (c *memConn) SetReadDeadline(time.Time) error  { return nil }
func (c *memConn) SetWriteDeadline(time.Time) error { return nil }

// cacheExec parses one meta request; with dry=false it executes it.
func cacheExec(c *lru.LRU) func(req []byte) ([]byte, int, string, bool) {
	var phase bool // the first call for a request only parses (dry run)
	return func(req []byte) ([]byte, int, string, bool) {
		i := bytes.Index(req, []byte("\r\n"))
		if i < 0 {
			return nil, 0, "", false
		}
		f := strings.Fields(string(req[:i]))
		used := i + 2
		var payload []byte
		if len(f) >= 3 && f[0] == "ms" {
			n, _ := strconv.Atoi(f[2])
			if len(req) < used+n+2 {
				return nil, 0, "", false
			}
			payload = req[used : used+n]
			used += n + 2
		}
		desc := strings.Join(f[:min(2, len(f))], " ")
		if len(f) >= 3 && f[0] == "ms" {
			desc += " " + strings.Join(f[3:], " ")
			if len(payload) >= 8 {
				desc += fmt.Sprintf(" v%d", binary.LittleEndian.Uint64(payload))
			}
		}
		phase = !phase
		if phase {
			return nil, used, desc, true // parse only
		}
		var out bytes.Buffer
		c.Meta(f, payload, &out, nil)
		return out.Bytes(), used, desc, true
	}
}

// versionDB keeps the highest version written per key.
type versionDB struct {
	mu  sync.Mutex
	ver map[string]uint64
	// assign: the store numbers writes itself in commit order and replies
	// "O <ver>" (database-assigned versions).
	assign bool
}

func (d *versionDB) exec() func(req []byte) ([]byte, int, string, bool) {
	var phase bool
	return func(req []byte) ([]byte, int, string, bool) {
		i := bytes.IndexByte(req, '\n')
		if i < 0 {
			return nil, 0, "", false
		}
		f := strings.Fields(string(req[:i]))
		used := i + 1
		var payload []byte
		if f[0] == "S" {
			n, _ := strconv.Atoi(f[2])
			if len(req) < used+n {
				return nil, 0, "", false
			}
			payload = req[used : used+n]
			used += n
		}
		desc := "db " + f[0]
		if payload != nil {
			desc += fmt.Sprintf(" v%d", binary.LittleEndian.Uint64(payload))
		}
		phase = !phase
		if phase {
			return nil, used, desc, true
		}
		d.mu.Lock()
		defer d.mu.Unlock()
		if f[0] == "S" {
			if d.assign {
				d.ver[f[1]]++
				return []byte(fmt.Sprintf("O %d\n", d.ver[f[1]])), used, desc, true
			}
			if v := binary.LittleEndian.Uint64(payload); v > d.ver[f[1]] {
				d.ver[f[1]] = v
			}
			return []byte("O\n"), used, desc, true
		}
		n, _ := strconv.Atoi(f[2])
		val := make([]byte, n)
		binary.LittleEndian.PutUint64(val, d.ver[f[1]])
		return append([]byte("V "+strconv.Itoa(n)+"\n"), val...), used, desc, true
	}
}

// ------------------------------------------------------------- scenarios

type treat int

const (
	trD treat = iota
	trU
	trR2
	trLB      // load-aware routing (D-Choices, d=2), coherent: writes invalidate both candidates
	trLBNaive // load-aware routing as deployed: writes invalidate only the primary
	trUA      // update-all: writes update the home copy without a plan entry
	trA       // allocate: writes install the value in the home server
)

type scenario struct {
	name     string
	servers  int
	readers  int // reader i reads replica i % copies
	writers  int // writer j writes version j+1
	treat    []treat
	ackEarly bool // mutation: acknowledge right after the database commit
	evicts   int
	warm     bool // every server starts with a copy of version 0
	assign   bool // the database assigns versions in commit order
}

type outcome struct {
	stale bool
	msg   string
	trace []string
}

func runOnce(sc scenario, sch *sched) outcome {
	const key = "k"
	h := hashing.String(key)
	caches := make([]*lru.LRU, sc.servers)
	ids := make([]int, sc.servers)
	view := map[int]string{}
	for i := range caches {
		caches[i] = lru.New(1 << 20)
		ids[i] = i
		view[i] = "s" + strconv.Itoa(i)
	}
	db := &versionDB{ver: map[string]uint64{}, assign: sc.assign}
	if sc.warm {
		for _, c := range caches {
			c.MetaSet(key, make([]byte, 16), 0, 0)
		}
	}
	sch.nEvict = sc.servers
	sch.evictLeft = sc.evicts
	sch.evict = func(i int) string {
		caches[i].MetaDelete(key)
		return "evict s" + strconv.Itoa(i)
	}
	r, _ := router.New("memento", ids, router.Options{})
	home := r.Lookup(h)
	cands := []int{home}
	for _, s := range candidates(h, sc.servers, ids) {
		if s != home {
			cands = append(cands, s)
		}
	}
	var ack atomic.Uint64
	newProxy := func(client string, t treat, weights []float64) *sproxy {
		p := &sproxy{
			pools: map[int]*pool{}, view: view, cacheTimeout: time.Second, backendTimeout: time.Second,
			leaseTTL: 10, replicaTTL: 0, zWait: time.Millisecond, syncFill: true,
			cms: sketch.NewCounter(64), topk: sketch.NewTopK(4), spread: newSpreadMap(),
		}
		p.flights = &flightGroup{m: map[uint64]*flight{}, coalesced: &p.c.coalesced}
		p.dialer = func(addr string) (*proto.Conn, error) {
			if addr == "db" {
				return proto.NewConn(&memConn{name: client + " -> db", sch: sch, exec: db.exec()}), nil
			}
			i, _ := strconv.Atoi(strings.TrimPrefix(addr, "s"))
			return proto.NewConn(&memConn{name: client + " -> " + addr, sch: sch, exec: cacheExec(caches[i])}), nil
		}
		p.backend = &pool{addr: "db", maxIdle: 4, dial: p.dialer}
		rr, _ := router.New("memento", ids, router.Options{})
		p.r, p.kind, p.scheme = rr, kindPlan, "plan"
		if t == trLB || t == trLBNaive {
			p.kind, p.scheme = kindChoices, "dchoices"
			p.coh.Store(2)
			p.naive.Store(t == trLBNaive)
		}
		p.setMembersLocked()
		p.updAll.Store(t == trUA)
		p.alloc.Store(t == trA)
		pl := &Plan{Hot: map[string]*hotKey{}}
		hs := strconv.FormatUint(h, 10)
		switch t {
		case trU:
			pl.Upd = []string{hs}
		case trR2:
			pl.Upd = []string{hs}
			pl.Hot[hs] = &hotKey{S: cands[:2], W: weights}
		}
		if err := pl.compile(); err != nil {
			panic(err)
		}
		p.plan.Store(pl)
		return p
	}
	var mu sync.Mutex
	var res outcome
	acked := make([]uint64, sc.writers)
	for j := 0; j < sc.writers; j++ {
		j := j
		p := newProxy(fmt.Sprintf("w%d", j+1), sc.treat[j%len(sc.treat)], []float64{1, 1})
		ver := uint64(j + 1)
		acked[j] = ver
		commit := func() {
			ver := atomic.LoadUint64(&acked[j])
			for {
				o := ack.Load()
				if o >= ver || ack.CompareAndSwap(o, ver) {
					return
				}
			}
		}
		if sc.ackEarly {
			p.onCommit = commit
		}
		sch.spawn(func() {
			val := make([]byte, 16)
			binary.LittleEndian.PutUint64(val, ver)
			if err := p.write(key, "S "+key+" 16\n", val); err != nil {
				panic(err)
			}
			atomic.StoreUint64(&acked[j], binary.LittleEndian.Uint64(val)) // the store's version, if it assigns
			commit()
		})
	}
	for i := 0; i < sc.readers; i++ {
		i := i
		w := []float64{1, 0}
		if i%2 == 1 {
			w = []float64{0, 1}
		}
		client := fmt.Sprintf("r%d", i+1)
		p := newProxy(client, sc.treat[0], w)
		if t := sc.treat[0]; (t == trLB || t == trLBNaive) && i%2 == 1 {
			// Odd readers see the first candidate as loaded and read the second.
			p.win[p.winIdx.Load()][candidates(h, 2, ids)[0]].Store(100)
		}
		sch.spawn(func() {
			sch.yield(client + " start")
			start := ack.Load()
			v, _, err := p.read(key, "16", rand.New(rand.NewSource(int64(i))), nil)
			if err != nil {
				panic(err)
			}
			got := binary.LittleEndian.Uint64(v)
			if got < start {
				mu.Lock()
				res.stale = true
				res.msg = fmt.Sprintf("%s read v%d after v%d was acknowledged", client, got, start)
				mu.Unlock()
			}
		})
	}
	sch.run()
	res.trace = sch.trace
	return res
}

// explore runs the scenario exhaustively (budget <= 0: until done) or until
// budget runs, returning the number of interleavings and the first
// violation.
func explore(sc scenario, budget int) (int, *outcome) {
	var prefix []int
	runs := 0
	for {
		sch := newSched()
		sch.prefix = prefix
		o := runOnce(sc, sch)
		runs++
		if o.stale {
			return runs, &o
		}
		// next prefix: increment the last choice that has untried options
		i := len(sch.picks) - 1
		for i >= 0 && sch.picks[i]+1 >= sch.nopts[i] {
			i--
		}
		if i < 0 || (budget > 0 && runs >= budget) {
			return runs, nil
		}
		prefix = append(append([]int(nil), sch.picks[:i]...), sch.picks[i]+1)
	}
}

func sample(sc scenario, runs int, seed int64) (int, *outcome) {
	for n := 0; n < runs; n++ {
		sch := newSched()
		sch.rng = rand.New(rand.NewSource(seed + int64(n)))
		if o := runOnce(sc, sch); o.stale {
			return n + 1, &o
		}
	}
	return runs, nil
}

// TestProtocolChecker checks every scenario exhaustively where feasible
// (CHECK_FULL=1 adds the 2-replica enumeration, ~1M interleavings) and with
// random interleavings (3,000 per scenario; 200,000 with CHECK_FULL).
// Within one write, copies are handled in order (the checker runs each
// client in one goroutine); other clients interleave between every step. Correct protocol variants must show no violation;
// the two mutations must.
func TestProtocolChecker(t *testing.T) {
	full := os.Getenv("CHECK_FULL") != ""
	nrand := 3000
	if full {
		nrand = 200000
	}
	cases := []struct {
		sc         scenario
		wantBug    bool
		mutation   bool // testBugPlaceholder
		lateToken  bool // testBugLateToken
		clientVers bool // testBugClientVersions
		exhaustive bool // small enough to enumerate in the default run
		fullEnum   bool // enumerate only with CHECK_FULL (too slow by default)
	}{
		{sc: scenario{name: "D, 2 readers, 1 writer, 1 eviction", servers: 1, readers: 2, writers: 1, treat: []treat{trD}, evicts: 1}, exhaustive: true},
		{sc: scenario{name: "U, 2 readers, 1 writer, 1 eviction", servers: 1, readers: 2, writers: 1, treat: []treat{trU}, evicts: 1}, exhaustive: true},
		{sc: scenario{name: "U, 1 reader, 2 writers, 1 eviction", servers: 1, readers: 1, writers: 2, treat: []treat{trU}, evicts: 1}, exhaustive: true},
		{sc: scenario{name: "D, 2 readers, 2 writers, 1 eviction", servers: 1, readers: 2, writers: 2, treat: []treat{trD}, evicts: 1}},
		{sc: scenario{name: "U, 2 readers, 2 writers, 1 eviction", servers: 1, readers: 2, writers: 2, treat: []treat{trU}, evicts: 1}},
		{sc: scenario{name: "mixed U/D writers, 2 readers, 1 eviction", servers: 1, readers: 2, writers: 2, treat: []treat{trU, trD}, evicts: 1}},
		{sc: scenario{name: "update-all, 2 readers, 1 writer, 1 eviction", servers: 1, readers: 2, writers: 1, treat: []treat{trUA}, evicts: 1}, exhaustive: true},
		{sc: scenario{name: "update-all, 1 reader, 2 writers, 1 eviction", servers: 1, readers: 1, writers: 2, treat: []treat{trUA}, evicts: 1}, exhaustive: true},
		{sc: scenario{name: "update-all, 2 readers, 2 writers, 1 eviction", servers: 1, readers: 2, writers: 2, treat: []treat{trUA}, evicts: 1}},
		{sc: scenario{name: "mixed update-all/D writers, 2 readers, 1 eviction", servers: 1, readers: 2, writers: 2, treat: []treat{trUA, trD}, evicts: 1}},
		{sc: scenario{name: "allocate, 1 reader, 1 writer, 1 eviction", servers: 1, readers: 1, writers: 1, treat: []treat{trA}, evicts: 1, assign: true}, exhaustive: true},
		{sc: scenario{name: "allocate, 2 readers, 1 writer, 1 eviction", servers: 1, readers: 2, writers: 1, treat: []treat{trA}, evicts: 1, assign: true}, fullEnum: true},
		{sc: scenario{name: "allocate, 1 reader, 2 writers, 1 eviction", servers: 1, readers: 1, writers: 2, treat: []treat{trA}, evicts: 1, assign: true}, fullEnum: true},
		{sc: scenario{name: "allocate, 2 readers, 2 writers, 1 eviction, warm", servers: 1, readers: 2, writers: 2, treat: []treat{trA}, evicts: 1, assign: true, warm: true}},
		{sc: scenario{name: "allocate, 2 readers, 3 writers, 1 eviction", servers: 1, readers: 2, writers: 3, treat: []treat{trA}, evicts: 1, assign: true}},
		{sc: scenario{name: "mixed allocate/D/update-all writers, 2 readers, 1 eviction", servers: 1, readers: 2, writers: 3, treat: []treat{trA, trD, trUA}, evicts: 1, assign: true}},
		{sc: scenario{name: "allocate with client versions falls back to update, 1 reader, 2 writers", servers: 1, readers: 1, writers: 2, treat: []treat{trA}, evicts: 1}},
		{sc: scenario{name: "mutation: allocate takes its token after the commit", servers: 1, readers: 1, writers: 2, treat: []treat{trA}, evicts: 1, assign: true}, wantBug: true, lateToken: true},
		{sc: scenario{name: "mutation: allocate with client-assigned versions", servers: 1, readers: 1, writers: 2, treat: []treat{trA}, evicts: 1}, wantBug: true, clientVers: true},
		{sc: scenario{name: "R2, 2 readers (one per replica), 1 writer, 1 eviction", servers: 2, readers: 2, writers: 1, treat: []treat{trR2}, evicts: 1}, fullEnum: true},
		{sc: scenario{name: "R2, 2 readers, 2 writers, 1 eviction", servers: 2, readers: 2, writers: 2, treat: []treat{trR2}, evicts: 1}},
		{sc: scenario{name: "coherent load-aware routing (d=2), 2 readers (one per candidate), 1 writer, 1 eviction", servers: 2, readers: 2, writers: 1, treat: []treat{trLB}, evicts: 1, warm: true}, fullEnum: true},
		{sc: scenario{name: "coherent load-aware routing (d=2), 2 readers, 2 writers, 1 eviction", servers: 2, readers: 2, writers: 2, treat: []treat{trLB}, evicts: 1, warm: true}},
		{sc: scenario{name: "primary-only invalidation: load-aware routing invalidating only the primary", servers: 2, readers: 2, writers: 1, treat: []treat{trLBNaive}, warm: true}, wantBug: true, exhaustive: true},
		{sc: scenario{name: "mutation: update overwrites placeholder", servers: 1, readers: 2, writers: 2, treat: []treat{trU}}, wantBug: true, mutation: true},
		{sc: scenario{name: "mutation: update-all overwrites placeholder", servers: 1, readers: 2, writers: 2, treat: []treat{trUA}}, wantBug: true, mutation: true},
		{sc: scenario{name: "mutation: acknowledge before invalidation", servers: 1, readers: 2, writers: 1, treat: []treat{trD}, ackEarly: true}, wantBug: true, exhaustive: true},
	}
	for _, c := range cases {
		testBugPlaceholder, testBugLateToken, testBugClientVersions = c.mutation, c.lateToken, c.clientVers
		var runs, rruns int
		var o *outcome
		enum := c.exhaustive || (full && c.fullEnum)
		if enum {
			runs, o = explore(c.sc, 0)
		}
		if o == nil {
			rruns, o = sample(c.sc, nrand, 1)
		}
		testBugPlaceholder, testBugLateToken, testBugClientVersions = false, false, false
		how := fmt.Sprintf("%d exhaustive + %d random interleavings", runs, rruns)
		if enum {
			how = fmt.Sprintf("all %d interleavings (+%d random)", runs, rruns)
		}
		switch {
		case c.wantBug && o == nil:
			t.Errorf("%s: no violation in %s", c.sc.name, how)
		case !c.wantBug && o != nil:
			t.Errorf("%s: %s after %s\n  %s", c.sc.name, o.msg, how, strings.Join(o.trace, "\n  "))
		case c.wantBug:
			t.Logf("%s: violation after %s: %s\n  %s", c.sc.name, how, o.msg, strings.Join(o.trace, "\n  "))
		default:
			t.Logf("%s: no violation in %s", c.sc.name, how)
		}
	}
}
