// Command bench drives the paper's experiments on the selective-router
// testbed: one or more sproxy instances, an optional controller, cache
// servers registered with the membership service, and a backing store
// (emulated or PostgreSQL).
//
// For each configuration it resets the tier, pre-warms the caches, sets the
// controller mode, then issues open-loop Poisson requests through all proxies
// (latency is measured from each request's intended send time). Every write
// carries a new version; a read that returns a version older than one whose
// write was acknowledged before the read was sent is counted as stale.
//
// Output: <out>/<exp>_seconds.csv (one row per second) and
// <out>/<exp>_summary.csv (one row per run); finished runs are skipped when
// the command is re-run.
package main

import (
	"encoding/binary"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"chash/internal/policy"
	"chash/internal/proto"
	"chash/internal/stats"
	"chash/router"
	"chash/workload"
)

type node struct {
	id          int
	data, admin string
}

type spec struct {
	name, scheme, ctlMode string
	opts                  []string
	gutter                bool
	adapt                 bool // write action chosen by the controller
}

func parseSpec(name string) spec {
	// "+wait": a reader that finds another reader's fill lease waits 2 ms and
	// retries, up to 10 times (20 ms, the cache timeout), as with Facebook's
	// leases, instead of reading the database at once.
	if base, ok := strings.CutSuffix(name, "+wait"); ok {
		s := parseSpec(base)
		s.name = name
		for i, o := range s.opts {
			if strings.HasPrefix(o, "zretries=") || strings.HasPrefix(o, "zwait=") {
				s.opts[i] = ""
			}
		}
		s.opts = append(s.opts, "zretries=10", "zwait=2ms")
		return s
	}
	// "+updall": every write updates the home copy in place, not only writes of
	// the controller's hot keys.
	if base, rest, ok := strings.Cut(name, "+updall"); ok {
		s := parseSpec(base + rest)
		s.name = name
		for i, o := range s.opts {
			if strings.HasPrefix(o, "updall=") {
				s.opts[i] = "updall=1"
			}
		}
		return s
	}
	// "+alloc": every write installs its value, present or not (needs
	// -db-versions assign; the proxy falls back to updating otherwise).
	if base, rest, ok := strings.Cut(name, "+alloc"); ok {
		s := parseSpec(base + rest)
		s.name = name
		for i, o := range s.opts {
			if strings.HasPrefix(o, "alloc=") {
				s.opts[i] = "alloc=1"
			}
		}
		return s
	}
	// "+adapt": the controller's shadow caches choose what a write does.
	if base, rest, ok := strings.Cut(name, "+adapt"); ok {
		s := parseSpec(base + rest)
		s.name, s.adapt = name, true
		for i, o := range s.opts {
			if strings.HasPrefix(o, "sample=") {
				s.opts[i] = "sample=1"
			}
		}
		return s
	}
	s := spec{name: name, scheme: name, ctlMode: "off", opts: []string{"shed=0"}}
	switch {
	case name == "sel":
		s.scheme, s.ctlMode, s.opts = "plan", "sel", []string{"shed=1"}
	case name == "sel-noshed":
		s.scheme, s.ctlMode = "plan", "sel-noshed"
	case name == "sel-noprefix":
		s.scheme, s.ctlMode, s.opts = "plan", "sel-noprefix", []string{"shed=1"}
	case name == "sel2":
		s.scheme, s.ctlMode, s.opts = "plan", "sel2", []string{"shed=1"}
	case name == "sel2s":
		s.scheme, s.ctlMode, s.opts = "plan", "sel2s", []string{"shed=1"}
	case name == "pk":
		// No load shedding: like the single-policy baselines, pk keeps all
		// reads in the cache path (its plan already accounts for capacity).
		s.scheme, s.ctlMode = "plan", "pk"
	case name == "pk-oracle":
		s.scheme, s.ctlMode = "plan", "pkfixed"
	case strings.HasSuffix(name, "+naive"):
		s.scheme, s.opts = strings.TrimSuffix(name, "+naive"), []string{"shed=0", "naive=1"}
	case strings.Contains(name, "+coh"):
		// Coherent load-aware routing over the first c candidates (default 3).
		base, c, _ := strings.Cut(name, "+coh")
		if c == "" {
			c = "3"
		}
		s.scheme, s.opts = base, []string{"shed=0", "coh=" + c}
	case name == "sel3":
		s.scheme, s.ctlMode, s.opts = "plan", "sel3", []string{"shed=1", "coalesce=1", "adm=1"}
	case name == "memento+adm":
		s.scheme, s.ctlMode, s.opts = "memento", "admonly", []string{"shed=0", "adm=1"}
	case name == "memento+upd":
		s.scheme, s.ctlMode = "memento", "updonly"
	case name == "memento+upd+shed":
		// CH with in-place updates of the update set and CoLA's shedding, no replication.
		s.scheme, s.ctlMode, s.opts = "memento", "updshed", []string{"shed=1"}
	case name == "pegasus+upd":
		s.scheme, s.ctlMode = "plan", "pegasus-upd"
	case name == "cola":
		// CoLA: hot set replicated with in-place updates, plus overload
		// shedding (reads of cold keys on an overloaded server bypass the cache).
		s.scheme, s.ctlMode, s.opts = "plan", "cola", []string{"shed=1"}
	case name == "pegasus":
		s.scheme, s.ctlMode = "plan", "pegasus"
	case name == "oracle":
		s.scheme, s.ctlMode, s.opts = "plan", "fixed", []string{"shed=1"}
	case strings.HasSuffix(name, "+shed"):
		s.scheme, s.ctlMode, s.opts = strings.TrimSuffix(name, "+shed"), "shedonly", []string{"shed=1"}
	case strings.HasSuffix(name, "+gutter"):
		s.scheme, s.gutter = strings.TrimSuffix(name, "+gutter"), true
	}
	// coalescing, admission and naive invalidation are off unless the spec
	// turns them on
	on := strings.Join(s.opts, " ")
	if !strings.Contains(on, "updall=") {
		s.opts = append(s.opts, "updall=0")
	}
	if !strings.Contains(on, "alloc=") {
		s.opts = append(s.opts, "alloc=0")
	}
	if !strings.Contains(on, "sample=") {
		s.opts = append(s.opts, "sample=0")
	}
	if !strings.Contains(on, "naive=") {
		s.opts = append(s.opts, "naive=0")
	}
	if !strings.Contains(on, "coh=") {
		s.opts = append(s.opts, "coh=0")
	}
	if !strings.Contains(on, "coalesce=") {
		s.opts = append(s.opts, "coalesce=0")
	}
	if !strings.Contains(on, "adm=") {
		s.opts = append(s.opts, "adm=0")
	}
	if !strings.Contains(on, "zretries=") {
		s.opts = append(s.opts, "zretries=0")
	}
	return s
}

type config struct {
	exp, spec, workload, event string
	alpha, rate, read          float64
	n, proxies, rep            int
}

func (c config) key() string {
	return fmt.Sprintf("%s|%s|%s|%g|%g|%g|%d|%d|%s|%d", c.exp, c.spec, c.workload, c.alpha, c.rate, c.read, c.n, c.proxies, c.event, c.rep)
}

