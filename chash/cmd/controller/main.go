// Command controller runs the control loop of the selective cache router.
// Every period it
//
//  1. pulls each proxy's sketch delta, top-K list and per-server counters
//     (operations, reads, hits, bypassed reads);
//  2. merges the deltas into a decayed count-min sketch (time constant tau)
//     and estimates the read and write rates of the heavy hitters;
//  3. estimates each server's demand (its measured operations plus the
//     operations its shed reads would have cost) and the base demand without
//     the current replicas;
//  4. computes a replica plan with policy.Online (greedy + water-filling +
//     cheapest prefix), adopting it only if it changes replica sets and is
//     predicted to be clearly cheaper than the current plan;
//  5. moves each server's shedding threshold by feedback on its measured
//     load (raise while above ShedCap*mu, lower once comfortably below);
//  6. pushes the plan (and, every few periods, the merged sketch) to proxies.
//
// Modes: off, shedonly, sel, sel-noshed, sel-noprefix, pegasus, fixed
// (a plan supplied by the offline oracle, with optional shedding).
package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"math"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"chash/internal/policy"
	"chash/internal/proto"
	"chash/internal/shadow"
	"chash/internal/sketch"
	"chash/router"
)

type keyStat struct {
	writes   float64 // EWMA writes/s
	lastSeen time.Time
}

type ctl struct {
	adaptMu    sync.Mutex
	adaptStop  chan struct{}
	adaptLog   []string // changes of the write action, with seconds since the start
	adaptUse   [shadow.NumActions]time.Duration
	mu         sync.Mutex
	proxies    []string
	mode       string
	o          policy.Online
	period     time.Duration
	tau        float64
	width      int
	ratesEvery int
	replicaTTL time.Duration

	rates   *sketch.Rates
	r       router.Router
	members []int
	viewVer int
	load    map[int]float64 // EWMA measured operations/s
	demand  map[int]float64 // EWMA operations/s including shed reads
	gets    map[int]float64
	hits    map[int]float64
	keys    map[uint64]*keyStat
	plan    map[uint64]*policy.Assignment
	fixed   map[uint64]*policy.Assignment
	retired map[uint64]map[int]time.Time
	// addedAt records when a server joined a key's replica set. A new replica
	// is published write-only (in Retired) for planGrace before readers may
	// use it, so that every proxy invalidates it before any proxy fills it.
	addedAt map[uint64]map[int]time.Time
	// quietUntil: after a start or a reset the controller has forgotten which
	// servers may still hold replica copies (the retired sets). Until every
	// such copy has expired (replicaTTL + planGrace), replicas are published
	// write-only. MODE ... cold=1 clears it when every cache was just emptied.
	quietUntil time.Time
	// updWmax: in CoLA, a hot key is updated in place only while it has at
	// most updWmax writes/s; more frequently written keys are invalidated.
	// An in-place update costs two sequential round trips per copy and
	// conflicts with concurrent writers of the same key, so for keys written
	// this often it adds load where a delete would not. 0 disables the limit.
	updWmax float64
	// allUntil: for planGrace after a start or reset, plans tell writers to
	// maintain every server, because proxies that have not yet received the
	// new plan may still read replicas of the forgotten plan.
	allUntil       time.Time
	theta          map[int]float32
	over           map[int]int // consecutive periods above the shedding cap
	under          map[int]int // consecutive periods below the release level
	nofill         map[int]bool
	upd, byp       map[uint64]bool
	tailAge        map[int]float64 // EWMA LRU tail age per server (s)
	pkChoice       map[uint64]policy.Choice
	fixedT         map[uint64]string // pkfixed: treatment per key (N, D, U, R)
	pkMix          map[string]int
	adm            map[int]float32
	admK           float64
	fillTime       float64
	membershipAddr string
	ver            int
	tick           int
	lastCost       float64
	adopted        int
	errs           int
}

func (c *ctl) resetLocked() {
	c.rates = sketch.NewRates(max(c.width, 1))
	c.load, c.demand, c.gets, c.hits = map[int]float64{}, map[int]float64{}, map[int]float64{}, map[int]float64{}
	c.keys = map[uint64]*keyStat{}
	c.plan = map[uint64]*policy.Assignment{}
	c.retired = map[uint64]map[int]time.Time{}
	c.addedAt = map[uint64]map[int]time.Time{}
	c.theta = map[int]float32{}
	c.over, c.under, c.nofill = map[int]int{}, map[int]int{}, map[int]bool{}
	c.upd, c.byp = map[uint64]bool{}, map[uint64]bool{}
	c.tailAge, c.adm = map[int]float64{}, map[int]float32{}
	c.pkChoice, c.pkMix = map[uint64]policy.Choice{}, map[string]int{}
	c.tick, c.lastCost, c.adopted = 0, 0, 0
	c.quietUntil = time.Now().Add(c.replicaTTL + planGrace + leaseBound)
	c.allUntil = time.Now().Add(planGrace)
}

// ------------------------------------------------------------ membership

