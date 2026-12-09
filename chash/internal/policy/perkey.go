package policy

import (
	"math"
	"sort"
)

// Per-key write treatment (the paper's main formulation).
//
// Every key k has a read rate r_k, a write rate w_k, a rendezvous candidate
// list (home first) and a size. It receives one treatment:
//
//	N   not cached: reads go to the database; writes delete the home copy
//	D   one copy at home, writes delete it (look-aside invalidation)
//	U   one copy at home, writes update it in place (version-guarded CAS)
//	R_m m >= 2 copies on the first m candidates, writes update every copy,
//	    reads water-filled over the copies
//
// Costs per treatment (Che hit probability h = 1 - exp(-rate*T_s) at server
// s, with T_s the server's characteristic time):
//
//	N:   db = r                         ops(home) = w
//	D:   h = h(r+w), inv = min(1, w/r + w*T_fill), db = r(1 - h(1-inv))
//	     ops(home) = r + r(1-h) + min(w,r) h + w
//	U:   h = h(r+w), db = r(1-h)         ops(home) = r + r(1-h) + 2w
//	R_m: per copy i with reads r_i: h_i = h(r_i+w), db = sum r_i(1-h_i)
//	     ops(copy i) = r_i + r_i(1-h_i) + 2w
//
// A server's operations L_s add a penalty pen(L_s): the database reads its
// overload causes (shed excess above ShedCap*mu costs h_s/(2-h_s) per
// operation, timeouts below it). The planner minimises
// sum_k db_k + sum_s pen(L_s) by coordinate descent over keys, starting from
// the previous plan (with hysteresis so plans do not flap).
type Treatment uint8

const (
	TreatN Treatment = iota
	TreatD
	TreatU
	TreatR
)

func (t Treatment) String() string { return [...]string{"N", "D", "U", "R"}[t] }

// Choice is a treatment and, for R, the number of copies.
type Choice struct {
	T Treatment
	M int
}

// PKKey is a key the planner decides for.
type PKKey struct {
	H     uint64
	Cands []int // candidate servers, home first
	R, W  float64
}

// PKServer holds a server's characteristic time T (s; +Inf = no evictions)
// and its hit ratio (used to price shedding).
type PKServer struct {
	T, Hit float64
}

// PK is the per-key planner.
type PK struct {
	Mu, ShedCap, Timeout float64
	FillTime             float64 // refill time for invalidation misses (s)
	MaxCopies            int
	Hyst                 float64 // minimum gain (db req/s) to change a key's previous choice
	Servers              map[int]PKServer
	// Allowed restricts the treatments considered (nil = all); single-policy
	// baselines are expressed this way.
	Allowed func(k *PKKey) []Choice
}

// Cop is a server's share of a key's cache operations.
type Cop struct {
	S        int
	Ops, Rds float64 // operations and reads served at S
}

func (pk *PK) hit(s int, rate float64) float64 {
	sv, ok := pk.Servers[s]
	if !ok || math.IsInf(sv.T, 1) {
		return 1
	}
	return 1 - math.Exp(-rate*sv.T)
}

// Pen is the database reads/s caused by load L at server s.
func (pk *PK) Pen(s int, L float64) float64 {
	c := 0.0
	capL := pk.ShedCap * pk.Mu
	if L > capL {
		h := pk.Servers[s].Hit
		c += (L - capL) * h / (2 - h)
		L = capL
	}
	return c + L*Pt(L/pk.Mu, pk.Mu, pk.Timeout)
}

// Cost returns key k's database reads/s and per-server operations under c.
// For R, reads are water-filled against loads (which must exclude k).
func (pk *PK) Cost(k *PKKey, c Choice, loads map[int]float64, buf []Cop) (float64, []Cop) {
	buf = buf[:0]
	home := k.Cands[0]
	r, w := k.R, k.W
	switch c.T {
	case TreatN:
		return r, append(buf, Cop{home, w, 0})
	case TreatD:
		h := pk.hit(home, r+w)
		inv := 1.0
		if r > 0 {
			inv = math.Min(1, w/r+w*pk.FillTime)
		}
		return r * (1 - h*(1-inv)), append(buf, Cop{home, r + r*(1-h) + math.Min(w, r)*h + w, r})
	case TreatU:
		h := pk.hit(home, r+w)
		return r * (1 - h), append(buf, Cop{home, r + r*(1-h) + 2*w, r})
	}
	m := min(c.M, len(k.Cands))
	srv := k.Cands[:m]
	// Water-fill r over the copies (each copy also carries 2w).
	lo, hi := 0.0, r
	for _, s := range srv {
		hi = math.Max(hi, loads[s]+2*w+r)
	}
	for it := 0; it < 50; it++ {
		mid := (lo + hi) / 2
		sum := 0.0
		for _, s := range srv {
			sum += math.Max(0, mid-loads[s]-2*w)
		}
		if sum < r {
			lo = mid
		} else {
			hi = mid
		}
	}
	db, norm := 0.0, 0.0
	ri := make([]float64, m)
	for i, s := range srv {
		ri[i] = math.Max(0, hi-loads[s]-2*w)
		norm += ri[i]
	}
	for i, s := range srv {
		x := r / float64(m)
		if norm > 0 {
			x = ri[i] * r / norm
		}
		ri[i] = x
		h := pk.hit(s, x+w)
		db += x * (1 - h)
		buf = append(buf, Cop{s, x + x*(1-h) + 2*w, x})
	}
	return db, buf
}

