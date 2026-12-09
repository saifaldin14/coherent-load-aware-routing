package policy

import "math"

// Online is the controller's version of the Phase 2 policy. It works on
// measured per-server loads and on the estimated rates of the hot keys, not
// on the whole popularity distribution:
//
//   - greedy: while the busiest server is above the target, give the key with
//     the most reads there one more replica (its next rendezvous candidate)
//     and water-fill its reads over its replicas;
//   - write cost: every replica of key k receives k's invalidations and,
//     after each, a refill: 2 cache operations and 1 database read per write
//     per extra replica (look-aside invalidation with leases);
//   - prefix choice: among prefixes 0, 1, 2, 4, ... of the greedy sequence,
//     keep the one with the lowest predicted database cost, preferring
//     prefixes that keep every server below Target*Mu (the capacity
//     constraint; the cost formula understates how expensive a saturated
//     server is, e.g. timed-out lease holders and rejected fills);
//   - the predicted cost of a server with load L is the database reads caused
//     by shedding the excess above ShedCap*Mu (each shed operation saves 2-h
//     cache operations and costs h database reads) plus the reads that time
//     out at the remaining utilisation (Kingman tail).
type Online struct {
	Mu       float64 // per-server capacity (ops/s)
	Target   float64 // replicate until the busiest server is below Target*Mu (or 1.05x mean)
	ShedCap  float64 // shedding keeps servers below ShedCap*Mu
	Timeout  float64 // proxy cache timeout (s)
	Shed     bool    // shedding is on (overload is costed as shedding, not timeouts)
	Prefix   bool    // choose the cheapest prefix (false: run greedy to the end)
	Balance  bool    // Pegasus-style: target perfect balance (1.05x mean), no prefix
	MaxSteps int     // safety bound on greedy steps
	// UpdateMode: writes update hot copies in place (2 cache operations per
	// copy, no refill miss), so extra replicas cost no database reads.
	UpdateMode bool
}

// HotKey is a candidate for replication with its estimated rates (per second).
type HotKey struct {
	H             uint64
	Cands         []int // rendezvous candidate order (home first)
	Reads, Writes float64
}

// Assignment is a replicated key: its servers (home first) and the read rate
// sent to each.
type Assignment struct {
	H       uint64
	Servers []int
	Reads   []float64
}

// Pt is the probability that a request waits longer than t at a server of
// capacity mu and utilisation rho (deterministic service, Kingman tail).
func Pt(rho, mu, t float64) float64 {
	if rho >= 1 {
		return 1
	}
	if rho <= 0 {
		return 0
	}
	return rho * math.Exp(-2*(1-rho)*mu*t/rho)
}

// Cost predicts the database reads per second caused by the given loads.
// hit[s] is server s's hit ratio (used to cost shedding).
func (o Online) Cost(loads map[int]float64, hit map[int]float64) float64 {
	c := 0.0
	for s, L := range loads {
		if o.Shed {
			capL := o.ShedCap * o.Mu
			if L > capL {
				h := hit[s]
				c += (L - capL) * h / (2 - h)
				L = capL
			}
		}
		c += L * Pt(L/o.Mu, o.Mu, o.Timeout)
	}
	return c
}