func (c *ctl) applyView(line string) {
	f := strings.Fields(line)
	if len(f) < 2 || f[0] != "VIEW" {
		return
	}
	ver, _ := strconv.Atoi(f[1])
	view := map[int]bool{}
	for _, m := range f[2:] {
		id, _ := strconv.Atoi(strings.SplitN(m, "=", 2)[0])
		view[id] = true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.r == nil {
		ids := make([]int, 0, len(view))
		for id := range view {
			ids = append(ids, id)
		}
		r, err := router.New("memento", ids, router.Options{})
		if err != nil {
			log.Print(err)
			return
		}
		c.r = r
	} else {
		cur := map[int]bool{}
		var added []int
		for _, id := range c.r.Servers() {
			cur[id] = true
			if !view[id] {
				_ = c.r.Remove(id)
			}
		}
		for id := range view {
			if !cur[id] {
				added = append(added, id)
			}
		}
		sort.Ints(added)
		for _, id := range added {
			_ = c.r.Add(id)
		}
	}
	c.members = c.r.Servers()
	c.viewVer = ver
}

func (c *ctl) subscribe(addr string) {
	for {
		pc, err := proto.Dial(addr, time.Second)
		if err != nil {
			time.Sleep(200 * time.Millisecond)
			continue
		}
		if pc.WriteLine("SUB") == nil && pc.Flush() == nil {
			for {
				line, err := pc.ReadLine()
				if err != nil {
					break
				}
				c.applyView(line)
			}
		}
		pc.Close()
		time.Sleep(100 * time.Millisecond)
	}
}

// ------------------------------------------------------------ proxy I/O

type frame struct {
	sparse []byte
	items  []sketch.Item
	ops    map[string][4]int64
}

func pullSketch(addr string) (*frame, error) {
	pc, err := proto.Dial(addr, time.Second)
	if err != nil {
		return nil, err
	}
	defer pc.Close()
	_ = pc.C.SetDeadline(time.Now().Add(3 * time.Second))
	if err := pc.WriteLine("SKETCH"); err != nil {
		return nil, err
	}
	if err := pc.Flush(); err != nil {
		return nil, err
	}
	line, err := pc.ReadLine()
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(line, "B ") {
		return nil, fmt.Errorf("sketch: %q", line)
	}
	n, _ := strconv.Atoi(line[2:])
	b, err := pc.ReadPayload(n, nil)
	if err != nil {
		return nil, err
	}
	var parts [3][]byte
	for i := range parts {
		if len(b) < 4 {
			return nil, errors.New("short frame")
		}
		l := int(binary.LittleEndian.Uint32(b))
		if len(b) < 4+l {
			return nil, errors.New("short frame part")
		}
		parts[i], b = b[4:4+l], b[4+l:]
	}
	fr := &frame{sparse: parts[0]}
	if fr.items, err = sketch.DecodeItems(parts[1]); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(parts[2], &fr.ops); err != nil {
		return nil, err
	}
	return fr, nil
}

func push(addr, cmd string, payload []byte) error {
	pc, err := proto.Dial(addr, time.Second)
	if err != nil {
		return err
	}
	defer pc.Close()
	_ = pc.C.SetDeadline(time.Now().Add(5 * time.Second))
	pc.W.WriteString(cmd + " " + strconv.Itoa(len(payload)) + "\n")
	pc.W.Write(payload)
	if err := pc.Flush(); err != nil {
		return err
	}
	resp, err := pc.ReadLine()
	if err != nil {
		return err
	}
	if resp != "O" {
		return fmt.Errorf("%s: %s", cmd, resp)
	}
	return nil
}

// ------------------------------------------------------------ control loop

type wirePlan struct {
	Ver     int                `json:"ver"`
	Hot     map[string]wireHot `json:"hot"`
	Retired map[string][]int   `json:"retired"`
	Theta   map[string]float32 `json:"theta"`
	Adm     map[string]float32 `json:"adm,omitempty"`
	Upd     []string           `json:"upd,omitempty"`
	Byp     []string           `json:"byp,omitempty"`
	NoFill  []int              `json:"nofill,omitempty"`
	All     bool               `json:"all,omitempty"` // writers maintain every server (after a controller start or reset)
}

type wireHot struct {
	S []int     `json:"s"`
	W []float64 `json:"w"`
}

func ewma(m map[int]float64, s int, x float64) {
	if old, ok := m[s]; ok {
		m[s] = 0.5*old + 0.5*x
	} else {
		m[s] = x
	}
}

func (c *ctl) candidates(h uint64) []int {
	home := c.r.Lookup(h)
	out := []int{home}
	for _, s := range policy.Candidates(h, c.members) {
		if s != home {
			out = append(out, s)
		}
	}
	return out
}

func (c *ctl) step() {
	c.mu.Lock()
	proxies, mode := c.proxies, c.mode
	c.mu.Unlock()
	if mode == "off" || len(proxies) == 0 {
		return
	}
	frames := make([]*frame, len(proxies))
	var wg sync.WaitGroup
	for i, a := range proxies {
		wg.Add(1)
		go func(i int, a string) {
			defer wg.Done()
			fr, err := pullSketch(a)
			if err != nil {
				log.Printf("sketch %s: %v", a, err)
				return
			}
			frames[i] = fr
		}(i, a)
	}
	wg.Wait()

	c.mu.Lock()
	if c.r == nil || len(c.members) == 0 {
		c.mu.Unlock()
		return
	}
	per := c.period.Seconds()
	f := float32(math.Exp(-per / c.tau))
	c.rates.Scale(f)
	ops := map[int][4]float64{}
	writes := map[uint64]float64{}
	for _, fr := range frames {
		if fr == nil {
			c.errs++
			continue
		}
		if err := c.rates.AddSparse(fr.sparse); err != nil {
			log.Print(err)
		}
		for k, v := range fr.ops {
			id, _ := strconv.Atoi(k)
			x := ops[id]
			for i := range x {
				x[i] += float64(v[i])
			}
			ops[id] = x
		}
		for _, it := range fr.items {
			writes[it.H] += float64(it.Writes)
			if ks := c.keys[it.H]; ks == nil {
				c.keys[it.H] = &keyStat{}
			}
		}
	}
	now := time.Now()
	for _, s := range c.members {
		x := ops[s]
		ewma(c.load, s, x[0]/per)
		ewma(c.gets, s, x[1]/per)
		ewma(c.hits, s, x[2]/per)
		h := 0.0
		if c.gets[s] > 0 {
			h = c.hits[s] / c.gets[s]
		}
		ewma(c.demand, s, (x[0]+x[3]*(2-h))/per)
	}
	hit := map[int]float64{}
	for _, s := range c.members {
		if c.gets[s] > 0 {
			hit[s] = c.hits[s] / c.gets[s]
		}
	}
	for h, ks := range c.keys {
		ks.writes = 0.7*ks.writes + 0.3*writes[h]/per
		if _, seen := writes[h]; seen {
			ks.lastSeen = now
		}
		if _, inPlan := c.plan[h]; !inPlan && now.Sub(ks.lastSeen) > 30*time.Second {
			delete(c.keys, h)
		}
	}
	rateOf := func(h uint64) (float64, float64) {
		total := float64(c.rates.Estimate(h)) * (1 - float64(f)) / per
		w := 0.0
		if ks := c.keys[h]; ks != nil {
			w = math.Min(ks.writes, total)
		}
		return total - w, w
	}

	// Base demand without the current replicas.
	base := map[int]float64{}
	for _, s := range c.members {
		base[s] = c.demand[s]
	}
	inMembers := map[int]bool{}
	for _, s := range c.members {
		inMembers[s] = true
	}
	for h, a := range c.plan {
		reads, w := rateOf(h)
		tot := 0.0
		for _, r := range a.Reads {
			tot += r
		}
		for i, s := range a.Servers {
			if !inMembers[s] {
				continue
			}
			share := 1 / float64(len(a.Servers))
			if tot > 0 {
				share = a.Reads[i] / tot
			}
			base[s] -= share * reads
			if i > 0 {
				base[s] -= 2 * w
			}
		}
		if home := c.r.Lookup(h); inMembers[home] {
			base[home] += reads
		}
	}
	for s := range base {
		base[s] = math.Max(0, base[s])
	}

	// Hot-key candidates: the 64 hottest keys per server (Pegasus: n log n overall).
	var hot []policy.HotKey
	for h := range c.keys {
		reads, w := rateOf(h)
		if reads <= 0 {
			continue
		}
		hot = append(hot, policy.HotKey{H: h, Cands: c.candidates(h), Reads: reads, Writes: w})
	}
	sort.Slice(hot, func(i, j int) bool {
		return hot[i].Reads > hot[j].Reads || (hot[i].Reads == hot[j].Reads && hot[i].H < hot[j].H)
	})
	// sel2: write-dominated hot keys are not cached at all; the other hot keys
	// (and every replicated key) update their copies in place on writes.
	c.upd, c.byp = map[uint64]bool{}, map[uint64]bool{}
	if v2(mode) || mode == "updonly" || mode == "updshed" {
		kept := hot[:0]
		for _, k := range hot {
			if v2(mode) && k.Reads < k.Writes && k.Reads+k.Writes > 5 {
				c.byp[k.H] = true
				continue
			}
			kept = append(kept, k)
		}
		hot = kept
	}
	limit := 64 * len(c.members)
	if len(hot) > limit {
		hot = hot[:limit]
	}
	// In-place updates cover the same hot set (64 keys per server) in every
	// mode that uses them, including the strengthened Pegasus baseline.
	if v2(mode) || mode == "updonly" || mode == "updshed" || mode == "pegasus-upd" || mode == "cola" {
		c.upd = updateKeys(mode, hot, c.updWmax)
	}
	if mode == "pegasus" || mode == "pegasus-upd" || mode == "cola" {
		// Pegasus replicates the n log n hottest keys.
		if pl := int(float64(len(c.members)) * math.Log2(float64(len(c.members)))); len(hot) > pl {
			hot = hot[:pl]
		}
	}

	// Per-key treatment (pk): choose N, D, U or R_m for every tracked key
	// from the cost model, against measured loads and LRU tail ages.
	var pkPlan map[uint64]*policy.Assignment
	if mode == "pk" {
		c.mu.Unlock()
		ages := c.tailAges()
		c.mu.Lock()
		for s, a := range ages {
			if old, ok := c.tailAge[s]; ok && a > 0 && old > 0 {
				c.tailAge[s] = 0.7*old + 0.3*a
			} else {
				c.tailAge[s] = a
			}
		}
		srv := map[int]policy.PKServer{}
		for _, s := range c.members {
			T := c.tailAge[s]
			if T <= 0 {
				T = math.Inf(1)
			}
			srv[s] = policy.PKServer{T: T, Hit: hit[s]}
		}
		pk := &policy.PK{Mu: c.o.Mu, ShedCap: c.o.ShedCap, Timeout: c.o.Timeout, FillTime: c.fillTime,
			MaxCopies: 8, Hyst: 2, Servers: srv}
		var keys []policy.PKKey
		for h := range c.keys {
			r, w := rateOf(h)
			if r+w <= 0.5 {
				continue
			}
			keys = append(keys, policy.PKKey{H: h, Cands: c.candidates(h), R: r, W: w})
		}
		sort.Slice(keys, func(i, j int) bool {
			if a, b := keys[i].R+keys[i].W, keys[j].R+keys[j].W; a != b {
				return a > b
			}
			return keys[i].H < keys[j].H
		})
		if lim := 64 * len(c.members); len(keys) > lim {
			keys = keys[:lim]
		}
		// Base load: measured demand minus the modelled load of the decision
		// keys under their current treatment.
		pkBase := map[int]float64{}
		for _, s := range c.members {
			pkBase[s] = c.demand[s]
		}
		for i := range keys {
			ch, ok := c.pkChoice[keys[i].H]
			if !ok {
				ch = policy.Choice{T: policy.TreatD, M: 1}
			}
			_, ops := pk.Cost(&keys[i], ch, nil, nil)
			for _, x := range ops {
				pkBase[x.S] -= x.Ops
			}
		}
		for s := range pkBase {
			pkBase[s] = math.Max(0, pkBase[s])
		}
		res := pk.Plan(pkBase, keys, c.pkChoice)
		c.pkChoice = res.Choice
		pkPlan = map[uint64]*policy.Assignment{}
		c.pkMix = map[string]int{}
		cands := map[uint64][]int{}
		for i := range keys {
			cands[keys[i].H] = keys[i].Cands
		}
		for h, ch := range res.Choice {
			c.pkMix[ch.T.String()]++
			switch ch.T {
			case policy.TreatN:
				c.byp[h] = true
			case policy.TreatU:
				c.upd[h] = true
			case policy.TreatR:
				c.upd[h] = true
				pkPlan[h] = &policy.Assignment{H: h, Servers: append([]int(nil), cands[h][:ch.M]...), Reads: res.Reads[h]}
			}
		}
		c.lastCost = res.DB
	}
	if mode == "pkfixed" {
		c.pkMix = map[string]int{}
		for h, t := range c.fixedT {
			c.pkMix[t]++
			switch t {
			case "N":
				c.byp[h] = true
			case "U", "R":
				c.upd[h] = true
			}
		}
	}

	o := c.o
	newPlan := c.plan
	switch mode {
	case "sel", "sel-noshed", "sel-noprefix", "pegasus", "sel2", "sel3", "sel2s", "pegasus-upd", "cola":
		o.Shed = mode == "sel" || mode == "sel-noprefix" || v2(mode) || mode == "cola"
		o.Prefix = mode != "sel-noprefix"
		o.Balance = mode == "pegasus" || mode == "pegasus-upd" || mode == "cola"
		o.UpdateMode = v2(mode) || mode == "pegasus-upd" || mode == "cola"
		cand, _, cost := o.Plan(base, hit, hot)
		// Cost of keeping the current replica sets (re-water-filled).
		cur := map[uint64]*policy.Assignment{}
		curLoads := map[int]float64{}
		for s, l := range base {
			curLoads[s] = l
		}
		for _, k := range hot {
			a := c.plan[k.H]
			if a == nil {
				continue
			}
			na := &policy.Assignment{H: k.H, Servers: []int{k.Cands[0]}, Reads: []float64{k.Reads}}
			for _, s := range a.Servers[1:] {
				if inMembers[s] && s != k.Cands[0] {
					na.Servers = append(na.Servers, s)
					na.Reads = append(na.Reads, 0)
				}
			}
			if len(na.Servers) < 2 {
				continue
			}
			curLoads[k.Cands[0]] -= k.Reads
			for _, s := range na.Servers[1:] {
				curLoads[s] += 2 * k.Writes
			}
			policy.WaterFill(curLoads, na, k.Reads)
			cur[na.H] = na
		}
		wr := map[uint64]float64{}
		for _, k := range hot {
			wr[k.H] = k.Writes
		}
		curCost := o.Cost(curLoads, hit)
		if !o.UpdateMode {
			curCost += policy.ReplicaCost(cur, wr)
		}
		// Replica-set changes are damped: a new replica is write-only for
		// planGrace, so CoLA's (pegasus*) plans switch sets only for a 10% gain.
		gain := 0.97
		if mode == "pegasus" || mode == "pegasus-upd" || mode == "cola" {
			gain = 0.9
		}
		if sameSets(cand, cur) || cost < gain*curCost || (len(cur) == 0 && len(cand) > 0 && cost < curCost) {
			newPlan = cand
			c.lastCost = cost
			if !sameSets(cand, cur) {
				c.adopted++
			}
		} else {
			newPlan = cur
			c.lastCost = curCost
		}
	case "fixed", "pkfixed":
		newPlan = c.fixed
	case "pk":
		newPlan = pkPlan
	default: // shedonly, updonly
		newPlan = map[uint64]*policy.Assignment{}
	}
	// Retire replicas that left the plan (their copies expire after replicaTTL).
	for h, a := range c.plan {
		na := newPlan[h]
		for _, s := range a.Servers[1:] {
			keep := false
			if na != nil {
				for _, x := range na.Servers {
					keep = keep || x == s
				}
			}
			if !keep {
				if c.retired[h] == nil {
					c.retired[h] = map[int]time.Time{}
				}
				c.retired[h][s] = now.Add(c.replicaTTL + planGrace + leaseBound)
			}
		}
	}
	for h, a := range newPlan {
		m := c.addedAt[h]
		if m == nil {
			m = map[int]time.Time{}
			c.addedAt[h] = m
		}
		in := map[int]bool{}
		for _, s := range a.Servers[1:] {
			in[s] = true
			if _, ok := m[s]; !ok {
				m[s] = now
			}
		}
		for s := range m {
			if !in[s] {
				delete(m, s)
			}
		}
	}
	for h := range c.addedAt {
		if newPlan[h] == nil {
			delete(c.addedAt, h)
		}
	}
	for h, m := range c.retired {
		for s, t := range m {
			if now.After(t) {
				delete(m, s)
			}
		}
		if len(m) == 0 {
			delete(c.retired, h)
		}
	}
	c.plan = newPlan

	// Shedding thresholds by load feedback: raise only after the server has
	// stayed above the cap for 3 periods (sustained overload, not noise).
	shed := sheds(mode)
	admit := mode == "sel3" || mode == "admonly"
	const theta0 = 1.0
	if shed {
		capL := o.ShedCap * o.Mu
		for _, s := range c.members {
			L, t := c.load[s], c.theta[s]
			if L > capL {
				c.over[s]++
			} else {
				c.over[s] = 0
			}
			if twoStage(mode) {
				// Escalation: first stop filling on misses (no extra database
				// reads), then shed cold keys; release in the reverse order.
				if L < capL-0.05*o.Mu {
					c.under[s]++
				} else {
					c.under[s] = 0
				}
				if L > capL && c.over[s] >= 3 && !c.nofill[s] {
					c.nofill[s] = true
					c.over[s] = 0
					continue
				}
				if t == 0 && c.nofill[s] && c.under[s] >= 5 {
					c.nofill[s] = false
				}
				if !c.nofill[s] {
					c.theta[s] = 0
					continue
				}
			}
			t = nextTheta(mode, L, capL, c.over[s], t, o.Mu)
			c.theta[s] = t
		}
	}

	// Admission thresholds: an item that is not accessed for the LRU tail
	// age T is evicted, so it needs a rate of at least 1/T to survive; its
	// decayed sketch count is (1/T) * period / (1 - f).
	c.adm = map[int]float32{}
	if admit {
		c.mu.Unlock()
		ages := c.tailAges()
		c.mu.Lock()
		for s, a := range ages {
			if old, ok := c.tailAge[s]; ok && a > 0 {
				c.tailAge[s] = 0.7*old + 0.3*a
			} else {
				c.tailAge[s] = a
			}
		}
		for _, s := range c.members {
			if T := c.tailAge[s]; T > 0 {
				c.adm[s] = float32(c.admK * per / (1 - float64(f)) / T)
			}
		}
	}

	wp := c.wirePlanLocked(now)
	planJSON, _ := json.Marshal(wp)
	var ratesBin []byte
	if (shed || admit) && c.tick%c.ratesEvery == 0 {
		ratesBin = c.rates.Encode()
	}
	c.tick++
	c.mu.Unlock()

	for _, a := range proxies {
		wg.Add(1)
		go func(a string) {
			defer wg.Done()
			if ratesBin != nil {
				if err := push(a, "RATES", ratesBin); err != nil {
					log.Printf("rates %s: %v", a, err)
				}
			}
			if err := push(a, "PLAN", planJSON); err != nil {
				log.Printf("plan %s: %v", a, err)
			}
		}(a)
	}
	wg.Wait()
}

// wirePlanLocked builds the next plan for the proxies and advances its
// version. A replica is published write-only (in Retired) while it is new
// (planGrace) and during the quiet period after a start or reset, so every
// writer maintains it before any reader may fill it.
func (c *ctl) wirePlanLocked(now time.Time) wirePlan {
	// Versions follow the wall clock (ms) and grow by at least one per plan,
	// so a restarted controller (whose clock has moved on) never reuses one.
	c.ver = max(c.ver+1, int(time.Now().UnixMilli()))
	wp := wirePlan{Ver: c.ver, Hot: map[string]wireHot{}, Retired: map[string][]int{}, Theta: map[string]float32{}, All: now.Before(c.allUntil)}
	for h, a := range c.plan {
		hs := strconv.FormatUint(h, 10)
		if len(a.Reads) != len(a.Servers) {
			if now.Before(c.quietUntil) && len(a.Servers) > 1 {
				wp.Hot[hs] = wireHot{S: a.Servers[:1], W: []float64{1}}
				wp.Retired[hs] = append(wp.Retired[hs], a.Servers[1:]...)
				continue
			}
			wp.Hot[hs] = wireHot{S: a.Servers, W: a.Reads}
			continue
		}
		wh := wireHot{S: []int{a.Servers[0]}, W: []float64{a.Reads[0]}}
		for i, s := range a.Servers[1:] {
			if t, ok := c.addedAt[h][s]; (ok && now.Sub(t) < planGrace) || now.Before(c.quietUntil) {
				wp.Retired[hs] = append(wp.Retired[hs], s) // write-only until readable
				continue
			}
			wh.S = append(wh.S, s)
			wh.W = append(wh.W, a.Reads[i+1])
		}
		if len(wh.S) == 1 {
			wh.W = []float64{1}
		}
		wp.Hot[hs] = wh
	}
	for h, m := range c.retired {
		for s := range m {
			wp.Retired[strconv.FormatUint(h, 10)] = append(wp.Retired[strconv.FormatUint(h, 10)], s)
		}
	}
	for s, t := range c.theta {
		if t > 0 {
			wp.Theta[strconv.Itoa(s)] = t
		}
	}
	for h := range c.upd {
		wp.Upd = append(wp.Upd, strconv.FormatUint(h, 10))
	}
	if len(c.adm) > 0 {
		wp.Adm = map[string]float32{}
		for s, a := range c.adm {
			wp.Adm[strconv.Itoa(s)] = a
		}
	}
	for h := range c.byp {
		wp.Byp = append(wp.Byp, strconv.FormatUint(h, 10))
	}
	for s, on := range c.nofill {
		if on {
			wp.NoFill = append(wp.NoFill, s)
		}
	}
	return wp
}

// nextTheta is one step of a server's shedding threshold. It rises (x1.3)
// after the server's load L has stayed above capL for 3 periods, and decays
// once the load is clearly below the cap. (Holding the threshold when the
// excess exceeds the reads still served was tried and raised timeouts at
// alpha = 1.2 from 4% to 24%, so the threshold rises whenever overload persists.)
func nextTheta(mode string, L, capL float64, over int, t float32, mu float64) float32 {
	const theta0 = 1.0
	switch {
	case L > capL && (over >= 3 || t > 0):
		// CoLA (and the shedding baselines) let shedding reach the hottest
		// keys when nothing else relieves the server.
		thetaMax := 1e4
		if mode == "cola" || mode == "shedonly" || mode == "updshed" {
			thetaMax = 1e9
		}
		t = float32(math.Min(math.Max(float64(t)*1.3, theta0), thetaMax))
	case L < capL-0.05*mu:
		if t *= 0.8; t < theta0/2 {
			t = 0
		}
	}
	return t
}

// updateKeys picks the hot keys whose writes update copies in place. In
// CoLA's modes a key qualifies only while it has at most wmax writes/s (wmax
// <= 0: no limit); more frequently written keys are invalidated instead.
func updateKeys(mode string, hot []policy.HotKey, wmax float64) map[uint64]bool {
	limit := (mode == "pegasus-upd" || mode == "cola") && wmax > 0
	out := map[uint64]bool{}
	for _, k := range hot {
		if k.Writes > 0 && (!limit || k.Writes <= wmax) {
			out[k.H] = true
		}
	}
	return out
}

// v2 reports whether mode uses the write-aware design (sel2, sel3).
func v2(mode string) bool { return mode == "sel2" || mode == "sel3" || mode == "sel2s" }

// twoStage reports whether mode sheds in two stages (stop filling, then shed).
// Stopping fills cost hit ratio at sustained load, so sel2s sheds by
// popularity only.
func twoStage(mode string) bool { return mode == "sel2" || mode == "sel3" }

// sheds reports whether mode uses popularity shedding at all. The per-key
// modes do not shed: their plan accounts for capacity, and feedback shedding
// could stay engaged below the cap and send reads to the database.
func sheds(mode string) bool {
	return mode == "sel" || mode == "sel-noprefix" || mode == "shedonly" || mode == "updshed" || mode == "fixed" ||
		v2(mode) || mode == "cola"
}

// planGrace bounds how long a proxy may route by an old plan (proxies fall
// back to home routing and all-server invalidation beyond it). Servers join a
// key's read set planGrace after its write set and stay in the write set for
// replicaTTL + planGrace + leaseBound after leaving the read set.
const planGrace = 4 * time.Second

// leaseBound bounds how long after a read is routed its fill can still be
// applied: the cache rejects a fill once the lease placeholder has expired
// (one-second leases, which memcached's whole-second clock can stretch to two
// seconds), plus the proxy's cache timeout. A copy filled that late lives for
// replicaTTL from its fill, so retired servers stay maintained, and a
// restarted controller keeps replicas unreadable, for this much longer.
const leaseBound = 3 * time.Second

// tailAges polls every cache server's LRU tail age (seconds).
func (c *ctl) tailAges() map[int]float64 {
	resp, err := proto.Admin(c.membershipAddr, "MEMBERS", 2*time.Second)
	if err != nil {
		return nil
	}
	out := map[int]float64{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, f := range strings.Fields(resp)[1:] {
		p := strings.Split(f, "=")
		if len(p) != 3 {
			continue
		}
		id, _ := strconv.Atoi(p[0])
		wg.Add(1)
		go func(id int, addr string) {
			defer wg.Done()
			r, err := proto.Admin(addr, "STATS", time.Second)
			if err != nil || len(r) < 2 {
				return
			}
			m := map[string]any{}
			if json.Unmarshal([]byte(r[2:]), &m) == nil {
				if v, ok := m["tail_age"].(float64); ok {
					mu.Lock()
					out[id] = v
					mu.Unlock()
				}
			}
		}(id, p[2])
	}
	wg.Wait()
	return out
}

func countTrue(m map[int]bool) int {
	n := 0
	for _, v := range m {
		if v {
			n++
		}
	}
	return n
}

func sameSets(a, b map[uint64]*policy.Assignment) bool {
	if len(a) != len(b) {
		return false
	}
	for h, x := range a {
		y := b[h]
		if y == nil || len(x.Servers) != len(y.Servers) {
			return false
		}
		for i := range x.Servers {
			if x.Servers[i] != y.Servers[i] {
				return false
			}
		}
	}
	return true
}

func (c *ctl) loop() {
	for {
		start := time.Now()
		c.step()
		c.mu.Lock()
		p := c.period
		c.mu.Unlock()
		if d := p - time.Since(start); d > 0 {
			time.Sleep(d)
		}
	}
}

// ------------------------------------------------------------ admin

func (c *ctl) stats() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	extra := 0
	for _, a := range c.plan {
		extra += len(a.Servers) - 1
	}
	th := map[string]float32{}
	for s, t := range c.theta {
		if t > 0 {
			th[strconv.Itoa(s)] = t
		}
	}
	ld := map[string]float64{}
	for s, l := range c.load {
		ld[strconv.Itoa(s)] = math.Round(l)
	}
	m := map[string]any{
		"mode": c.mode, "ver": c.ver, "replicated_keys": len(c.plan), "extra_replicas": extra,
		"shedding_servers": len(th), "theta": th, "load": ld, "predicted_cost": c.lastCost,
		"tracked_keys": len(c.keys), "plan_changes": c.adopted, "pull_errors": c.errs,
		"members": len(c.members), "sketch_total": c.rates.Total(),
		"admission": c.adm, "tail_age": c.tailAge,
		"pk_mix":      c.pkMix,
		"update_keys": len(c.upd), "bypass_keys": len(c.byp), "nofill_servers": countTrue(c.nofill),
	}
	b, _ := json.Marshal(proto.AddResource(m))
	return "J " + string(b)
}

// planDump lists the current plan for diagnosis: each hot key's servers, its
// read share per server, its estimated writes/s, whether its writes update
// copies in place, and each server's measured load.
func (c *ctl) planDump() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	type entry struct {
		H       string    `json:"h"`
		Servers []int     `json:"s"`
		Reads   []float64 `json:"r"`
		Writes  float64   `json:"w"`
		Upd     bool      `json:"upd"`
	}
	out := struct {
		Plan  []entry            `json:"plan"`
		Load  map[string]float64 `json:"load"`
		Gets  map[string]float64 `json:"gets"`
		Theta map[string]float32 `json:"theta"`
	}{Load: map[string]float64{}, Gets: map[string]float64{}, Theta: map[string]float32{}}
	for h, a := range c.plan {
		w := 0.0
		if ks := c.keys[h]; ks != nil {
			w = ks.writes
		}
		out.Plan = append(out.Plan, entry{H: strconv.FormatUint(h, 10), Servers: a.Servers, Reads: a.Reads, Writes: w, Upd: c.upd[h]})
	}
	for s, l := range c.load {
		out.Load[strconv.Itoa(s)] = math.Round(l)
		out.Gets[strconv.Itoa(s)] = math.Round(c.gets[s])
	}
	for s, t := range c.theta {
		out.Theta[strconv.Itoa(s)] = t
	}
	b, _ := json.Marshal(out)
	return "J " + string(b)
}

