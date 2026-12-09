// Command runner drives the live experiments (E2 steady state, E3 membership
// churn). For every run it resets the testbed through the membership service
// and admin ports, configures the proxy's routing scheme, pre-warms the
// caches, then generates open-loop traffic while sampling the proxy and the
// backing store once per second. It also computes the exact remapped-key
// fractions of each membership change with the same router code.
package main

import (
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

	"chash/internal/proto"
	"chash/internal/stats"
	"chash/router"
	"chash/workload"
)

type cacheNode struct {
	id          int
	data, admin string
}

type config struct {
	exp, scheme, workload, event string
	alpha                        float64
	n, rep                       int
}

func (c config) key() string {
	return fmt.Sprintf("%s|%s|%s|%g|%d|%s|%d", c.exp, c.scheme, c.workload, c.alpha, c.n, c.event, c.rep)
}

type env struct {
	proxyAddr, proxyAdmin, membership, backend string
	nodes                                      []cacheNode
	byID                                       map[int]cacheNode
	rate, warmMult                             float64
	warm, dur, eventAt                         int
	nkeys                                      int
	cacheFrac, readRatio                       float64
	sizes                                      *workload.SizeDist
	trace                                      []workload.TraceRecord
	workers                                    int
	burst                                      int
	outDir                                     string
	maxStall                                   time.Duration
	backendConc, backendConcWarm               int
	backendMode                                string
	cacheSvc                                   time.Duration
	maxCacheErr                                float64
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func adminCall(addr, line string) string {
	var resp string
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		resp, err = proto.Admin(addr, line, 10*time.Second)
		if err == nil {
			return resp
		}
		time.Sleep(200 * time.Millisecond)
	}
	log.Fatalf("admin %s %q: %v", addr, line, err)
	return ""
}

