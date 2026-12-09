// Package policy holds the analytical model of a look-aside cache tier and
// the capacity-aware selective replication and shedding policy (paper
// Phase 2). The simulator, the controller and the offline oracle share it.
package policy

// Analytical model of a look-aside cache tier (paper Phase 2).
//
// Input: where every request for every key goes (the per-server share of each
// key's requests). Each cache server is an LRU cache of fixed bytes, modelled
// with the Che approximation (each key's hit probability is 1-exp(-rate*T),
// where the characteristic time T fills the cache). Each server serves at most
// mu operations/s; the chance that a request exceeds the proxy's timeout is
// taken from the heavy-traffic M/G/1 waiting-time tail, and is 1 when the server is
// overloaded. Timed-out reads are served by the database and not filled.
//
// The same evaluator scores the existing schemes (validation against E2/E6)
// and the proposed capacity-aware Selective replication policy.

import (
	"log"
	"math"
	"os"
	"sort"

	"chash/internal/hashing"
)

type Params struct {
	Lambda    float64 // offered requests/s
	ReadRatio float64
	Mu        float64 // per-server capacity in ops/s (Inf = unlimited)
	Timeout   float64 // seconds
	CS2       float64 // squared coefficient of variation of service time (0 = deterministic)
	CapBytes  float64 // cache bytes per server
	// FillTime > 0 models look-aside invalidation (writes delete every copy)
	// with leases: after a write, the next read of a copy misses and refills
	// it, and reads arriving during the refill (FillTime seconds) miss
	// without filling. 0 models write-through (writes update the copy).
	FillTime float64
	// Bounded: an overloaded server serves mu operations/s and rejects the
	// excess at once (a bounded queue), instead of every request timing out.
	Bounded bool
}

type KeyShare struct {
	K             int32
	Reads, Writes float64 // shares of all requests: reads and writes of key k served here
	Bypass        bool    // reads skip the cache (go to the database, no fill); writes still invalidate
	Update        bool    // writes update this copy in place (2 cache operations, no invalidation miss)
}

// Share splits a key's request share f into reads and writes.
func Share(k int, f, readRatio float64) KeyShare {
	return KeyShare{int32(k), f * readRatio, f * (1 - readRatio), false, false}
}

type Result struct {
	Hit, DBRate, MaxLoad, MaxRho, MeanRho, TimeoutShare float64
	replicatedKeys, extraReplicas                       int
}

// CheT solves sum_k b_k (1 - exp(-a_k T)) = C for T by bisection.
func CheT(rates, bytes []float64, capB float64) float64 {
	total := 0.0
	for _, b := range bytes {
		total += b
	}
	if total <= capB {
		return math.Inf(1)
	}
	lo, hi := 0.0, 1.0
	fill := func(t float64) float64 {
		s := 0.0
		for i, a := range rates {
			s += bytes[i] * (1 - math.Exp(-a*t))
		}
		return s
	}
	for fill(hi) < capB {
		hi *= 2
	}
	for it := 0; it < 100; it++ {
		mid := (lo + hi) / 2
		if fill(mid) < capB {
			lo = mid
		} else {
			hi = mid
		}
	}
	return (lo + hi) / 2
}