// greedy runs at most maxSteps replica additions (negative = unbounded) and
// returns the loads and the replicated keys.
func (o Online) greedy(base map[int]float64, keys []HotKey, maxSteps int) (map[int]float64, map[uint64]*Assignment, int) {
	loads := make(map[int]float64, len(base))
	for s, l := range base {
		loads[s] = l
	}
	n := len(loads)
	repl := map[uint64]*Assignment{}
	readsOn := func(k *HotKey, s int) float64 {
		if a := repl[k.H]; a != nil {
			for i, x := range a.Servers {
				if x == s {
					return a.Reads[i]
				}
			}
			return 0
		}
		if k.Cands[0] == s {
			return k.Reads
		}
		return 0
	}
	steps, bestMax, stale := 0, math.Inf(1), 0
	limit := o.MaxSteps
	if limit <= 0 {
		limit = 4096
	}
	for steps < limit && (maxSteps < 0 || steps < maxSteps) {
		hot, mean := -1, 0.0
		for s, l := range loads {
			mean += l / float64(n)
			if hot < 0 || l > loads[hot] || (l == loads[hot] && s < hot) {
				hot = s
			}
		}
		tgt := math.Max(o.Target*o.Mu, 1.05*mean)
		if o.Balance {
			tgt = 1.05 * mean
		}
		if hot < 0 || loads[hot] <= tgt {
			break
		}
		if loads[hot] < bestMax*0.999 {
			bestMax, stale = loads[hot], 0
		} else if stale++; stale > 4*n {
			break
		}
		var best *HotKey
		bestReads := 0.0
		for i := range keys {
			k := &keys[i]
			if a := repl[k.H]; a != nil && len(a.Servers) >= len(k.Cands) {
				continue
			}
			if r := readsOn(k, hot); r > bestReads || (r == bestReads && best != nil && r > 0 && k.H < best.H) {
				best, bestReads = k, r
			}
		}
		if best == nil || bestReads <= 0 {
			break
		}
		a := repl[best.H]
		if a == nil {
			a = &Assignment{H: best.H, Servers: []int{best.Cands[0]}, Reads: []float64{best.Reads}}
			repl[best.H] = a
		}
		for i, x := range a.Servers {
			loads[x] -= a.Reads[i]
		}
		next := best.Cands[len(a.Servers)]
		a.Servers = append(a.Servers, next)
		a.Reads = append(a.Reads, 0)
		loads[next] += 2 * best.Writes
		WaterFill(loads, a, best.Reads)
		steps++
	}
	return loads, repl, steps
}

// WaterFill splits total reads over a's servers so that the most loaded
// replica is as low as possible, then adds them to loads.
func WaterFill(loads map[int]float64, a *Assignment, total float64) {
	lo, hi := 0.0, total
	for _, x := range a.Servers {
		if loads[x]+total > hi {
			hi = loads[x] + total
		}
	}
	for it := 0; it < 60; it++ {
		mid := (lo + hi) / 2
		sum := 0.0
		for _, x := range a.Servers {
			sum += math.Max(0, mid-loads[x])
		}
		if sum < total {
			lo = mid
		} else {
			hi = mid
		}
	}
	norm := 0.0
	for i, x := range a.Servers {
		a.Reads[i] = math.Max(0, hi-loads[x])
		norm += a.Reads[i]
	}
	for i, x := range a.Servers {
		if norm > 0 {
			a.Reads[i] *= total / norm
		} else {
			a.Reads[i] = total / float64(len(a.Servers))
		}
		loads[x] += a.Reads[i]
	}
}

// ReplicaCost is the database reads per second caused by refilling extra
// replicas after invalidations (one per write per extra replica).
func ReplicaCost(repl map[uint64]*Assignment, writes map[uint64]float64) float64 {
	c := 0.0
	for h, a := range repl {
		c += float64(len(a.Servers)-1) * writes[h]
	}
	return c
}

// Plan returns the replicated keys, the predicted loads and the predicted cost.
func (o Online) Plan(base map[int]float64, hit map[int]float64, keys []HotKey) (map[uint64]*Assignment, map[int]float64, float64) {
	writes := make(map[uint64]float64, len(keys))
	for _, k := range keys {
		writes[k.H] = k.Writes
	}
	cost := func(l map[int]float64, r map[uint64]*Assignment) float64 {
		if o.UpdateMode {
			return o.Cost(l, hit)
		}
		return o.Cost(l, hit) + ReplicaCost(r, writes)
	}
	loads, repl, total := o.greedy(base, keys, -1)
	if !o.Prefix || o.Balance || total == 0 {
		return repl, loads, cost(loads, repl)
	}
	feasible := func(l map[int]float64) bool {
		for _, x := range l {
			if x > o.Target*o.Mu {
				return false
			}
		}
		return true
	}
	bestLim, bestCost, bestFeas := total, cost(loads, repl), feasible(loads)
	bestLoads, bestRepl := loads, repl
	for lim := 0; lim < total; lim = max(1, 2*lim) {
		l, r, _ := o.greedy(base, keys, lim)
		c, fe := cost(l, r), feasible(l)
		better := c < bestCost*0.999 || (c <= bestCost && lim < bestLim)
		if (fe && !bestFeas) || (fe == bestFeas && better) {
			bestLim, bestCost, bestFeas, bestLoads, bestRepl = lim, c, fe, l, r
		}
	}
	return bestRepl, bestLoads, bestCost
}