type env struct {
	manifest                       *manifestLog
	proxies, proxyAdmins           []string
	controller, membership         string
	backend                        string
	nodes                          []node
	byID                           map[int]node
	warm, dur, eventAt             int
	nkeys                          int
	cacheFrac                      float64
	minCache                       int64
	emptyStart                     bool
	sizes                          *workload.SizeDist
	minSize                        int
	traces                         map[string][]workload.TraceRecord
	traceMax                       int
	workers                        int
	arrivalSeed                    int64
	gutterN                        int
	outDir                         string
	maxStall                       time.Duration
	cacheSvc                       time.Duration
	opCost                         string // per-operation service-time multipliers, e.g. md_absent=0.25
	dbVersions                     string // client: the load generator numbers writes; assign: the store does, in commit order
	backendConc                    int
	backendMode                    string
	cacheTimeout                   time.Duration
	grayFactor                     int
	tau                            float64
	maxQFrac                       float64
	extraW                         *csv.Writer
	admK                           float64
	pollCaches                     bool
	overheadW                      *csv.Writer
	controllerTarget, controllerSC float64
}

func adminCall(addr, line string) string {
	var resp string
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		resp, err = proto.Admin(addr, line, 20*time.Second)
		if err == nil {
			return resp
		}
		time.Sleep(200 * time.Millisecond)
	}
	log.Fatalf("admin %s %q: %v", addr, line, err)
	return ""
}

func adminPayload(addr, cmd string, payload []byte) {
	c, err := proto.Dial(addr, 5*time.Second)
	if err != nil {
		log.Fatal(err)
	}
	defer c.Close()
	_ = c.C.SetDeadline(time.Now().Add(30 * time.Second))
	c.W.WriteString(cmd + " " + strconv.Itoa(len(payload)) + "\n")
	c.W.Write(payload)
	if err := c.Flush(); err != nil {
		log.Fatal(err)
	}
	if resp, err := c.ReadLine(); err != nil || resp != "O" {
		log.Fatalf("%s %s: %q %v", addr, cmd, resp, err)
	}
}

func jsonCall(addr, line string) map[string]any {
	resp, err := proto.Admin(addr, line, 5*time.Second)
	m := map[string]any{}
	if err == nil && len(resp) > 2 {
		_ = json.Unmarshal([]byte(resp[2:]), &m)
	}
	return m
}

func num(m map[string]any, k string) float64 {
	if v, ok := m[k].(float64); ok {
		return v
	}
	return 0
}