// Evaluate scores a placement: per server, the keys it receives and their shares.
func Evaluate(place [][]KeyShare, sizes []float64, p Params) Result {
	var res Result
	readHit, reads := 0.0, 0.0
	tout := 0.0
	for _, ks := range place {
		if len(ks) == 0 {
			continue
		}
		rates := make([]float64, len(ks)) // reads and writes; both refresh LRU recency
		rdRates := make([]float64, len(ks))
		bytes := make([]float64, len(ks))
		total := 0.0
		for i, x := range ks {
			if x.Bypass { // database load, no cache work beyond invalidations
				reads += x.Reads * p.Lambda
				total += x.Writes * p.Lambda
				continue
			}
			rates[i] = (x.Reads + x.Writes) * p.Lambda
			rdRates[i] = x.Reads * p.Lambda
			bytes[i] = sizes[x.K]
			total += rates[i]
		}
		T := CheT(rates, bytes, p.CapBytes)
		h := make([]float64, len(ks))
		missRate := 0.0
		for i, x := range ks {
			if math.IsInf(T, 1) {
				h[i] = 1
			} else {
				h[i] = 1 - math.Exp(-rates[i]*T)
			}
			fills := rdRates[i] * (1 - h[i])
			if x.Update {
				fills += x.Writes * p.Lambda // read-then-CAS: one more operation per write
			} else if p.FillTime > 0 && rdRates[i] > 0 {
				// Invalidation misses: per write, one refilling miss plus the
				// reads that arrive while the refill is in flight.
				w := x.Writes * p.Lambda
				inv := math.Min(1, w/rdRates[i]+w*p.FillTime)
				fills += math.Min(w, rdRates[i]) * h[i]
				h[i] *= 1 - inv
			}
			missRate += fills
		}
		// Each read miss is followed by a fill (set) on the same server.
		load := total + missRate
		pt := 0.0
		if !math.IsInf(p.Mu, 1) {
			if load >= p.Mu && p.Bounded {
				pt = 1 - p.Mu/load
			} else if load >= p.Mu {
				pt = 1
			} else {
				// Heavy-traffic (Kingman) tail of the M/G/1 waiting time:
				// P(W > t) ~ rho * exp(-2 (1-rho) mu t / (rho (1 + cs2))).
				rho := load / p.Mu
				pt = rho * math.Exp(-2*(1-rho)*p.Mu*p.Timeout/(rho*(1+p.CS2)))
			}
			res.MeanRho += load / p.Mu / float64(len(place))
			if r := load / p.Mu; r > res.MaxRho {
				res.MaxRho = r
			}
		}
		if load > res.MaxLoad {
			res.MaxLoad = load
		}
		for i := range ks {
			rr := rdRates[i]
			reads += rr
			readHit += rr * (1 - pt) * h[i]
			tout += rates[i] * pt
		}
	}
	res.Hit = readHit / reads
	res.DBRate = (reads - readHit) + p.Lambda*(1-p.ReadRatio)
	res.TimeoutShare = tout / p.Lambda
	return res
}

// Candidates ranks servers for a key by rendezvous score (fixed per key, the
// same at every proxy), so r replicas are always the first r servers.
func Candidates(h uint64, servers []int) []int {
	type sc struct {
		s     int
		score uint64
	}
	xs := make([]sc, len(servers))
	for i, s := range servers {
		xs[i] = sc{s, hashing.Mix(h, hashing.Mix(uint64(s), 0xca11))}
	}
	sort.Slice(xs, func(i, j int) bool { return xs[i].score > xs[j].score })
	out := make([]int, len(xs))
	for i, x := range xs {
		out[i] = x.s
	}
	return out
}

// Selective computes the capacity-aware replication policy. Every key starts
// on its home server (whole-key placement of the base scheme). While the
// busiest server's load exceeds target, the key with the most reads on that
// server gets one more replica: the next server in its fixed rendezvous
// candidate list, so all proxies agree on replica sets. Reads of a replicated
// key go to its least-loaded replica, modelled by water-filling the key's read
// rate over its replicas given their other load; writes reach every replica.
// Loads include the fill that follows each read miss, estimated with the
// miss ratio missEst.
func Selective(homes []int, hs []uint64, pmf []float64, n int, p Params, target, missEst float64, maxSteps int) ([][]KeyShare, int, int) {
	place, asg, extra := SelectiveAssign(homes, hs, pmf, n, p, target, missEst, maxSteps)
	return place, len(asg), extra
}

