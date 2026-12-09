package policy

import (
	"math"
	"sort"
)

// PKInstance builds the per-key decision problem for a known workload:
// per-key read and write rates (req/s), the home of every key (whole-key
// placement), key sizes and the per-server cache bytes. Each server's
// characteristic time comes from the Che approximation under whole-key
// placement; the hotPer*n keys with the most requests form the decision set
// (candidates: home first, then rendezvous order) and every other key is
// priced as one copy with delete invalidation (its load is the servers'
// base load, its database reads the returned tail).
func PKInstance(n int, mu, fillTime, shedCap float64, maxCopies int, rd, wr []float64, hs []uint64, homes []int,
	sizes []float64, capB float64, hotPer int) (pk *PK, base map[int]float64, hot []PKKey, tailDB float64) {
	K := len(rd)
	rates := make([][]float64, n)
	bytes := make([][]float64, n)
	for k := 0; k < K; k++ {
		s := homes[k]
		rates[s] = append(rates[s], rd[k]+wr[k])
		bytes[s] = append(bytes[s], sizes[k])
	}
	srv := map[int]PKServer{}
	for s := 0; s < n; s++ {
		T := CheT(rates[s], bytes[s], capB)
		hit, tot := 0.0, 0.0
		for _, r := range rates[s] {
			h := 1.0
			if !math.IsInf(T, 1) {
				h = 1 - math.Exp(-r*T)
			}
			hit += r * h
			tot += r
		}
		srv[s] = PKServer{T: T, Hit: hit / math.Max(tot, 1e-12)}
	}
	members := make([]int, n)
	for i := range members {
		members[i] = i
	}
	pk = &PK{Mu: mu, ShedCap: shedCap, Timeout: 0.02, FillTime: fillTime, MaxCopies: maxCopies, Servers: srv}
	idx := make([]int, K)
	for i := range idx {
		idx[i] = i
	}
	sort.Slice(idx, func(a, b int) bool {
		x, y := rd[idx[a]]+wr[idx[a]], rd[idx[b]]+wr[idx[b]]
		if x != y {
			return x > y
		}
		return idx[a] < idx[b]
	})
	nh := min(hotPer*n, K)
	hot = make([]PKKey, nh)
	inHot := make(map[int]bool, nh)
	for i := 0; i < nh; i++ {
		k := idx[i]
		inHot[k] = true
		c := []int{homes[k]}
		for _, s := range Candidates(hs[k], members) {
			if s != homes[k] {
				c = append(c, s)
			}
		}
		hot[i] = PKKey{H: hs[k], Cands: c, R: rd[k], W: wr[k]}
	}
	base = map[int]float64{}
	for s := 0; s < n; s++ {
		base[s] = 0
	}
	for k := 0; k < K; k++ {
		if inHot[k] {
			continue
		}
		key := PKKey{H: hs[k], Cands: []int{homes[k]}, R: rd[k], W: wr[k]}
		db, ops := pk.Cost(&key, Choice{T: TreatD, M: 1}, nil, nil)
		tailDB += db
		base[homes[k]] += ops[0].Ops
	}
	return pk, base, hot, tailDB
}