func (e *env) discover(want int) {
	deadline := time.Now().Add(60 * time.Second)
	for {
		resp := adminCall(e.membership, "MEMBERS")
		e.nodes = nil
		for _, f := range strings.Fields(resp)[1:] {
			p := strings.Split(f, "=")
			id, _ := strconv.Atoi(p[0])
			e.nodes = append(e.nodes, node{id, p[1], p[2]})
		}
		sort.Slice(e.nodes, func(i, j int) bool { return e.nodes[i].id < e.nodes[j].id })
		if len(e.nodes) >= want || time.Now().After(deadline) {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if len(e.nodes) < want {
		log.Fatalf("need %d cache servers, %d registered", want, len(e.nodes))
	}
	e.byID = map[int]node{}
	for i, nd := range e.nodes {
		if nd.id != i {
			log.Fatalf("cache server IDs must be 0..N-1 (got %d at %d)", nd.id, i)
		}
		e.byID[nd.id] = nd
	}
	log.Printf("%d cache servers registered", len(e.nodes))
}

// ------------------------------------------------------------ versions

type versionTable struct {
	shards [256]struct {
		mu sync.Mutex
		m  map[string]uint64
	}
}

func newVersionTable() *versionTable {
	v := &versionTable{}
	for i := range v.shards {
		v.shards[i].m = map[string]uint64{}
	}
	return v
}

func (v *versionTable) get(k string, h uint64) uint64 {
	sh := &v.shards[h&255]
	sh.mu.Lock()
	defer sh.mu.Unlock()
	return sh.m[k]
}

func (v *versionTable) commit(k string, h uint64, ver uint64) {
	sh := &v.shards[h&255]
	sh.mu.Lock()
	if ver > sh.m[k] {
		sh.m[k] = ver
	}
	sh.mu.Unlock()
}

// ------------------------------------------------------------ load generator

type second struct {
	mu                                  sync.Mutex
	sent, done, hits, miss, err, writes int64
	stale, checked                      int64
	unchecked, malformed, writeErr      int64 // reads not checked; checked reads too short to hold a version; failed writes
	hist                                *stats.Hist
}

type loadResult struct {
	secs   []*second
	t0     time.Time
	seed   int64 // arrival-process seed (recorded in the run manifest)
	maxLag time.Duration
	// After the window, queued jobs are dropped once cutoff (unix ns) passes,
	// so an overloaded run ends instead of draining a backlog for minutes.
	cutoff  atomic.Int64
	backlog int
	dropped atomic.Int64
}

type job struct {
	req      workload.Request
	intended time.Time
}

type gen interface{ Next() workload.Request }

// flashGen shifts popularity at the event: rank k becomes rank (k+N/2) mod N.
type flashGen struct {
	g       *workload.Synthetic
	shifted atomic.Bool
}

func (f *flashGen) Next() workload.Request {
	r := f.g.Next()
	if f.shifted.Load() {
		op := r.Op
		r = f.g.Key((r.Rank + f.g.NumKeys()/2) % f.g.NumKeys())
		r.Op = op
	}
	return r
}

func (e *env) runLoad(g gen, rate float64, proxies []string, vt *versionTable, verCtr *atomic.Uint64, onSecond func(int)) *loadResult {
	conns := make([]*proto.Conn, e.workers)
	var dg sync.WaitGroup
	sem := make(chan struct{}, 128)
	for i := range conns {
		dg.Add(1)
		sem <- struct{}{}
		go func(i int) {
			defer dg.Done()
			defer func() { <-sem }()
			if c, err := proto.Dial(proxies[i%len(proxies)], 5*time.Second); err == nil {
				conns[i] = c
			}
		}(i)
	}
	dg.Wait()
	t0 := time.Now().Add(time.Duration(e.warm)*time.Second + 200*time.Millisecond)
	res := &loadResult{t0: t0, secs: make([]*second, e.dur+1)}
	for i := range res.secs {
		res.secs[i] = &second{hist: stats.NewHist()}
	}
	jobs := make(chan job, 1<<20)
	var wg sync.WaitGroup
	for w := 0; w < e.workers; w++ {
		wg.Add(1)
		go func(w int, c *proto.Conn) {
			defer wg.Done()
			e.worker(proxies[w%len(proxies)], jobs, res, c, vt, verCtr)
		}(w, conns[w])
	}
	res.seed = e.arrivalSeed
	if res.seed == 0 {
		res.seed = t0.UnixNano()
	}
	rng := rand.New(rand.NewSource(res.seed))
	start := t0.Add(-time.Duration(e.warm) * time.Second)
	end := t0.Add(time.Duration(e.dur) * time.Second)
	next := start
	lastSec := -1 - e.warm
	prev := time.Now()
	for {
		now := time.Now()
		if lag := now.Sub(prev); lag > res.maxLag && now.After(t0.Add(-time.Second)) {
			res.maxLag = lag
		}
		prev = now
		for !next.After(now) && next.Before(end) {
			jobs <- job{req: g.Next(), intended: next}
			if idx := int(next.Sub(t0) / time.Second); next.After(t0) && idx < len(res.secs) {
				res.secs[idx].mu.Lock()
				res.secs[idx].sent++
				res.secs[idx].mu.Unlock()
			}
			next = next.Add(time.Duration(rng.ExpFloat64() / rate * float64(time.Second)))
		}
		if !next.Before(end) {
			break
		}
		if s := int(math.Floor(now.Sub(t0).Seconds())); s != lastSec {
			lastSec = s
			if onSecond != nil {
				go onSecond(s)
			}
		}
		if d := next.Sub(time.Now()); d > 0 {
			if d > time.Millisecond {
				d = time.Millisecond
			}
			time.Sleep(d)
		}
	}
	res.backlog = len(jobs)
	res.cutoff.Store(time.Now().Add(2 * time.Second).UnixNano())
	close(jobs)
	wg.Wait()
	return res
}

func (e *env) worker(addr string, jobs <-chan job, res *loadResult, c *proto.Conn, vt *versionTable, verCtr *atomic.Uint64) {
	var buf, payload []byte
	for j := range jobs {
		if cut := res.cutoff.Load(); cut != 0 && time.Now().UnixNano() > cut {
			res.dropped.Add(1)
			continue
		}
		if c == nil {
			var err error
			if c, err = proto.Dial(addr, 5*time.Second); err != nil {
				e.record(res, j, 'E', false, false, false)
				c = nil
				continue
			}
		}
		_ = c.C.SetDeadline(time.Now().Add(30 * time.Second))
		var kind byte = 'E'
		var err error
		var ver, before uint64
		var reply string
		check := j.req.Size >= 8
		if j.req.Op == workload.Get {
			if check {
				before = vt.get(j.req.Key, j.req.H)
			}
			c.W.WriteString("G " + j.req.Key + " " + strconv.Itoa(j.req.Size) + "\n")
		} else {
			if cap(payload) < j.req.Size {
				payload = make([]byte, j.req.Size)
			}
			payload = payload[:j.req.Size]
			clear(payload)
			if check {
				ver = verCtr.Add(1)
				binary.LittleEndian.PutUint64(payload, ver)
			}
			c.W.WriteString("S " + j.req.Key + " " + strconv.Itoa(j.req.Size) + "\n")
			c.W.Write(payload)
		}
		if err = c.Flush(); err == nil {
			var line string
			if line, err = c.ReadLine(); err == nil && len(line) > 0 {
				kind = line[0]
				reply = line
				if kind == 'H' || kind == 'M' {
					var n int
					if n, err = proto.ParseLen(line); err == nil {
						buf, err = c.ReadPayload(n, buf)
					}
				}
			}
		}
		if err != nil {
			c.Close()
			c = nil
			kind = 'E'
		}
		stale := false
		if kind == 'O' && check {
			if v, ok := strings.CutPrefix(reply, "O "); ok {
				// The store assigned this write's version (commit order).
				if sv, perr := strconv.ParseUint(strings.TrimSpace(v), 10, 64); perr == nil {
					ver = sv
				}
			}
			vt.commit(j.req.Key, j.req.H, ver)
		}
		malformed := (kind == 'H' || kind == 'M') && check && len(buf) < 8
		if (kind == 'H' || kind == 'M') && check && len(buf) >= 8 {
			stale = binary.LittleEndian.Uint64(buf) < before
			if stale && debugStale.Add(1) <= 20 && os.Getenv("STALE_DEBUG") != "" {
				log.Printf("STALE key=%s kind=%c got=%d want>=%d now=%d", j.req.Key, kind,
					binary.LittleEndian.Uint64(buf), before, vt.get(j.req.Key, j.req.H))
			}
		}
		e.record(res, j, kind, check && (kind == 'H' || kind == 'M') && !malformed, stale, malformed)
	}
	if c != nil {
		c.Close()
	}
}

var debugStale atomic.Int64

func (e *env) record(res *loadResult, j job, kind byte, checked, stale, malformed bool) {
	if !j.intended.After(res.t0) {
		return
	}
	idx := int(j.intended.Sub(res.t0) / time.Second)
	if idx >= len(res.secs) {
		return
	}
	lat := time.Since(j.intended).Microseconds()
	s := res.secs[idx]
	s.mu.Lock()
	switch kind {
	case 'H':
		s.hits++
	case 'M':
		s.miss++
	case 'O':
		s.writes++
	default:
		s.err++
	}
	if checked {
		s.checked++
		if stale {
			s.stale++
		}
	} else if kind == 'H' || kind == 'M' {
		s.unchecked++
	}
	if malformed {
		s.malformed++
	}
	if kind != 'H' && kind != 'M' && kind != 'O' && j.req.Op != workload.Get {
		s.writeErr++
	}
	if kind == 'H' || kind == 'M' || kind == 'O' {
		s.done++
		s.hist.Record(uint64(lat))
	}
	s.mu.Unlock()
}

// ------------------------------------------------------------ workloads

func isZipf(wl string) bool { return wl == "zipf" || strings.HasPrefix(wl, "zipfw:") }

// generator returns the request generator, the synthetic key set (nil for
// traces), the keys to pre-warm (most popular first) and, for synthetic
// workloads, every key's read and write probability per request.
func (e *env) generator(c config) (gen, *workload.Synthetic, []workload.Request, func() ([]float64, []float64)) {
	salt := fmt.Sprintf("r%d:", c.rep)
	if strings.HasPrefix(c.workload, "trace:") {
		rp := workload.NewReplay(e.traces[strings.TrimPrefix(c.workload, "trace:")], e.sizes, salt)
		freq := map[uint64]int{}
		byH := map[uint64]workload.Request{}
		for _, r := range rp.Requests() {
			freq[r.H]++
			byH[r.H] = r
		}
		keys := make([]workload.Request, 0, len(byH))
		for _, r := range byH {
			keys = append(keys, r)
		}
		sort.Slice(keys, func(i, j int) bool {
			if freq[keys[i].H] != freq[keys[j].H] {
				return freq[keys[i].H] > freq[keys[j].H]
			}
			return keys[i].Key < keys[j].Key
		})
		return rp, nil, keys, nil
	}
	if strings.HasPrefix(c.workload, "zipfw:") {
		// zipfw:<write alpha>:<rho>: writes drawn from their own Zipf over keys
		// whose write rank is correlated rho with the read rank.
		p := strings.Split(c.workload, ":")
		aw, _ := strconv.ParseFloat(p[1], 64)
		rho, _ := strconv.ParseFloat(p[2], 64)
		g := workload.NewDecoupled(int64(1000+c.rep), e.nkeys, c.alpha, aw, rho, c.read, e.sizes, salt)
		keys := make([]workload.Request, e.nkeys)
		for i := range keys {
			keys[i] = g.Key(i)
		}
		return g, g.Synthetic, keys, func() ([]float64, []float64) { return g.Rates(c.alpha, aw) }
	}
	g := workload.NewSynthetic(int64(1000+c.rep), e.nkeys, c.alpha, c.read, e.sizes, salt)
	keys := make([]workload.Request, e.nkeys)
	for i := range keys {
		keys[i] = g.Key(i)
	}
	rates := func() ([]float64, []float64) {
		pmf := workload.ZipfPMF(e.nkeys, c.alpha)
		rd, wr := make([]float64, len(pmf)), make([]float64, len(pmf))
		for k, x := range pmf {
			rd[k], wr[k] = x*c.read, x*(1-c.read)
		}
		return rd, wr
	}
	if c.event == "flash" {
		return &flashGen{g: g}, g, keys, rates
	}
	return g, g, keys, rates
}

// pkOraclePlan runs the per-key planner on the exact workload (rates, Che
// characteristic times) and returns the FIXED payload with every decision
// key's treatment.
func (e *env) pkOraclePlan(c config, g *workload.Synthetic, rates func() ([]float64, []float64), perServer, mu float64) []byte {
	pr, pw := rates()
	ids := make([]int, c.n)
	for i := range ids {
		ids[i] = i
	}
	base0, _ := router.New("memento", ids, router.Options{})
	K := len(pr)
	homes := make([]int, K)
	hs := make([]uint64, K)
	sizes := make([]float64, K)
	rd, wr := make([]float64, K), make([]float64, K)
	for k := 0; k < K; k++ {
		r := g.Key(k)
		hs[k] = r.H
		homes[k] = base0.Lookup(r.H)
		sizes[k] = float64(itemBytes(r))
		rd[k], wr[k] = pr[k]*c.rate, pw[k]*c.rate
	}
	pk, base, hot, _ := policy.PKInstance(c.n, mu, 0.006, e.controllerSC, 8, rd, wr, hs, homes, sizes, perServer, 64)
	res := pk.Plan(base, hot, nil)
	type fx struct {
		H uint64    `json:"h"`
		S []int     `json:"s"`
		W []float64 `json:"w"`
		T string    `json:"t"`
	}
	var out []fx
	mix := map[string]int{}
	for i := range hot {
		k := &hot[i]
		ch := res.Choice[k.H]
		mix[ch.T.String()]++
		x := fx{H: k.H, S: []int{k.Cands[0]}, T: ch.T.String()}
		if ch.T == policy.TreatR {
			x.S = k.Cands[:ch.M]
			x.W = res.Reads[k.H]
		}
		out = append(out, x)
	}
	b, _ := json.Marshal(out)
	log.Printf("pk oracle: mix %v, predicted hot DB %.0f/s", mix, res.DB)
	return b
}

func itemBytes(r workload.Request) int64 { return int64(len(r.Key) + r.Size + 48) }

// oraclePlan runs the Phase 2 policy (with the write-cost-aware prefix) on the
// exact Zipf popularity.
func (e *env) oraclePlan(c config, g *workload.Synthetic, perServer float64, mu float64) []byte {
	pmf := workload.ZipfPMF(e.nkeys, c.alpha)
	ids := make([]int, c.n)
	for i := range ids {
		ids[i] = i
	}
	base, _ := router.New("memento", ids, router.Options{})
	homes := make([]int, e.nkeys)
	hs := make([]uint64, e.nkeys)
	sizes := make([]float64, e.nkeys)
	for k := range hs {
		r := g.Key(k)
		hs[k] = r.H
		homes[k] = base.Lookup(r.H)
		sizes[k] = float64(itemBytes(r))
	}
	p := policy.Params{Lambda: c.rate, ReadRatio: c.read, Mu: mu, Timeout: e.cacheTimeout.Seconds(), CapBytes: perServer}
	base0 := make([][]policy.KeyShare, c.n)
	for k, s := range homes {
		base0[s] = append(base0[s], policy.Share(k, pmf[k], c.read))
	}
	p0 := p
	p0.Mu = math.Inf(1)
	miss := 1 - policy.Evaluate(base0, sizes, p0).Hit
	tg := e.controllerTarget * mu
	_, _, total := policy.SelectiveAssign(homes, hs, pmf, c.n, p, tg, miss, -1)
	best, bestDB := total, math.Inf(1)
	for lim := 0; ; lim = max(1, 2*lim) {
		lim = min(lim, total)
		v, _, _ := policy.SelectiveAssign(homes, hs, pmf, c.n, p, tg, miss, lim)
		policy.Shed(v, policy.Clone(v), sizes, p, e.controllerSC*mu)
		if db := policy.Evaluate(v, sizes, p).DBRate; db < bestDB*0.999 {
			best, bestDB = lim, db
		}
		if lim == total {
			break
		}
	}
	_, asg, _ := policy.SelectiveAssign(homes, hs, pmf, c.n, p, tg, miss, best)
	type fx struct {
		H uint64    `json:"h"`
		S []int     `json:"s"`
		W []float64 `json:"w"`
	}
	var out []fx
	for _, a := range asg {
		out = append(out, fx{a.H, a.Servers, a.Reads})
	}
	b, _ := json.Marshal(out)
	log.Printf("oracle: %d replicated keys (prefix %d of %d steps), predicted DB %.0f/s", len(out), best, total, bestDB)
	return b
}

// ------------------------------------------------------------ runs

type poll struct {
	t                     int
	backend               map[string]any
	proxy                 map[string]float64
	ctl                   map[string]any
	cacheOps              map[int]float64
	cacheRes              map[string]float64 // resource counters summed over cache servers
	at                    time.Time
	backendReq, backendGS [2]float64
}

func sumProxyStats(addrs []string) map[string]float64 {
	out := map[string]float64{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, a := range addrs {
		wg.Add(1)
		go func(a string) {
			defer wg.Done()
			m := jsonCall(a, "STATS")
			mu.Lock()
			for k, v := range m {
				if f, ok := v.(float64); ok {
					out[k] += f
				}
			}
			mu.Unlock()
		}(a)
	}
	wg.Wait()
	return out
}

func (e *env) cacheOps(ids []int) (map[int]float64, map[string]float64) {
	out := map[int]float64{}
	res := map[string]float64{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			m := jsonCall(e.byID[id].admin, "STATS")
			mu.Lock()
			out[id] = num(m, "ops")
			for _, k := range resourceKeys {
				res[k] += num(m, k)
			}
			res["bytes"] += num(m, "bytes")
			mu.Unlock()
		}(id)
	}
	wg.Wait()
	return out, res
}

// resourceKeys are the per-process counters every component reports.
var resourceKeys = []string{"cpu_s", "rss_bytes", "net_in", "net_out"}

func (e *env) run(c config, secW, sumW *csv.Writer) bool {
	sp := parseSpec(c.spec)
	members := make([]int, c.n)
	for i := range members {
		members[i] = e.nodes[i].id
	}
	if c.n+e.gutterN > len(e.nodes) {
		log.Fatalf("need %d servers + %d gutter", c.n, e.gutterN)
	}
	var gutterAddrs []string
	for i := 0; i < e.gutterN; i++ {
		gutterAddrs = append(gutterAddrs, e.nodes[len(e.nodes)-1-i].data)
	}
	g, syn, warmKeys, rates := e.generator(c)
	var dataBytes int64
	for _, k := range warmKeys {
		dataBytes += itemBytes(k)
	}
	capacity := max(int64(e.cacheFrac*float64(dataBytes)), e.minCache)
	perServer := capacity / int64(c.n)
	for _, nd := range e.nodes {
		adminCall(nd.admin, "RECOVER")
		adminCall(nd.admin, "SVC 0")
		adminCall(nd.admin, fmt.Sprintf("CAP %d", perServer))
	}
	ids := make([]string, len(members))
	for i, m := range members {
		ids[i] = strconv.Itoa(m)
	}
	adminCall(e.controller, "MODE off")
	adminCall(e.controller, "ADAPT off")
	adminCall(e.membership, "EVENTS")
	ver := strings.Fields(adminCall(e.membership, "RESET "+strings.Join(ids, ",")))[1]
	proxies := e.proxyAdmins[:c.proxies]
	for _, pa := range proxies {
		adminCall(pa, "CONFIG "+sp.scheme+" "+ver)
		opts := append([]string{"cache_timeout=" + e.cacheTimeout.String()}, sp.opts...)
		if sp.gutter {
			opts = append(opts, "gutter="+strings.Join(gutterAddrs, ","))
		} else {
			opts = append(opts, "gutter=none")
		}
		adminCall(pa, "OPT "+strings.Join(strings.Fields(strings.Join(opts, " ")), " "))
	}
	adminCall(e.backend, "VERSIONING "+e.dbVersions)
	if e.backendMode != "pg" {
		adminCall(e.backend, fmt.Sprintf("CONC %d", e.backendConc))
		adminCall(e.backend, "MODE "+e.backendMode)
		adminCall(e.backend, "RESETVERSIONS")
	}
	for {
		m := jsonCall(e.backend, "STATS")
		if num(m, "waiting") == 0 && num(m, "pg_queue") == 0 {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	// Pre-warm the most popular keys that fit, least popular first.
	var acc int64
	limit := int64(0.95 * float64(capacity))
	cut := 0
	for !e.emptyStart && cut < len(warmKeys) && acc+itemBytes(warmKeys[cut]) <= limit {
		acc += itemBytes(warmKeys[cut])
		cut++
	}
	var b strings.Builder
	fmt.Fprintf(&b, "WARM %d", cut)
	for i := cut - 1; i >= 0; i-- {
		fmt.Fprintf(&b, "\n%s %d", warmKeys[i].Key, warmKeys[i].Size)
	}
	adminCall(proxies[0], b.String())
	mu := 0.0
	if e.cacheSvc > 0 {
		mu = 1 / e.cacheSvc.Seconds()
		for _, nd := range e.nodes {
			adminCall(nd.admin, fmt.Sprintf("SVC %d", e.cacheSvc.Microseconds()))
			adminCall(nd.admin, fmt.Sprintf("MAXQ %d", int64(e.maxQFrac*float64(e.cacheTimeout.Microseconds()))))
			adminCall(nd.admin, strings.TrimSpace("OPCOST "+strings.ReplaceAll(e.opCost, ",", " ")))
		}
	}
	if sp.adapt {
		adminCall(e.controller, "PROXIES "+strings.Join(proxies, ","))
		adminCall(e.controller, fmt.Sprintf("ADAPT %d", capacity))
	}
	vt := newVersionTable()
	var verCtr atomic.Uint64
	verCtr.Store(uint64(time.Now().UnixNano()))
	if sp.ctlMode != "off" {
		adminCall(e.controller, "PROXIES "+strings.Join(proxies, ","))
		if sp.ctlMode == "fixed" || sp.ctlMode == "pkfixed" {
			if syn == nil {
				log.Fatal("oracle needs a synthetic workload")
			}
			if sp.ctlMode == "fixed" {
				adminPayload(e.controller, "FIXED", e.oraclePlan(c, syn, float64(perServer), mu))
			} else {
				adminPayload(e.controller, "FIXED", e.pkOraclePlan(c, syn, rates, float64(perServer), mu))
			}
		}
		// cold=1: every cache server was emptied above (CAP), so no replica copy
		// from an earlier run can exist and the controller needs no quiet period.
		adminCall(e.controller, fmt.Sprintf("MODE %s mu=%g tau=%g timeout=%g target=%g shedcap=%g adm_k=%g cold=1", sp.ctlMode, mu, e.tau,
			e.cacheTimeout.Seconds(), e.controllerTarget, e.controllerSC, e.admK))
	}

	// Event.
	victim := -1
	switch c.event {
	case "crash", "gray":
		victim = members[c.rep%len(members)]
	case "crash-hot", "gray-hot":
		r0 := warmKeys[0]
		base, _ := router.New("memento", members, router.Options{})
		victim = base.Lookup(r0.H)
	}
	var polls []poll
	var pollMu sync.Mutex
	var eventDone atomic.Bool
	var eventTime time.Time
	onSecond := func(s int) {
		if s < -1 {
			return
		}
		if s >= 0 && c.event != "none" && s == e.eventAt && !eventDone.Swap(true) {
			eventTime = time.Now()
			switch c.event {
			case "crash", "crash-hot":
				adminCall(e.byID[victim].admin, "CRASH")
			case "gray", "gray-hot":
				adminCall(e.byID[victim].admin, fmt.Sprintf("SVC %d", e.cacheSvc.Microseconds()*int64(e.grayFactor)))
			case "flash":
				g.(*flashGen).shifted.Store(true)
			}
		}
		pl := poll{t: s, at: time.Now()}
		var wg sync.WaitGroup
		wg.Add(3)
		go func() { defer wg.Done(); pl.backend = jsonCall(e.backend, "STATS") }()
		go func() { defer wg.Done(); pl.proxy = sumProxyStats(proxies) }()
		go func() {
			defer wg.Done()
			if sp.ctlMode != "off" {
				pl.ctl = jsonCall(e.controller, "STATS")
			}
		}()
		if e.pollCaches {
			pl.cacheOps, pl.cacheRes = e.cacheOps(members)
		}
		wg.Wait()
		pollMu.Lock()
		polls = append(polls, pl)
		pollMu.Unlock()
	}
	log.Printf("run %s", c.key())
	started := time.Now()
	res := e.runLoad(g, c.rate, e.proxies[:c.proxies], vt, &verCtr, onSecond)
	outcome := "ok"
	defer func() { e.manifest.record(c, sp, res, started, outcome) }()
	time.Sleep(300 * time.Millisecond)
	onSecond(e.dur)
	if sp.adapt {
		log.Printf("  write actions: %s", adminCall(e.controller, "ADAPTSTATS"))
		adminCall(e.controller, "ADAPT off")
	}
	adminCall(e.controller, "MODE off")
	if res.maxLag > e.maxStall {
		// A backlog of more than a second of load means the system under test
		// could not keep up: record the run (as a collapse) instead of retrying.
		if float64(res.backlog) <= c.rate {
			log.Printf("generator stalled %v; retrying", res.maxLag)
			outcome = "retry: generator stalled"
			return false
		}
		outcome = "collapse: system overloaded, recorded"
		log.Printf("COLLAPSE: generator stalled %v, backlog %d, dropped %d; recording run", res.maxLag, res.backlog, res.dropped.Load())
	}
	sort.Slice(polls, func(i, j int) bool { return polls[i].t < polls[j].t })
	byT := map[int]poll{}
	for _, p := range polls {
		if _, ok := byT[p.t]; !ok {
			byT[p.t] = p
		}
	}
	first, okF := byT[0]
	last, okL := byT[e.dur]
	if !okF || !okL {
		log.Printf("missing polls; retrying")
		outcome = "retry: missing polls"
		return false
	}
	span := last.at.Sub(first.at).Seconds()

	// Per-second rows.
	base := []string{c.exp, c.spec, c.workload, f(c.alpha), f(c.rate), f(c.read), strconv.Itoa(c.n), strconv.Itoa(c.proxies), c.event, strconv.Itoa(c.rep)}
	all := stats.NewHist()
	var hits, miss, errs, done, writes, staleN, checked, sent int64
	var unchecked, malformed, writeErr int64
	for t := 0; t < e.dur; t++ {
		s := res.secs[t]
		all.Merge(s.hist)
		hits += s.hits
		miss += s.miss
		errs += s.err
		done += s.done
		writes += s.writes
		staleN += s.stale
		checked += s.checked
		unchecked += s.unchecked
		malformed += s.malformed
		writeErr += s.writeErr
		sent += s.sent
		p0, ok0 := byT[t]
		p1, ok1 := byT[t+1]
		db, dbw, cerr, byp, fo := math.NaN(), math.NaN(), math.NaN(), math.NaN(), math.NaN()
		maxLoad, meanLoad := math.NaN(), math.NaN()
		if ok0 && ok1 {
			dt := p1.at.Sub(p0.at).Seconds()
			db = (num(p1.backend, "requests") - num(p0.backend, "requests")) / dt
			dbw = (num(p1.backend, "sets") - num(p0.backend, "sets")) / dt
			cerr = (p1.proxy["cache_errors"] - p0.proxy["cache_errors"]) / dt
			byp = (p1.proxy["bypass"] - p0.proxy["bypass"]) / dt
			fo = (p1.proxy["failover"] - p0.proxy["failover"]) / dt
			if p0.cacheOps != nil && p1.cacheOps != nil {
				var xs []float64
				for _, id := range members {
					if id == victim && (c.event == "crash" || c.event == "crash-hot") {
						continue
					}
					xs = append(xs, (p1.cacheOps[id]-p0.cacheOps[id])/dt)
				}
				maxLoad, meanLoad = 0, 0
				for _, x := range xs {
					maxLoad = math.Max(maxLoad, x)
					meanLoad += x / float64(len(xs))
				}
			}
		}
		rk, ex, ss := math.NaN(), math.NaN(), math.NaN()
		if p, ok := byT[t]; ok && p.ctl != nil {
			rk, ex, ss = num(p.ctl, "replicated_keys"), num(p.ctl, "extra_replicas"), num(p.ctl, "shedding_servers")
		}
		hr := math.NaN()
		if s.hits+s.miss > 0 {
			hr = float64(s.hits) / float64(s.hits+s.miss)
		}
		_ = secW.Write(append(append([]string{}, base...), strconv.Itoa(t), i64(s.sent), i64(s.done), i64(s.err), f(hr),
			f(s.hist.Quantile(0.5)/1000), f(s.hist.Quantile(0.99)/1000), f(s.hist.Quantile(0.999)/1000),
			f(db), f(dbw), f(cerr), f(byp), f(fo), f(maxLoad), f(meanLoad), i64(s.stale), f(rk), f(ex), f(ss)))
	}
	secW.Flush()

	// Run summary over the whole measurement window.
	d := func(k string) float64 { return (last.proxy[k] - first.proxy[k]) / span }
	dbRate := (num(last.backend, "requests") - num(first.backend, "requests")) / span
	dbReads := (num(last.backend, "gets") - num(first.backend, "gets")) / span
	maxRho, meanRho := math.NaN(), math.NaN()
	if first.cacheOps != nil && last.cacheOps != nil && mu > 0 {
		maxRho, meanRho = 0, 0
		cnt := 0
		for _, id := range members {
			if id == victim && (c.event == "crash" || c.event == "crash-hot") {
				continue
			}
			r := (last.cacheOps[id] - first.cacheOps[id]) / span / mu
			maxRho = math.Max(maxRho, r)
			meanRho += r
			cnt++
		}
		meanRho /= float64(cnt)
	}
	var rkSum, exSum, ssSum, nCtl float64
	for t := 0; t <= e.dur; t++ {
		if p, ok := byT[t]; ok && p.ctl != nil {
			rkSum += num(p.ctl, "replicated_keys")
			exSum += num(p.ctl, "extra_replicas")
			ssSum += num(p.ctl, "shedding_servers")
			nCtl++
		}
	}
	avg := func(x float64) float64 {
		if nCtl == 0 {
			return 0
		}
		return x / nCtl
	}
	gets := d("gets")
	hr := float64(hits) / math.Max(1, float64(hits+miss))
	timeoutShare := d("cache_errors") / math.Max(1, gets)
	staleRate := float64(staleN) / math.Max(1, float64(checked)) * 1e6
	_ = eventTime
	_ = sumW.Write(append(append([]string{}, base...),
		f(float64(done)/float64(e.dur)), f(float64(errs)/math.Max(1, float64(sent))), f(hr),
		f(dbRate), f(dbReads), f(all.Quantile(0.5)/1000), f(all.Quantile(0.99)/1000), f(all.Quantile(0.999)/1000),
		f(timeoutShare), f(d("bypass")/math.Max(1, gets)), f(d("failover")), f(d("invalidations")/math.Max(1, d("sets"))),
		f(d("lease_give_up")), f(d("fills_rejected")), i64(staleN), i64(checked), f(staleRate),
		f(maxRho), f(meanRho), f(avg(rkSum)), f(avg(exSum)), f(avg(ssSum)), f(res.maxLag.Seconds()*1000),
		i64(unchecked), i64(malformed), i64(writeErr)))
	sumW.Flush()
	if e.extraW != nil {
		mix := map[string]float64{}
		if lp, ok := byT[e.dur]; ok && lp.ctl != nil {
			if m, ok := lp.ctl["pk_mix"].(map[string]any); ok {
				for k, v := range m {
					mix[k], _ = v.(float64)
				}
			}
		}
		_ = e.extraW.Write(append(append([]string{}, base...),
			f(d("spread_reads")/math.Max(1, gets)), f(d("updates")/math.Max(1, d("sets"))),
			f(d("key_bypass")/math.Max(1, gets)), f(d("update_conflicts")), f(d("coalesced")),
			f(mix["N"]), f(mix["D"]), f(mix["U"]), f(mix["R"])))
		e.extraW.Flush()
	}
	if e.overheadW != nil {
		// Resource use over the measurement window: CPU in cores, network in
		// MB/s (in + out), memory in MB at the end, cache operations per request.
		delta := func(a, b map[string]float64, k string) float64 {
			if a == nil || b == nil {
				return math.NaN()
			}
			return (b[k] - a[k]) / span
		}
		anyMap := func(m map[string]any) map[string]float64 {
			if m == nil {
				return nil
			}
			out := map[string]float64{}
			for _, k := range append(resourceKeys, "bytes") {
				out[k] = num(m, k)
			}
			return out
		}
		comps := []struct {
			name        string
			first, last map[string]float64
		}{
			{"proxy", first.proxy, last.proxy}, {"cache", first.cacheRes, last.cacheRes},
			{"ctl", anyMap(first.ctl), anyMap(last.ctl)}, {"db", anyMap(first.backend), anyMap(last.backend)},
		}
		row := append([]string{}, base...)
		for _, cp := range comps {
			mem := math.NaN()
			if cp.last != nil {
				mem = cp.last["rss_bytes"] / 1e6
			}
			row = append(row, f(delta(cp.first, cp.last, "cpu_s")),
				f((delta(cp.first, cp.last, "net_in")+delta(cp.first, cp.last, "net_out"))/1e6), f(mem))
		}
		cacheBytes, opsPerReq := math.NaN(), math.NaN()
		if last.cacheRes != nil {
			cacheBytes = last.cacheRes["bytes"] / 1e6
		}
		if first.cacheOps != nil && last.cacheOps != nil && done > 0 {
			var ops float64
			for _, id := range members {
				ops += last.cacheOps[id] - first.cacheOps[id]
			}
			opsPerReq = ops / span / (float64(done) / float64(e.dur))
		}
		_ = e.overheadW.Write(append(row, f(cacheBytes), f(opsPerReq)))
		e.overheadW.Flush()
	}
	log.Printf("  hit=%.3f db=%.0f/s p99=%.1fms timeouts=%.2f%% bypass=%.2f%% stale=%d/%d maxRho=%.2f extra=%.1f",
		hr, dbRate, all.Quantile(0.99)/1000, 100*timeoutShare, 100*d("bypass")/math.Max(1, gets), staleN, checked, maxRho, avg(exSum))
	return true
}

func f(x float64) string { return strconv.FormatFloat(x, 'g', 6, 64) }
func i64(x int64) string { return strconv.FormatInt(x, 10) }

// readDone returns the keys of the runs already recorded in a summary CSV.
func readDone(path string) map[string]bool {
	done := map[string]bool{}
	if fh, err := os.Open(path); err == nil {
		rows, _ := csv.NewReader(fh).ReadAll()
		fh.Close()
		for _, r := range rows[min(1, len(rows)):] {
			if len(r) >= 10 {
				done[strings.Join(r[:10], "|")] = true
			}
		}
	}
	return done
}

func openCSV(path string, header []string) (*csv.Writer, map[string]bool) {
	done := readDone(path)
	fh, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		log.Fatal(err)
	}
	w := csv.NewWriter(fh)
	if st, _ := fh.Stat(); st.Size() == 0 {
		_ = w.Write(header)
		w.Flush()
	}
	return w, done
}

func splitList(s string) []string {
	var out []string
	for _, x := range strings.Split(s, ",") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

func main() {
	e := &env{}
	exp := flag.String("exp", "steady", "experiment label")
	specs := flag.String("specs", "memento,chbl-e0.25,sel", "schemes (see parseSpec)")
	alphas := flag.String("alphas", "0.99", "Zipf exponents")
	rates := flag.String("rates", "20000", "offered loads (requests/s)")
	reads := flag.String("reads", "0.94", "read ratios")
	ns := flag.String("ns", "16", "cache tier sizes")
	nproxies := flag.String("nproxies", "", "numbers of proxies to use (default: all)")
	events := flag.String("events", "none", "none,crash,crash-hot,gray,gray-hot,flash")
	reps := flag.Int("reps", 3, "repetitions")
	wls := flag.String("workloads", "zipf", "zipf and/or trace:<name>=<path>")
	sizesPath := flag.String("sizes", "data/value_sizes_cluster34.txt", "value-size distribution")
	flag.StringVar(&e.opCost, "opcost", "", "per-operation service-time multipliers for the emulated cache servers, e.g. md_absent=0.25,mg=1 (empty: every operation costs -cache-svc)")
	flag.StringVar(&e.dbVersions, "db-versions", "client", "who orders writes: client (version numbers from the load generator) or assign (the store assigns them in commit order)")
	minSize := flag.Int("min-size", 8, "smallest value size; 8 lets every value carry its version so every read is checked")
	proxies := flag.String("proxies", "127.0.0.1:9000", "proxy client addresses")
	proxyAdmins := flag.String("proxy-admins", "127.0.0.1:9001", "proxy admin addresses (same order)")
	flag.StringVar(&e.controller, "controller", "127.0.0.1:9400", "controller admin address")
	flag.StringVar(&e.membership, "membership", "127.0.0.1:9100", "membership service")
	flag.StringVar(&e.backend, "backend", "127.0.0.1:9200", "backing store")
	flag.IntVar(&e.warm, "warm", 60, "unrecorded warm-up seconds (controller learning)")
	flag.IntVar(&e.dur, "dur", 60, "measured seconds")
	flag.IntVar(&e.eventAt, "event-at", 20, "second of the event")
	flag.IntVar(&e.nkeys, "keys", 1000000, "key-space size")
	flag.Float64Var(&e.cacheFrac, "cache-frac", 0.25, "total cache as a fraction of data bytes")
	flag.BoolVar(&e.emptyStart, "empty-start", false, "start from empty caches; the default pre-loads the most requested keys, which for a trace uses its future")
	flag.Int64Var(&e.minCache, "min-cache", 0, "smallest total cache in bytes (memcached needs memory per item-size class)")
	flag.IntVar(&e.workers, "workers", 1024, "generator connections")
	flag.Int64Var(&e.arrivalSeed, "arrival-seed", 0, "Poisson arrival seed for this invocation (0: use each run's start time)")
	flag.IntVar(&e.gutterN, "gutter", 1, "gutter servers (taken from the highest IDs)")
	flag.StringVar(&e.outDir, "out", "results/paper", "output directory")
	flag.DurationVar(&e.maxStall, "max-stall", time.Second, "retry runs whose generator stalled longer")
	planOnly := flag.Bool("plan", false, "print the run schedule (marking runs already recorded) and exit")
	flag.DurationVar(&e.cacheSvc, "cache-svc", 500*time.Microsecond, "cache server service time (capacity 1/svc)")
	flag.IntVar(&e.backendConc, "backend-conc", 32, "emulated store concurrency")
	flag.StringVar(&e.backendMode, "backend-mode", "vt", "vt, sleep or pg (pg: configured on the backend)")
	flag.DurationVar(&e.cacheTimeout, "cache-timeout", 20*time.Millisecond, "proxy cache timeout")
	flag.IntVar(&e.grayFactor, "gray-factor", 4, "gray failure: service time multiplier")
	flag.Float64Var(&e.admK, "adm-k", 0.3, "admission threshold as a fraction of the LRU survival rate (sel3, memento+adm)")
	flag.Float64Var(&e.maxQFrac, "maxq-frac", 0.75, "cache servers reject requests that would queue longer than this fraction of the proxy timeout (0 = never)")
	flag.Float64Var(&e.tau, "tau", 30, "controller sketch time constant (s)")
	flag.BoolVar(&e.pollCaches, "poll-caches", true, "poll cache servers each second for per-server load")
	flag.Float64Var(&e.controllerTarget, "target", 0.8, "replication target (fraction of mu)")
	flag.Float64Var(&e.controllerSC, "shed-cap", 0.9, "shedding cap (fraction of mu)")
	flag.IntVar(&e.traceMax, "trace-max", 0, "max trace records (0 = all)")
	traceRules := flag.Bool("trace-rules", false, "read traces as a database sees them: refills removed, delete/incr/decr are writes")
	refillWindow := flag.Int64("refill-window", 1, "with -trace-rules, seconds after a miss within which the same client's set/add is a refill (negative: never)")
	flag.Parse()

	e.proxies = splitList(*proxies)
	e.proxyAdmins = splitList(*proxyAdmins)
	if len(e.proxies) != len(e.proxyAdmins) {
		log.Fatal("-proxies and -proxy-admins differ in length")
	}
	var err error
	if e.sizes, err = workload.LoadSizes(*sizesPath); err != nil {
		log.Fatal(err)
	}
	e.minSize = *minSize
	e.sizes = e.sizes.WithMin(*minSize)
	e.traces = map[string][]workload.TraceRecord{}
	var wlNames []string
	for _, w := range splitList(*wls) {
		if strings.HasPrefix(w, "trace:") {
			name, path, ok := strings.Cut(strings.TrimPrefix(w, "trace:"), "=")
			if !ok {
				log.Fatalf("bad trace spec %q", w)
			}
			recs, err := workload.ReadTrace(path, e.traceMax)
			if err != nil {
				log.Fatal(err)
			}
			log.Printf("trace %s: %d records", name, len(recs))
			if *traceRules {
				var refills int
				recs, refills = workload.Interpret(recs, *refillWindow)
				log.Printf("trace %s: %d refills removed (window %d s)", name, refills, *refillWindow)
			}
			e.traces[name] = recs
			wlNames = append(wlNames, "trace:"+name)
		} else {
			wlNames = append(wlNames, w)
		}
	}
	maxN := 0
	for _, s := range splitList(*ns) {
		n, _ := strconv.Atoi(s)
		maxN = max(maxN, n)
	}
	var sched []config
	pcs := []int{len(e.proxies)}
	if *nproxies != "" {
		pcs = nil
		for _, s := range splitList(*nproxies) {
			x, _ := strconv.Atoi(s)
			pcs = append(pcs, x)
		}
	}
	for rep := 0; rep < *reps; rep++ {
		for _, wl := range wlNames {
			for _, as := range splitList(*alphas) {
				alpha, _ := strconv.ParseFloat(as, 64)
				if !isZipf(wl) {
					alpha = 0
				}
				for _, rs := range splitList(*reads) {
					read, _ := strconv.ParseFloat(rs, 64)
					for _, ls := range splitList(*rates) {
						rate, _ := strconv.ParseFloat(ls, 64)
						for _, nsS := range splitList(*ns) {
							n, _ := strconv.Atoi(nsS)
							for _, pc := range pcs {
								for _, ev := range splitList(*events) {
									for _, s := range splitList(*specs) {
										c := config{exp: *exp, spec: s, workload: wl, event: ev, alpha: alpha, rate: rate, read: read, n: n, proxies: pc, rep: rep}
										sched = append(sched, c)
									}
								}
							}
						}
					}
					if !isZipf(wl) {
						break
					}
				}
				if !isZipf(wl) {
					break
				}
			}
		}
	}
	if *planOnly {
		// Print the frozen run schedule (in execution order) and exit without
		// touching the cluster; runs already in the summary CSV are marked.
		done := readDone(filepath.Join(e.outDir, *exp+"_summary.csv"))
		todo := 0
		for _, c := range sched {
			mark := "TODO"
			if done[c.key()] {
				mark = "done"
			} else {
				todo++
			}
			fmt.Printf("%s %s\n", mark, c.key())
		}
		per := time.Duration(e.warm+e.dur+3) * time.Second
		fmt.Printf("# %d runs, %d to do, about %v at %v per run\n", len(sched), todo, time.Duration(todo)*per, per)
		return
	}
	e.discover(maxN + e.gutterN)
	if err := os.MkdirAll(e.outDir, 0o755); err != nil {
		log.Fatal(err)
	}
	hdr := []string{"exp", "spec", "workload", "alpha", "rate", "read", "n", "proxies", "event", "rep"}
	secW, _ := openCSV(filepath.Join(e.outDir, *exp+"_seconds.csv"), append(append([]string{}, hdr...),
		"t", "sent", "done", "errors", "hit", "p50_ms", "p99_ms", "p999_ms", "db_rate", "db_writes", "cache_errors",
		"bypass", "failover", "max_load", "mean_load", "stale", "replicated_keys", "extra_replicas", "shedding_servers"))
	sumW, done := openCSV(filepath.Join(e.outDir, *exp+"_summary.csv"), append(append([]string{}, hdr...),
		"throughput", "error_share", "hit", "db_rate", "db_reads", "p50_ms", "p99_ms", "p999_ms", "timeout_share",
		"bypass_share", "failovers_per_s", "invalidations_per_write", "lease_giveup_per_s", "fills_rejected_per_s",
		"stale", "checked", "stale_per_million", "max_rho", "mean_rho", "replicated_keys", "extra_replicas",
		"shedding_servers", "max_lag_ms", "unchecked", "malformed", "write_errors"))
	e.manifest = openManifest(filepath.Join(e.outDir, *exp+"_manifest.jsonl"), e)
	e.extraW, _ = openCSV(filepath.Join(e.outDir, *exp+"_extra.csv"), append(append([]string{}, hdr...),
		"spread_share", "updates_per_write", "key_bypass_share", "update_conflicts_per_s", "coalesced_per_s",
		"pk_N", "pk_D", "pk_U", "pk_R"))
	e.overheadW, _ = openCSV(filepath.Join(e.outDir, *exp+"_overhead.csv"), append(append([]string{}, hdr...),
		"proxy_cpu", "proxy_net_mbps", "proxy_rss_mb", "cache_cpu", "cache_net_mbps", "cache_rss_mb",
		"ctl_cpu", "ctl_net_mbps", "ctl_rss_mb", "db_cpu", "db_net_mbps", "db_rss_mb", "cache_data_mb", "cache_ops_per_request"))
	for _, c := range sched {
		if done[c.key()] {
			continue
		}
		for attempt := 0; attempt < 3; attempt++ {
			if e.run(c, secW, sumW) {
				break
			}
		}
		done[c.key()] = true
	}
	log.Print("all runs done")
}