func (c *ctl) setParam(kv string) error {
	k, v, ok := strings.Cut(kv, "=")
	if !ok {
		return fmt.Errorf("bad param %q", kv)
	}
	x, err := strconv.ParseFloat(v, 64)
	if err != nil && k != "period" {
		return err
	}
	switch k {
	case "mu":
		c.o.Mu = x
	case "target":
		c.o.Target = x
	case "shedcap":
		c.o.ShedCap = x
	case "timeout":
		c.o.Timeout = x
	case "tau":
		c.tau = x
	case "adm_k":
		c.admK = x
	case "fill_time":
		c.fillTime = x
	case "upd_wmax":
		c.updWmax = x
	case "cold":
		if x != 0 {
			c.quietUntil = time.Time{}
			c.allUntil = time.Time{}
		}
	case "period":
		d, err := time.ParseDuration(v)
		if err != nil {
			return err
		}
		c.period = d
	default:
		return fmt.Errorf("unknown param %q", k)
	}
	return nil
}

func (c *ctl) handleAdmin(conn net.Conn) {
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
		case f[0] == "MODE" && len(f) >= 2:
			c.mu.Lock()
			c.mode = f[1]
			c.resetLocked()
			for _, kv := range f[2:] {
				if err := c.setParam(kv); err != nil {
					resp = "E " + err.Error()
				}
			}
			c.mu.Unlock()
		case f[0] == "ADAPT" && len(f) == 2: // ADAPT off | ADAPT <cache bytes>
			n, _ := strconv.ParseInt(f[1], 10, 64)
			c.adapt(n)
		case f[0] == "ADAPTSTATS":
			resp = c.adaptStats()
		case f[0] == "PROXIES" && len(f) == 2:
			c.mu.Lock()
			c.proxies = strings.Split(f[1], ",")
			c.mu.Unlock()
		case f[0] == "PARAM":
			c.mu.Lock()
			for _, kv := range f[1:] {
				if err := c.setParam(kv); err != nil {
					resp = "E " + err.Error()
				}
			}
			c.mu.Unlock()
		case f[0] == "FIXED" && len(f) == 2:
			n, _ := strconv.Atoi(f[1])
			buf, err := pc.ReadPayload(n, nil)
			if err != nil {
				return
			}
			var in []struct {
				H uint64    `json:"h"`
				S []int     `json:"s"`
				W []float64 `json:"w"`
				T string    `json:"t"`
			}
			if err := json.Unmarshal(buf, &in); err != nil {
				resp = "E " + err.Error()
				break
			}
			fx := map[uint64]*policy.Assignment{}
			ft := map[uint64]string{}
			for _, x := range in {
				if x.T != "" {
					ft[x.H] = x.T
				}
				if len(x.S) > 1 {
					fx[x.H] = &policy.Assignment{H: x.H, Servers: x.S, Reads: x.W}
				}
			}
			c.mu.Lock()
			c.fixed = fx
			c.fixedT = ft
			c.mu.Unlock()
		case f[0] == "STATS":
			resp = c.stats()
		case f[0] == "PLANDUMP":
			resp = c.planDump()
		default:
			resp = "E unknown command"
		}
		if pc.WriteLine(resp) != nil || pc.Flush() != nil {
			return
		}
	}
}

