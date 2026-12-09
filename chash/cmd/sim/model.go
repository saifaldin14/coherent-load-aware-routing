package main

import (
	"flag"
	"fmt"
	"log"
	"math"
	"math/rand"
	"strconv"
	"strings"

	"chash/internal/hashing"
	"chash/internal/policy"
	"chash/router"
	"chash/workload"
)

func modelCmd(args []string) {
	fs := flag.NewFlagSet("model", flag.ExitOnError)
	schemes := fs.String("schemes", "ring-v100,maglev,memento,chbl-e0.05,chbl-e0.25,rjch-e0.25,selective", "schemes; 'policy.Selective' = proposed policy on top of memento placement")
	alphas := fs.String("alphas", "0.99", "Zipf exponents")
	lambdas := fs.String("lambdas", "6000,8000", "offered loads")
	mu := fs.Float64("mu", 1000, "per-server capacity ops/s (0 = unlimited)")
	prefix := fs.Bool("prefix", true, "selective: keep the cheapest prefix of the replica sequence (write-cost aware)")
	bounded := fs.Bool("bounded", false, "overloaded servers reject only the excess (bounded queue, as in the paper testbed)")
	updTop := fs.Int("upd-top", 1024, "'+upd' schemes: the this-many most popular keys update copies in place")
	fillTime := fs.Float64("fill-time", 0, "look-aside invalidation with leases: refill time in seconds (0 = write-through)")
	estSamples := fs.Int("est-samples", 0, "policies use popularity estimated from this many sampled requests (0 = exact)")
	coherent := fs.Bool("coherent", true, "load-bounded schemes send every write of a spread key to all servers holding it")
	shedCap := fs.Float64("shed-cap", 0.9, "'+shed' schemes: bypass cold keys until every server is below shed-cap*mu")
	target := fs.Float64("target", 0.8, "selective: replicate until every server is below target*mu (unlimited mu: target*mean... ignored)")
	n := fs.Int("n", 16, "servers")
	nkeys := fs.Int("keys", 100000, "keys")
	reps := fs.Int("reps", 5, "repetitions (key salts r0..)")
	sizesPath := fs.String("sizes", "data/value_sizes_cluster34.txt", "value sizes")
	cacheFrac := fs.Float64("cache-frac", 0.25, "total cache as a fraction of data bytes")
	readRatio := fs.Float64("read", 0.94, "read ratio")
	cs2 := fs.Float64("cs2", 0, "squared coefficient of variation of server service time")
	samples := fs.Int("samples", 2000000, "requests routed to estimate load-aware schemes")
	out := fs.String("out", "results/model.csv", "output")
	_ = fs.Parse(args)

	sz, err := workload.LoadSizes(*sizesPath)
	if err != nil {
		log.Fatal(err)
	}
	w, fh := newCSV(*out, []string{"scheme", "alpha", "lambda", "mu", "rep", "hit", "db_rate", "max_load", "max_rho", "mean_rho", "timeout_share", "replicated_keys", "extra_replicas", "bypassed_keys"})
	defer fh.Close()
	muV := *mu
	if muV <= 0 {
		muV = math.Inf(1)
	}
	for _, as := range splitList(*alphas) {
		alpha, _ := strconv.ParseFloat(as, 64)
		pmf := workload.ZipfPMF(*nkeys, alpha)
		for rep := 0; rep < *reps; rep++ {
			salt := fmt.Sprintf("r%d:", rep)
			hs := make([]uint64, *nkeys)
			sizes := make([]float64, *nkeys)
			data := 0.0
			for k := range hs {
				name := workload.KeyName(salt, k)
				hs[k] = hashing.String(name)
				sizes[k] = float64(len(name) + sz.ForKey(hs[k]) + 48)
				data += sizes[k]
			}
			capB := *cacheFrac * data / float64(*n)
			// sampled request sequence for load-aware schemes (same seed as E1)
			z := workload.NewZipf(*nkeys, alpha)
			rng := rand.New(rand.NewSource(int64(1000 + rep)))
			seq := make([]int32, *samples)
			for i := range seq {
				seq[i] = int32(z.Next(rng))
			}
			// popularity the policy sees: exact, or one proxy's sample of est-samples requests
			pol := pmf
			if *estSamples > 0 {
				pol = make([]float64, *nkeys)
				erng := rand.New(rand.NewSource(int64(5000 + rep)))
				for i := 0; i < *estSamples; i++ {
					pol[z.Next(erng)] += 1 / float64(*estSamples)
				}
			}
			for _, ls := range splitList(*lambdas) {
				lam, _ := strconv.ParseFloat(ls, 64)
				p := policy.Params{Lambda: lam, ReadRatio: *readRatio, Mu: muV, Timeout: 0.020, CapBytes: capB, CS2: *cs2, FillTime: *fillTime, Bounded: *bounded}
				for _, scName := range splitList(*schemes) {
					upd := strings.Contains(scName, "+upd")
					sc := strings.TrimSuffix(strings.TrimSuffix(scName, "+upd"), "+shed")
					shedOn := strings.Contains(scName, "+shed")
					markUpd := func(pl [][]policy.KeyShare) {
						if !upd {
							return
						}
						for s := range pl {
							for i := range pl[s] {
								if int(pl[s][i].K) < *updTop {
									pl[s][i].Update = true
								}
							}
						}
					}
					var place [][]policy.KeyShare
					rk, extra := 0, 0
					if sc == "selective" {
						base, _ := router.New("memento", ids(*n), router.Options{})
						homes := make([]int, *nkeys)
						for k, h := range hs {
							homes[k] = base.Lookup(h)
						}
						tg := *target * muV
						if math.IsInf(muV, 1) {
							tg = math.Inf(1)
						}
						// miss ratio of the unreplicated placement, for fill load
						base0 := make([][]policy.KeyShare, *n)
						for k, s := range homes {
							base0[s] = append(base0[s], policy.Share(k, pol[k], *readRatio))
						}
						p0 := p
						p0.Mu = math.Inf(1)
						miss := 1 - policy.Evaluate(base0, sizes, p0).Hit
						place, rk, extra = policy.Selective(homes, hs, pol, *n, p, tg, miss, -1)
						if *prefix && extra > 0 {
							// replicas cost write fan-out: keep the prefix of the replica
							// sequence that the controller's own view predicts is cheapest
							best, bestDB := extra, math.Inf(1)
							for lim := 0; ; lim = max(1, 2*lim) {
								if lim > extra {
									lim = extra
								}
								v, _, _ := policy.Selective(homes, hs, pol, *n, p, tg, miss, lim)
								markUpd(v)
								if shedOn && !math.IsInf(muV, 1) {
									policy.Shed(v, policy.Clone(v), sizes, p, *shedCap*muV)
								}
								if db := policy.Evaluate(v, sizes, p).DBRate; db < bestDB*0.999 {
									best, bestDB = lim, db
								}
								if lim == extra {
									break
								}
							}
							place, rk, extra = policy.Selective(homes, hs, pol, *n, p, tg, miss, best)
						}
						place = policy.Rescale(place, pol, pmf, *readRatio)
					} else {
						r, err := router.New(sc, ids(*n), router.Options{})
						if err != nil {
							log.Fatal(err)
						}
						place = make([][]policy.KeyShare, *n)
						if b, ok := r.(router.Balancer); ok {
							cnt := map[int64]int{}
							for _, k := range seq {
								cnt[int64(k)<<8|int64(b.Route(hs[k]))]++
							}
							kc := map[int32]int{} // servers holding each key
							for key := range cnt {
								kc[int32(key>>8)]++
							}
							for key, c := range cnt {
								s, k := int(key&0xff), int32(key>>8)
								x := policy.Share(int(k), float64(c)/float64(len(seq)), *readRatio)
								if *coherent && kc[k] > 1 {
									// a key spread over several servers has a copy on each;
									// every write must invalidate all of them
									x.Writes = pmf[k] * (1 - *readRatio)
								}
								place[s] = append(place[s], x)
							}
							// keys never sampled still occupy their home
							seen := map[int32]bool{}
							for key := range cnt {
								seen[int32(key>>8)] = true
							}
							for k, h := range hs {
								if !seen[int32(k)] {
									place[r.Lookup(h)] = append(place[r.Lookup(h)], policy.Share(k, pmf[k], *readRatio))
								}
							}
						} else {
							for k, h := range hs {
								s := r.Lookup(h)
								place[s] = append(place[s], policy.Share(k, pmf[k], *readRatio))
							}
						}
					}
					markUpd(place)
					byp := 0
					if shedOn && !math.IsInf(muV, 1) {
						// rank by the policy's view, threshold by measured load
						byp = policy.Shed(place, policy.Rescale(place, pmf, pol, *readRatio), sizes, p, *shedCap*muV)
					}
					res := policy.Evaluate(place, sizes, p)
					muS := "inf"
					if !math.IsInf(muV, 1) {
						muS = f(muV)
					}
					_ = w.Write([]string{scName, f(alpha), f(lam), muS, strconv.Itoa(rep), f(res.Hit), f(res.DBRate),
						f(res.MaxLoad), f(res.MaxRho), f(res.MeanRho), f(res.TimeoutShare), strconv.Itoa(rk), strconv.Itoa(extra), strconv.Itoa(byp)})
					w.Flush()
				}
			}
			log.Printf("model alpha=%g rep=%d done", alpha, rep)
		}
	}
}