// Choices lists the treatments considered for k.
func (pk *PK) Choices(k *PKKey) []Choice {
	if pk.Allowed != nil {
		return pk.Allowed(k)
	}
	out := []Choice{{TreatN, 1}, {TreatD, 1}, {TreatU, 1}}
	for m := 2; m <= min(pk.MaxCopies, len(k.Cands)); m++ {
		out = append(out, Choice{TreatR, m})
	}
	return out
}

// PKPlan is the planner's output.
type PKPlan struct {
	Choice map[uint64]Choice
	Reads  map[uint64][]float64 // R keys: read rate per copy (candidate order)
	Loads  map[int]float64
	DB     float64 // hot keys' database reads + all servers' penalties
}

// Plan chooses a treatment per key. base is each server's load from keys not
// in keys; prev (may be nil) is the previous plan's choices.
func (pk *PK) Plan(base map[int]float64, keys []PKKey, prev map[uint64]Choice) PKPlan {
	loads := make(map[int]float64, len(base))
	for s, l := range base {
		loads[s] = l
	}
	order := make([]int, len(keys))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(a, b int) bool {
		x, y := &keys[order[a]], &keys[order[b]]
		if x.R+x.W != y.R+y.W {
			return x.R+x.W > y.R+y.W
		}
		return x.H < y.H
	})
	cur := make([]Choice, len(keys))
	ops := make([][]Cop, len(keys))
	dbs := make([]float64, len(keys))
	for _, i := range order {
		c := Choice{TreatD, 1}
		if p, ok := prev[keys[i].H]; ok {
			c = p
			if c.T == TreatR && c.M > len(keys[i].Cands) {
				c.M = len(keys[i].Cands)
			}
		}
		cur[i] = c
		dbs[i], ops[i] = pk.Cost(&keys[i], c, loads, nil)
		for _, o := range ops[i] {
			loads[o.S] += o.Ops
		}
	}
	var buf []Cop
	for pass := 0; pass < 20; pass++ {
		changed := false
		for _, i := range order {
			k := &keys[i]
			for _, o := range ops[i] {
				loads[o.S] -= o.Ops
			}
			// The current choice is re-evaluated against the current loads.
			eval := func(c Choice) (float64, []Cop) {
				db, cs := pk.Cost(k, c, loads, buf)
				d := db
				for _, o := range cs {
					d += pk.Pen(o.S, loads[o.S]+o.Ops) - pk.Pen(o.S, loads[o.S])
				}
				return d, cs
			}
			curDelta, cs := eval(cur[i])
			bestC, bestDelta := cur[i], curDelta
			bestOps := append([]Cop(nil), cs...)
			for _, c := range pk.Choices(k) {
				if c == cur[i] {
					continue
				}
				d, cs := eval(c)
				if d < bestDelta-1e-9 {
					bestC, bestDelta, bestOps = c, d, append(bestOps[:0], cs...)
				}
			}
			hyst := 1e-6
			if _, ok := prev[k.H]; ok && pass == 0 {
				hyst = pk.Hyst
			}
			if bestC != cur[i] && curDelta-bestDelta > hyst {
				cur[i] = bestC
				changed = true
			} else {
				_, cs = eval(cur[i])
				bestOps = append(bestOps[:0], cs...)
			}
			dbs[i], _ = pk.Cost(k, cur[i], loads, nil)
			ops[i] = bestOps
			for _, o := range ops[i] {
				loads[o.S] += o.Ops
			}
		}
		if !changed {
			break
		}
	}
	out := PKPlan{Choice: make(map[uint64]Choice, len(keys)), Reads: map[uint64][]float64{}, Loads: loads}
	for i := range keys {
		out.Choice[keys[i].H] = cur[i]
		out.DB += dbs[i]
		if cur[i].T == TreatR {
			rs := make([]float64, len(ops[i]))
			for j, o := range ops[i] {
				rs[j] = o.Rds
			}
			out.Reads[keys[i].H] = rs
		}
	}
	for s, l := range loads {
		out.DB += pk.Pen(s, l)
	}
	return out
}

// Objective evaluates a fixed assignment (for comparing planners and the
// MILP oracle under the same model).
func (pk *PK) Objective(base map[int]float64, keys []PKKey, choice map[uint64]Choice) float64 {
	loads := make(map[int]float64, len(base))
	for s, l := range base {
		loads[s] = l
	}
	db := 0.0
	// Keys with a fixed placement first, then replicated keys (hottest first)
	// water-filled against the full load.
	var rs []int
	for i := range keys {
		c, ok := choice[keys[i].H]
		if !ok {
			c = Choice{TreatD, 1}
		}
		if c.T == TreatR {
			rs = append(rs, i)
			continue
		}
		d, cs := pk.Cost(&keys[i], c, loads, nil)
		db += d
		for _, o := range cs {
			loads[o.S] += o.Ops
		}
	}
	sort.Slice(rs, func(a, b int) bool { return keys[rs[a]].R > keys[rs[b]].R })
	for _, i := range rs {
		d, cs := pk.Cost(&keys[i], choice[keys[i].H], loads, nil)
		db += d
		for _, o := range cs {
			loads[o.S] += o.Ops
		}
	}
	for s, l := range loads {
		db += pk.Pen(s, l)
	}
	return db
}