// SelectiveAssign is Selective that also returns the replicated keys (by key
// index): their servers in candidate order and the read rate each receives.
func SelectiveAssign(homes []int, hs []uint64, pmf []float64, n int, p Params, target, missEst float64, maxSteps int) ([][]KeyShare, map[int]*Assignment, int) {
	servers := make([]int, n)
	for i := range servers {
		servers[i] = i
	}
	fillMul := 1 + p.ReadRatio*missEst
	load := make([]float64, n)
	for k, s := range homes {
		load[s] += pmf[k] * p.Lambda * fillMul
	}
	type repl struct {
		servers []int
		Reads   []float64 // read rate (with fills) on each replica
	}
	reps := map[int]*repl{}
	// keys by server, hottest first (by read rate on that server)
	onServer := make([][]int, n)
	for k, s := range homes {
		onServer[s] = append(onServer[s], k)
	}
	readsOn := func(k, s int) float64 {
		if r, ok := reps[k]; ok {
			for i, x := range r.servers {
				if x == s {
					return r.Reads[i]
				}
			}
			return 0
		}
		return pmf[k] * p.Lambda * p.ReadRatio * fillMul
	}
	for s := range onServer {
		ks := onServer[s]
		sort.Slice(ks, func(i, j int) bool { return pmf[ks[i]] > pmf[ks[j]] })
		if len(ks) > 64 {
			onServer[s] = ks[:64] // only hot keys are ever replicated
		}
	}
	extra := 0
	bestMax, stale := math.Inf(1), 0
	for iter := 0; iter < 20000 && (maxSteps < 0 || extra < maxSteps); iter++ {
		hot, mean := 0, 0.0
		for s := range load {
			mean += load[s] / float64(n)
			if load[s] > load[hot] {
				hot = s
			}
		}
		// perfect balance is not the goal: replicas cost writes, so stop near the
		// (current) mean; leftover aggregate overload is handled by shedding
		tgt := math.Max(target, 1.05*mean)
		if debugSel {
			log.Printf("iter %d hot=%d load=%.0f target=%.0f", iter, hot, load[hot], tgt)
		}
		if load[hot] <= tgt {
			break
		}
		if load[hot] < bestMax*0.999 {
			bestMax, stale = load[hot], 0
		} else if stale++; stale > 4*n {
			break
		}
		// key with the most reads on the hot server that can still grow
		best, bestReads := -1, 0.0
		for _, k := range onServer[hot] {
			r := reps[k]
			if r != nil && len(r.servers) >= n {
				continue
			}
			if x := readsOn(k, hot); x > bestReads {
				best, bestReads = k, x
			}
		}
		if best < 0 {
			break
		}
		k := best
		r := reps[k]
		if r == nil {
			r = &repl{servers: []int{homes[k]}, Reads: []float64{pmf[k] * p.Lambda * p.ReadRatio * fillMul}}
			reps[k] = r
		}
		// remove the key's reads, add the next candidate, then water-fill
		for i, x := range r.servers {
			load[x] -= r.Reads[i]
		}
		for _, c := range Candidates(hs[k], servers) {
			in := false
			for _, x := range r.servers {
				if x == c {
					in = true
					break
				}
			}
			if !in {
				r.servers = append(r.servers, c)
				r.Reads = append(r.Reads, 0)
				load[c] += pmf[k] * p.Lambda * (1 - p.ReadRatio) // writes reach the new replica
				onServer[c] = append(onServer[c], k)
				break
			}
		}
		total := pmf[k] * p.Lambda * p.ReadRatio * fillMul
		lo, hi := 0.0, total
		for _, x := range r.servers {
			if load[x]+total > hi {
				hi = load[x] + total
			}
		}
		for it := 0; it < 60; it++ { // water level L: sum max(0, L - load) = total
			mid := (lo + hi) / 2
			sum := 0.0
			for _, x := range r.servers {
				sum += math.Max(0, mid-load[x])
			}
			if sum < total {
				lo = mid
			} else {
				hi = mid
			}
		}
		for i, x := range r.servers {
			r.Reads[i] = math.Max(0, hi-load[x])
		}
		norm := 0.0
		for _, v := range r.Reads {
			norm += v
		}
		for i, x := range r.servers {
			r.Reads[i] *= total / norm
			load[x] += r.Reads[i]
		}
		extra++
	}
	place := make([][]KeyShare, n)
	asg := map[int]*Assignment{}
	for k := range pmf {
		r := reps[k]
		if r == nil {
			place[homes[k]] = append(place[homes[k]], Share(k, pmf[k], p.ReadRatio))
			continue
		}
		totalReads := pmf[k] * p.ReadRatio
		a := &Assignment{H: hs[k]}
		for i, s := range r.servers {
			rd := totalReads * r.Reads[i] / (pmf[k] * p.Lambda * p.ReadRatio * fillMul)
			place[s] = append(place[s], KeyShare{int32(k), rd, pmf[k] * (1 - p.ReadRatio), false, false})
			a.Servers = append(a.Servers, s)
			a.Reads = append(a.Reads, rd*p.Lambda)
		}
		asg[k] = a
	}
	return place, asg, extra
}