func jsonCall(addr, line string) map[string]any {
	resp := adminCall(addr, line)
	m := map[string]any{}
	if len(resp) > 2 {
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

// discover lists the registered cache servers.
func (e *env) discover(want int) {
	deadline := time.Now().Add(60 * time.Second)
	for {
		resp := adminCall(e.membership, "MEMBERS")
		e.nodes = nil
		for _, f := range strings.Fields(resp)[1:] {
			p := strings.Split(f, "=")
			id, _ := strconv.Atoi(p[0])
			e.nodes = append(e.nodes, cacheNode{id, p[1], p[2]})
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
	e.byID = map[int]cacheNode{}
	for _, nd := range e.nodes {
		e.byID[nd.id] = nd
	}
	log.Printf("%d cache servers registered", len(e.nodes))
}

// ------------------------------------------------------------ load generator

type second struct {
	mu                          sync.Mutex
	sent, done, hits, miss, err int64
	hist                        *stats.Hist
}

type loadResult struct {
	secs   []*second // index 0 = first second of the measurement window
	t0     time.Time
	maxLag time.Duration // longest gap between scheduler iterations (host stalls)
}

type job struct {
	req      workload.Request
	intended time.Time
}

// runLoad issues open-loop Poisson arrivals at rate req/s from t0-warm to
// t0+dur. Latency is measured from each request's intended send time, so
// queueing inside the generator is included (no coordinated omission).
func (e *env) runLoad(gen workload.Generator, onSecond func(int)) *loadResult {
	// Open every client connection before the clock starts, a bounded number
	// at a time, so connection set-up never bursts into the measured traffic.
	conns := make([]*proto.Conn, e.workers)
	var dg sync.WaitGroup
	sem := make(chan struct{}, 128)
	for i := range conns {
		dg.Add(1)
		sem <- struct{}{}
		go func(i int) {
			defer dg.Done()
			defer func() { <-sem }()
			if c, err := proto.Dial(e.proxyAddr, 5*time.Second); err == nil {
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
		go func(c *proto.Conn) {
			defer wg.Done()
			e.worker(jobs, res, c)
		}(conns[w])
	}
	rng := rand.New(rand.NewSource(t0.UnixNano()))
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
			jobs <- job{req: gen.Next(), intended: next}
			if idx := int(next.Sub(t0) / time.Second); next.After(t0) && idx < len(res.secs) {
				res.secs[idx].mu.Lock()
				res.secs[idx].sent++
				res.secs[idx].mu.Unlock()
			}
			rate := e.rate
			if next.Before(t0) {
				// The cache converges after a number of requests, not a
				// duration, so the unrecorded warm-up runs at a higher rate.
				rate *= e.warmMult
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
	close(jobs)
	wg.Wait()
	return res
}

func (e *env) worker(jobs <-chan job, res *loadResult, c *proto.Conn) {
	var buf []byte
	for j := range jobs {
		if c == nil {
			var err error
			c, err = proto.Dial(e.proxyAddr, 5*time.Second)
			if err != nil {
				e.record(res, j, 'E')
				c = nil
				continue
			}
		}
		_ = c.C.SetDeadline(time.Now().Add(30 * time.Second))
		var kind byte = 'E'
		var err error
		if j.req.Op == workload.Get {
			c.W.WriteString("G " + j.req.Key + " " + strconv.Itoa(j.req.Size) + "\n")
		} else {
			c.W.WriteString("S " + j.req.Key + " " + strconv.Itoa(j.req.Size) + "\n")
			c.W.Write(proto.Zero[:j.req.Size])
		}
		if err = c.Flush(); err == nil {
			var line string
			if line, err = c.ReadLine(); err == nil && len(line) > 0 {
				kind = line[0]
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
		e.record(res, j, kind)
	}
	if c != nil {
		c.Close()
	}
}

func (e *env) record(res *loadResult, j job, kind byte) {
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
	case 'E':
		s.err++
	}
	if kind != 'E' {
		s.done++
		s.hist.Record(uint64(lat))
	}
	s.mu.Unlock()
}

// ------------------------------------------------------------------- runs

type poll struct {
	t                                   int
	backendReq, backendMaxWait          float64
	proxyHits, proxyMiss, proxyCacheErr float64
}

func (e *env) generator(c config) (workload.Generator, []workload.Request) {
	salt := fmt.Sprintf("r%d:", c.rep)
	if c.workload == "trace" {
		rp := workload.NewReplay(e.trace, e.sizes, salt)
		// Pre-warm with the trace's keys ordered by frequency.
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
		return rp, keys
	}
	g := workload.NewSynthetic(int64(1000+c.rep), e.nkeys, c.alpha, e.readRatio, e.sizes, salt)
	keys := make([]workload.Request, e.nkeys)
	for i := range keys {
		keys[i] = g.Key(i)
	}
	return g, keys
}

func itemBytes(r workload.Request) int64 { return int64(len(r.Key) + r.Size + 48) }

// victims picks k distinct arbitrary members for rep (same for all schemes).
func victims(members []int, k, rep int, event string) []int {
	rng := rand.New(rand.NewSource(int64(7919*rep + len(event))))
	perm := rng.Perm(len(members))
	out := make([]int, 0, k)
	for _, i := range perm[:k] {
		out = append(out, members[i])
	}
	sort.Ints(out)
	return out
}

// remapFractions applies the membership change to a fresh router and returns
// the fraction of keys and of request mass whose server changed.
func remapFractions(scheme string, members []int, change func(router.Router) error, keys []workload.Request, weights []float64) (float64, float64) {
	r, err := router.New(scheme, members, router.Options{})
	if err != nil {
		return math.NaN(), math.NaN()
	}
	before := make([]int, len(keys))
	for i, k := range keys {
		before[i] = r.Lookup(k.H)
	}
	if err := change(r); err != nil {
		return math.NaN(), math.NaN()
	}
	moved, wmoved, wtotal := 0, 0.0, 0.0
	for i, k := range keys {
		w := 1.0
		if weights != nil {
			w = weights[i]
		}
		wtotal += w
		if r.Lookup(k.H) != before[i] {
			moved++
			wmoved += w
		}
	}
	return float64(moved) / float64(len(keys)), wmoved / wtotal
}

// run performs one configuration and returns false if the run was invalid.
func (e *env) run(c config, tsW, sumW *csv.Writer) bool {
	members := make([]int, c.n)
	for i := range members {
		members[i] = e.nodes[i].id
	}
	spare := e.nodes[c.n].id
	gen, warmKeys := e.generator(c)

	// Per-server capacity: cacheFrac of the whole data set, split evenly.
	var dataBytes int64
	for _, k := range warmKeys {
		dataBytes += itemBytes(k)
	}
	perServer := int64(e.cacheFrac * float64(dataBytes) / float64(c.n))
	for _, nd := range e.nodes {
		adminCall(nd.admin, "RECOVER")
		adminCall(nd.admin, "SVC 0")
		adminCall(nd.admin, fmt.Sprintf("CAP %d", perServer))
	}
	ids := make([]string, len(members))
	for i, m := range members {
		ids[i] = strconv.Itoa(m)
	}
	adminCall(e.membership, "EVENTS") // clear the event log
	resp := adminCall(e.membership, "RESET "+strings.Join(ids, ","))
	ver := strings.Fields(resp)[1]
	adminCall(e.proxyAdmin, "CONFIG "+c.scheme+" "+ver)
	conc0 := e.backendConc
	if e.backendConcWarm > 0 {
		conc0 = e.backendConcWarm
	}
	adminCall(e.backend, fmt.Sprintf("CONC %d", conc0))
	adminCall(e.backend, "MODE "+e.backendMode)
	e.waitBackendIdle()
	adminCall(e.backend, "RESETSTATS")

	// Pre-warm: store the most popular keys that fit, least popular first so
	// LRU recency follows popularity.
	var acc int64
	limit := int64(0.95 * e.cacheFrac * float64(dataBytes))
	cut := 0
	for cut < len(warmKeys) && acc+itemBytes(warmKeys[cut]) <= limit {
		acc += itemBytes(warmKeys[cut])
		cut++
	}
	var b strings.Builder
	fmt.Fprintf(&b, "WARM %d", cut)
	for i := cut - 1; i >= 0; i-- {
		fmt.Fprintf(&b, "\n%s %d", warmKeys[i].Key, warmKeys[i].Size)
	}
	adminCall(e.proxyAdmin, b.String())
	if e.cacheSvc > 0 {
		for _, nd := range e.nodes {
			adminCall(nd.admin, fmt.Sprintf("SVC %d", e.cacheSvc.Microseconds()))
		}
	}

	// Event bookkeeping.
	var evVictims []int
	switch c.event {
	case "leave", "crash":
		evVictims = victims(members, 1, c.rep, c.event)
	case "burst":
		evVictims = victims(members, e.burst, c.rep, c.event)
	}

	var polls []poll
	var pollMu sync.Mutex
	var eventTime time.Time
	var eventDone atomic.Bool
	onSecond := func(s int) {
		if s == 0 {
			if e.backendConcWarm > 0 {
				// Warm up with an ample store, measure with the configured one.
				adminCall(e.backend, fmt.Sprintf("CONC %d", e.backendConc))
			}
			adminCall(e.proxyAdmin, "RESETSTATS")
		}
		if s >= 0 && c.event != "none" && s == e.eventAt && !eventDone.Swap(true) {
			eventTime = time.Now()
			switch c.event {
			case "join":
				adminCall(e.byID[spare].admin, "JOIN")
			case "leave":
				adminCall(e.byID[evVictims[0]].admin, "LEAVE")
			case "crash", "burst":
				var wg sync.WaitGroup
				for _, v := range evVictims {
					wg.Add(1)
					go func(v int) { defer wg.Done(); adminCall(e.byID[v].admin, "CRASH") }(v)
				}
				wg.Wait()
			}
		}
		if s < -1 {
			return
		}
		bs := jsonCall(e.backend, "STATS")
		ps := jsonCall(e.proxyAdmin, "STATS")
		pollMu.Lock()
		polls = append(polls, poll{t: s, backendReq: num(bs, "requests"), backendMaxWait: num(bs, "max_waiting"),
			proxyHits: num(ps, "hits"), proxyMiss: num(ps, "misses"), proxyCacheErr: num(ps, "cache_errors")})
		pollMu.Unlock()
	}
	res := e.runLoad(gen, onSecond)
	// runLoad returns once every request has completed; take the closing
	// sample for the last second.
	onSecond(e.dur)
	final := jsonCall(e.proxyAdmin, "STATS")

	// A run is invalid if the host froze for more than maxStall (the load
	// generator could not issue requests), or if the failure detector removed
	// a server that the experiment did not crash (a false suspicion caused by
	// a host stall).
	e.logStall(c, res.maxLag)
	if res.maxLag > e.maxStall {
		log.Printf("%s: invalid run, host stall of %v", c.key(), res.maxLag)
		for _, v := range evVictims {
			adminCall(e.byID[v].admin, "RECOVER")
		}
		return false
	}
	victimSet := map[int]bool{}
	if c.event == "crash" || c.event == "burst" {
		for _, v := range evVictims {
			victimSet[v] = true
		}
	}
	evLog := adminCall(e.membership, "EVENTS")
	for _, ev := range strings.Split(strings.TrimPrefix(evLog, "O "), ";") {
		f := strings.Fields(ev)
		if len(f) < 4 || f[2] != "fail" {
			continue
		}
		for _, x := range strings.Fields(strings.Trim(strings.Join(f[3:], " "), "[]")) {
			id, _ := strconv.Atoi(x)
			if !victimSet[id] {
				log.Printf("%s: invalid run, false failure of server %d (%s)", c.key(), id, ev)
				for _, v := range evVictims {
					adminCall(e.byID[v].admin, "RECOVER")
				}
				return false
			}
		}
	}

	// Backend rate per second from cumulative counters.
	sort.Slice(polls, func(i, j int) bool { return polls[i].t < polls[j].t })
	backendRate := map[int]float64{}
	backendWait := map[int]float64{}
	cacheErr := map[int]float64{}
	for i := 1; i < len(polls); i++ {
		if polls[i].t <= 0 {
			continue
		}
		backendRate[polls[i].t-1] = polls[i].backendReq - polls[i-1].backendReq
		backendWait[polls[i].t-1] = polls[i].backendMaxWait
		cacheErr[polls[i].t-1] = polls[i].proxyCacheErr - polls[i-1].proxyCacheErr
	}

	// A run is also invalid if a host stall made healthy cache servers time
	// out for more than 1% of the requests outside the injected event.
	window0 := e.dur
	if c.event != "none" {
		window0 = e.eventAt
	}
	var sent0, cerr0 float64
	for i := 0; i < window0; i++ {
		sent0 += float64(res.secs[i].sent)
		cerr0 += cacheErr[i]
	}
	// A backlog left over from the warm-up shows up as client-side queueing.
	p50s := make([]float64, 0, window0)
	for i := 0; i < window0; i++ {
		p50s = append(p50s, res.secs[i].hist.Quantile(0.5))
	}
	if med := stats.Percentile(p50s, 0.5); med > 50000 {
		log.Printf("%s: invalid run, median p50 of %.0f us before any event", c.key(), med)
		for _, v := range evVictims {
			adminCall(e.byID[v].admin, "RECOVER")
		}
		return false
	}
	for i := 0; i < window0; i++ {
		if backendWait[i] > 1000 {
			log.Printf("%s: invalid run, %0.f requests queued at the backing store before any event", c.key(), backendWait[i])
			for _, v := range evVictims {
				adminCall(e.byID[v].admin, "RECOVER")
			}
			return false
		}
	}
	if sent0 > 0 && cerr0 > e.maxCacheErr*sent0 {
		log.Printf("%s: invalid run, %.0f cache timeouts in %.0f requests before any event", c.key(), cerr0, sent0)
		for _, v := range evVictims {
			adminCall(e.byID[v].admin, "RECOVER")
		}
		return false
	}

	// Detection / view-change latency relative to the event.
	detectMs := math.NaN()
	if !eventTime.IsZero() {
		if evs, ok := final["view_events"].([]any); ok {
			for _, ev := range evs {
				f := strings.Fields(ev.(string))
				ms, _ := strconv.ParseInt(f[0], 10, 64)
				if t := time.UnixMilli(ms); t.After(eventTime.Add(-50 * time.Millisecond)) {
					detectMs = float64(t.Sub(eventTime).Milliseconds())
					break
				}
			}
		}
	}

	all := stats.NewHist()
	var done, hits, miss, errs int64
	for i, s := range res.secs[:e.dur] {
		hr := 0.0
		if s.hits+s.miss > 0 {
			hr = float64(s.hits) / float64(s.hits+s.miss)
		}
		_ = tsW.Write([]string{c.exp, c.scheme, c.workload, f(c.alpha), strconv.Itoa(c.n), c.event, strconv.Itoa(c.rep),
			strconv.Itoa(i), i64(s.sent), i64(s.done), i64(s.hits), i64(s.miss), i64(s.err), f(hr),
			f(s.hist.Quantile(0.5)), f(s.hist.Quantile(0.99)), f(s.hist.Quantile(0.999)),
			f(backendRate[i]), f(backendWait[i]), f(cacheErr[i])})
		if c.event == "none" || i < e.eventAt {
			all.Merge(s.hist)
			done += s.done
			hits += s.hits
			miss += s.miss
			errs += s.err
		}
	}
	tsW.Flush()

	// Request balance across servers as seen by the proxy.
	var loads []float64
	if per, ok := final["per_server"].(map[string]any); ok {
		for _, id := range members {
			v, _ := per[strconv.Itoa(id)].(float64)
			loads = append(loads, v)
		}
	}
	window := e.dur
	if c.event != "none" {
		window = e.eventAt
	}
	var bsum float64
	for i := 0; i < window; i++ {
		bsum += backendRate[i]
	}

	// Exact remapped fractions for the event.
	remapK, remapW := math.NaN(), math.NaN()
	var weights []float64
	keys := warmKeys
	if c.workload != "trace" {
		weights = workload.ZipfPMF(e.nkeys, c.alpha)
	}
	switch c.event {
	case "join":
		remapK, remapW = remapFractions(c.scheme, members, func(r router.Router) error { return r.Add(spare) }, keys, weights)
	case "leave", "crash", "burst":
		remapK, remapW = remapFractions(c.scheme, members, func(r router.Router) error {
			for _, v := range evVictims {
				if err := r.Remove(v); err != nil {
					return err
				}
			}
			return nil
		}, keys, weights)
	}
	hr := 0.0
	if hits+miss > 0 {
		hr = float64(hits) / float64(hits+miss)
	}
	_ = sumW.Write([]string{c.exp, c.scheme, c.workload, f(c.alpha), strconv.Itoa(c.n), c.event, strconv.Itoa(c.rep),
		f(float64(done) / float64(window)), f(hr), f(all.Quantile(0.5)), f(all.Quantile(0.99)), f(all.Quantile(0.999)),
		f(bsum / float64(window)), i64(errs), f(stats.MaxOverMean(loads)), f(stats.CoV(loads)),
		f(remapK), f(remapW), f(detectMs), strings.Trim(fmt.Sprint(evVictims), "[]")})
	sumW.Flush()
	log.Printf("%-40s thr=%.0f hr=%.3f p99=%.0fus backend=%.0f/s max/mean=%.3f remap=%.4f detect=%.0fms",
		c.key(), float64(done)/float64(window), hr, all.Quantile(0.99), bsum/float64(window), stats.MaxOverMean(loads), remapK, detectMs)

	// Restore crashed servers for the next run.
	for _, v := range evVictims {
		adminCall(e.byID[v].admin, "RECOVER")
	}
	return true
}

func (e *env) logStall(c config, lag time.Duration) {
	path := filepath.Join(e.outDir, "stalls.csv")
	fh, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer fh.Close()
	if st, _ := fh.Stat(); st.Size() == 0 {
		fmt.Fprintln(fh, "key,time,max_lag_ms")
	}
	fmt.Fprintf(fh, "%s,%s,%d\n", c.key(), time.Now().UTC().Format(time.RFC3339), lag.Milliseconds())
}

// calibrate saturates the backing store with conns closed-loop clients for
// d and prints its measured throughput at each concurrency setting.
func (e *env) calibrate(concs []int, conns int, d time.Duration) {
	adminCall(e.backend, "MODE "+e.backendMode)
	for _, conc := range concs {
		adminCall(e.backend, fmt.Sprintf("CONC %d", conc))
		var done atomic.Int64
		t0 := time.Now()
		stop := t0.Add(d)
		var wg sync.WaitGroup
		for i := 0; i < conns; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				c, err := proto.Dial(e.backend, 5*time.Second)
				if err != nil {
					return
				}
				defer c.Close()
				var buf []byte
				for time.Now().Before(stop) {
					c.W.WriteString("G calib 100\n")
					if c.Flush() != nil {
						return
					}
					line, err := c.ReadLine()
					if err != nil {
						return
					}
					n, _ := proto.ParseLen(line)
					if buf, err = c.ReadPayload(n, buf); err != nil {
						return
					}
					done.Add(1)
				}
			}()
		}
		wg.Wait()
		log.Printf("calibrate: mode %s concurrency %d -> %.0f req/s (nominal %.0f)", e.backendMode, conc,
			float64(done.Load())/time.Since(t0).Seconds(), float64(conc)/0.005)
	}
	adminCall(e.backend, "CONC 32")
	adminCall(e.backend, "MODE sleep")
}

// waitBackendIdle blocks until the backing store has no queued or running
// requests, so a run never starts on another run's backlog.
func (e *env) waitBackendIdle() {
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) {
		m := jsonCall(e.backend, "STATS")
		if num(m, "waiting") == 0 && num(m, "busy") == 0 {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	log.Printf("warning: backing store still busy after 2 minutes")
}

func f(x float64) string { return strconv.FormatFloat(x, 'g', 6, 64) }
func i64(x int64) string { return strconv.FormatInt(x, 10) }

func openCSV(path string, header []string) (*csv.Writer, map[string]bool) {
	done := map[string]bool{}
	if fh, err := os.Open(path); err == nil {
		rows, _ := csv.NewReader(fh).ReadAll()
		fh.Close()
		for _, r := range rows[1:] {
			if len(r) >= 7 {
				a, _ := strconv.ParseFloat(r[3], 64)
				n, _ := strconv.Atoi(r[4])
				rep, _ := strconv.Atoi(r[6])
				done[config{exp: r[0], scheme: r[1], workload: r[2], alpha: a, n: n, event: r[5], rep: rep}.key()] = true
			}
		}
	}
	fh, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	must(err)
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
	exp := flag.String("exp", "e2", "experiment label: e2 (steady state) or e3 (churn)")
	schemes := flag.String("schemes", "modulo,ring-v100,hrw,maglev,anchor-a64,dx-a64,memento,chbl-e0.25,rjch-e0.25,lrh-c4", "schemes")
	alphas := flag.String("alphas", "0.99", "Zipf exponents")
	ns := flag.String("ns", "16", "cache tier sizes")
	events := flag.String("events", "none", "events: none,join,leave,crash,burst")
	reps := flag.Int("reps", 5, "repetitions")
	wl := flag.String("workload", "zipf", "zipf or trace")
	tracePath := flag.String("trace", "data/twitter/cluster34.sample.csv", "trace sample for -workload trace")
	sizesPath := flag.String("sizes", "data/value_sizes_cluster34.txt", "value-size distribution")
	e := &env{}
	flag.StringVar(&e.proxyAddr, "proxy", "127.0.0.1:9000", "proxy client address")
	flag.StringVar(&e.proxyAdmin, "proxy-admin", "127.0.0.1:9001", "proxy admin address")
	flag.StringVar(&e.membership, "membership", "127.0.0.1:9100", "membership service")
	flag.StringVar(&e.backend, "backend", "127.0.0.1:9200", "backing store")
	flag.Float64Var(&e.rate, "rate", 8000, "offered load (requests/s)")
	flag.IntVar(&e.warm, "warm", 6, "unrecorded warm-up seconds")
	flag.Float64Var(&e.warmMult, "warm-mult", 2, "offered-load multiplier during warm-up")
	flag.IntVar(&e.dur, "dur", 20, "measured seconds")
	flag.IntVar(&e.eventAt, "event-at", 10, "second at which the membership event happens")
	flag.IntVar(&e.nkeys, "keys", 100000, "key-space size")
	flag.Float64Var(&e.cacheFrac, "cache-frac", 0.25, "total cache size as a fraction of the data set bytes")
	flag.Float64Var(&e.readRatio, "read", 0.94, "read ratio (Twitter cluster 34 sample: 0.944)")
	flag.IntVar(&e.workers, "workers", 512, "load-generator connections")
	flag.IntVar(&e.burst, "burst", 3, "servers crashed in a burst")
	flag.StringVar(&e.outDir, "out", "results", "output directory")
	flag.DurationVar(&e.maxStall, "max-stall", time.Second, "retry runs whose load generator stalled longer than this")
	calib := flag.String("calibrate", "", "measure backing-store throughput at these concurrencies and exit")
	flag.IntVar(&e.backendConc, "backend-conc", 32, "backing-store concurrency for every run (capacity = conc / service time)")
	flag.IntVar(&e.backendConcWarm, "backend-conc-warm", 0, "backing-store concurrency during the warm-up (0 = same as -backend-conc)")
	flag.StringVar(&e.backendMode, "backend-mode", "sleep", "backing-store queue: sleep (slot held while sleeping) or vt (exact capacity)")
	flag.DurationVar(&e.cacheSvc, "cache-svc", 0, "per-request service time of each cache server (0 = unlimited)")
	flag.Float64Var(&e.maxCacheErr, "max-cache-err", 0.01, "retry runs whose healthy-server timeout share exceeds this")
	flag.Parse()

	if *calib != "" {
		var cs []int
		for _, x := range splitList(*calib) {
			n, _ := strconv.Atoi(x)
			cs = append(cs, n)
		}
		e.calibrate(cs, 400, 6*time.Second)
		return
	}
	var err error
	if e.sizes, err = workload.LoadSizes(*sizesPath); err != nil {
		log.Printf("value sizes: %v; using 100 bytes", err)
		e.sizes = workload.FixedSizes(100)
	}
	if *wl == "trace" {
		e.trace, err = workload.ReadTrace(*tracePath, 0)
		must(err)
	}
	maxN := 0
	var nList []int
	for _, s := range splitList(*ns) {
		n, _ := strconv.Atoi(s)
		nList = append(nList, n)
		if n > maxN {
			maxN = n
		}
	}
	e.discover(maxN + 1)
	must(os.MkdirAll(e.outDir, 0o755))
	tsW, _ := openCSV(filepath.Join(e.outDir, *exp+"_timeseries.csv"), []string{"exp", "scheme", "workload", "alpha", "n", "event", "rep",
		"t", "sent", "done", "hits", "misses", "errors", "hit_ratio", "p50_us", "p99_us", "p999_us", "backend_rps", "backend_max_wait", "cache_errors"})
	sumW, done := openCSV(filepath.Join(e.outDir, *exp+"_summary.csv"), []string{"exp", "scheme", "workload", "alpha", "n", "event", "rep",
		"throughput", "hit_ratio", "p50_us", "p99_us", "p999_us", "backend_rps", "errors", "req_max_mean", "req_cov",
		"remap_keys", "remap_weighted", "detect_ms", "victims"})

	var plan []config
	for _, ev := range splitList(*events) {
		for _, as := range splitList(*alphas) {
			a, _ := strconv.ParseFloat(as, 64)
			for _, n := range nList {
				for rep := 0; rep < *reps; rep++ {
					for _, sc := range splitList(*schemes) {
						plan = append(plan, config{exp: *exp, scheme: sc, workload: *wl, alpha: a, n: n, event: ev, rep: rep})
					}
				}
			}
		}
	}
	for i, c := range plan {
		if done[c.key()] {
			continue
		}
		for attempt := 1; ; attempt++ {
			log.Printf("[%d/%d] %s (attempt %d)", i+1, len(plan), c.key(), attempt)
			if e.run(c, tsW, sumW) || attempt == 5 {
				break
			}
			time.Sleep(2 * time.Second)
		}
	}
}