func main() {
	admin := flag.String("admin", ":9400", "admin listen address")
	membership := flag.String("membership", "127.0.0.1:9100", "membership service")
	proxies := flag.String("proxies", "", "proxy admin addresses (comma separated)")
	mu := flag.Float64("mu", 1000, "per-server capacity (ops/s)")
	target := flag.Float64("target", 0.8, "replication target (fraction of mu)")
	shedCap := flag.Float64("shed-cap", 0.9, "shedding keeps servers below this fraction of mu")
	timeout := flag.Duration("timeout", 20*time.Millisecond, "proxy cache timeout")
	period := flag.Duration("period", time.Second, "control period")
	tau := flag.Float64("tau", 30, "sketch decay time constant (s)")
	width := flag.Int("sketch-width", 1<<18, "count-min sketch width (must match proxies)")
	ratesEvery := flag.Int("rates-every", 5, "push the merged sketch every this many periods")
	replicaTTL := flag.Duration("replica-ttl", 60*time.Second, "TTL of replica copies (proxies' replica_ttl)")
	updWmax := flag.Float64("upd-wmax", 0, "CoLA: update a hot key in place only while it has at most this many writes/s (0: no limit)")
	flag.Parse()
	c := &ctl{mode: "off", membershipAddr: *membership, admK: 1, fillTime: 0.006, period: *period, tau: *tau, width: *width, ratesEvery: *ratesEvery, replicaTTL: *replicaTTL, updWmax: *updWmax,
		o: policy.Online{Mu: *mu, Target: *target, ShedCap: *shedCap, Timeout: timeout.Seconds()}}
	c.resetLocked()
	if *proxies != "" {
		c.proxies = strings.Split(*proxies, ",")
	}
	go c.subscribe(*membership)
	go c.loop()
	ln, err := net.Listen("tcp", *admin)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("controller admin on %s", *admin)
	for {
		conn, err := ln.Accept()
		if err != nil {
			continue
		}
		go c.handleAdmin(conn)
	}
}