// Shed makes each server's reads of its coldest keys bypass the cache until
// the server's load (operations plus fills) is at most capOps. Bypassing a
// read of a key with hit probability h saves 2-h cache operations (the get
// and, on a miss, the fill) and adds h database reads, so keys are shed in
// increasing order of h; removing them from the cache also frees space, which
// raises the hit probability of the keys that stay.
//
// The proxy ranks keys with its own popularity estimate (view) but sets the
// amount to shed by feedback on the server's measured load (place), i.e. it
// lowers a per-server frequency threshold until the server is below capOps.
// view must have the same layout as place; bypass flags are set on both.
func Shed(place, view [][]KeyShare, sizes []float64, p Params, capOps float64) int {
	n := 0
	server := func(ks []KeyShare) (load float64, h []float64) {
		rates := make([]float64, len(ks))
		bytes := make([]float64, len(ks))
		for i, x := range ks {
			load += x.Writes * p.Lambda
			if !x.Bypass {
				rates[i] = (x.Reads + x.Writes) * p.Lambda
				bytes[i] = sizes[x.K]
				load += x.Reads * p.Lambda
			}
		}
		T := CheT(rates, bytes, p.CapBytes)
		h = make([]float64, len(ks))
		for i, x := range ks {
			if x.Bypass {
				continue
			}
			h[i] = 1
			if !math.IsInf(T, 1) {
				h[i] = 1 - math.Exp(-rates[i]*T)
			}
			load += x.Reads * p.Lambda * (1 - h[i])
		}
		return load, h
	}
	for s := range place {
		for round := 0; round < 8; round++ {
			load, h := server(place[s]) // measured
			if load <= capOps {
				break
			}
			_, hv := server(view[s]) // estimated, for ranking
			idx := make([]int, 0, len(place[s]))
			for i, x := range place[s] {
				if !x.Bypass {
					idx = append(idx, i)
				}
			}
			sort.Slice(idx, func(a, b int) bool {
				if hv[idx[a]] != hv[idx[b]] {
					return hv[idx[a]] < hv[idx[b]]
				}
				return place[s][idx[a]].K < place[s][idx[b]].K
			})
			need := load - capOps
			for _, i := range idx {
				if need <= 0 {
					break
				}
				place[s][i].Bypass = true
				view[s][i].Bypass = true
				need -= place[s][i].Reads * p.Lambda * (2 - h[i])
				n++
			}
		}
	}
	return n
}

// Rescale converts a placement expressed in popularity "from" to popularity
// "to", keeping each key's split across servers. Keys absent from "from" get
// their whole share on the server where they appear.
func Rescale(place [][]KeyShare, from, to []float64, readRatio float64) [][]KeyShare {
	out := make([][]KeyShare, len(place))
	for s, ks := range place {
		out[s] = make([]KeyShare, len(ks))
		for i, x := range ks {
			if f := from[x.K]; f > 0 {
				x.Reads *= to[x.K] / f
				x.Writes *= to[x.K] / f
			} else {
				b := x.Bypass
				x = Share(int(x.K), to[x.K], readRatio)
				x.Bypass = b
			}
			out[s][i] = x
		}
	}
	return out
}

func Clone(place [][]KeyShare) [][]KeyShare {
	out := make([][]KeyShare, len(place))
	for s := range place {
		out[s] = append([]KeyShare(nil), place[s]...)
	}
	return out
}

var debugSel = os.Getenv("SEL_DEBUG") != ""
