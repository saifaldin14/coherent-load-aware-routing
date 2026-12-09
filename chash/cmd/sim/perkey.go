package main

// sim perkey: the per-key write-treatment model (paper Phase 6b).
//
// For each workload (reads Zipf(alpha), writes Zipf(alphaW) over keys whose
// write rank is linked to the read rank with correlation rho) it computes
// every server's characteristic time with the Che approximation under
// whole-key placement, takes the K hottest keys (by reads + writes) as the
// decision set, prices the other keys as single copies with delete
// invalidation, and evaluates the per-key planner against single-policy
// designs under the same cost model:
//
//	fb          every key D (Facebook memcache: delete on write)
//	upd         hot keys U (in-place update, one copy)
//	evcache     hot keys on 2 copies, writes update both (EVCache-style)
//	pegasus+upd hot keys replicated to balance load (Pegasus/TAO-style), updated in place
//	pk          per-key choice among N, D, U, R_m
//	pk-noN, pk-noR, pk-noupd  ablations of the per-key choice
//
// With -export it writes each instance as JSON for the MILP oracle
// (scripts/pk_milp.py).

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"

	"chash/internal/policy"
	"chash/router"
	"chash/workload"
)

type pkExport struct {
	Params  map[string]float64            `json:"params"`
	Servers map[string]policy.PKServer    `json:"servers"`
	Base    map[string]float64            `json:"base"`
	TailDB  float64                       `json:"tail_db"`
	Keys    []pkExportKey                 `json:"keys"`
	Choices map[string]map[string]string  `json:"choices"` // policy -> key -> "T:m"
	DB      map[string]float64            `json:"db"`
	Extra   map[string]map[string]float64 `json:"extra,omitempty"`
}

type pkExportKey struct {
	H       string        `json:"h"`
	R       float64       `json:"r"`
	W       float64       `json:"w"`
	Options []pkExportOpt `json:"options"`
}

type pkExportOpt struct {
	C   string       `json:"c"`
	DB  float64      `json:"db"`
	Ops [][2]float64 `json:"ops"`
}

func choiceStr(c policy.Choice) string { return c.T.String() + ":" + strconv.Itoa(c.M) }

func perkeyCmd(args []string) {
	fs := flag.NewFlagSet("perkey", flag.ExitOnError)
	n := fs.Int("n", 16, "servers")
	mu := fs.Float64("mu", 2000, "per-server capacity (ops/s)")
	nkeys := fs.Int("keys", 1000000, "keys")
	alphas := fs.String("alphas", "0.99", "read Zipf exponents")
	alphaWs := fs.String("alphaws", "0.99", "write Zipf exponents")
	rhos := fs.String("rhos", "1,0.5,0", "read/write rank correlations")
	reads := fs.String("reads", "0.94", "read ratios")
	lambdas := fs.String("lambdas", "20000", "offered loads")
	reps := fs.Int("reps", 3, "key-hash seeds")
	cacheFrac := fs.Float64("cache-frac", 0.25, "cache as a fraction of data bytes")
	sizesPath := fs.String("sizes", "data/value_sizes_cluster34.txt", "value sizes")
	hotPer := fs.Int("hot", 64, "decision keys per server")
	maxCopies := fs.Int("max-copies", 8, "maximum copies")
	fillTime := fs.Float64("fill-time", 0.006, "refill time (s)")
	shedCap := fs.Float64("shed-cap", 0.9, "shedding cap (fraction of mu)")
	export := fs.String("export", "", "directory for MILP instances (empty = none)")
	out := fs.String("out", "results/perkey_model.csv", "output CSV")
	_ = fs.Parse(args)

	sz, err := workload.LoadSizes(*sizesPath)
	if err != nil {
		log.Fatal(err)
	}
	if *export != "" {
		_ = os.MkdirAll(*export, 0o755)
	}
	w, fh := newCSV(*out, []string{"alpha", "alpha_w", "rho", "read", "lambda", "rep", "policy", "db", "hot_db", "n_N", "n_D", "n_U", "n_R", "extra_copies", "max_rho"})
	defer fh.Close()
	pols := []string{"fb", "upd", "evcache", "pegasus+upd", "pk", "pk-noN", "pk-noR", "pk-noupd"}
	for _, as := range splitList(*alphas) {
		alpha, _ := strconv.ParseFloat(as, 64)
		for _, aws := range splitList(*alphaWs) {
			alphaW, _ := strconv.ParseFloat(aws, 64)
			for _, rs := range splitList(*rhos) {
				rho, _ := strconv.ParseFloat(rs, 64)
				for _, rds := range splitList(*reads) {
					rd, _ := strconv.ParseFloat(rds, 64)
					for rep := 0; rep < *reps; rep++ {
						salt := fmt.Sprintf("r%d:", rep)
						g := workload.NewDecoupled(int64(1000+rep), *nkeys, alpha, alphaW, rho, rd, sz, salt)
						pr, pw := g.Rates(alpha, alphaW)
						base0, _ := router.New("memento", ids(*n), router.Options{})
						hs := make([]uint64, *nkeys)
						homes := make([]int, *nkeys)
						sizes := make([]float64, *nkeys)
						data := 0.0
						for k := range hs {
							r := g.Key(k)
							hs[k] = r.H
							homes[k] = base0.Lookup(r.H)
							sizes[k] = float64(len(r.Key) + r.Size + 48)
							data += sizes[k]
						}
						capB := *cacheFrac * data / float64(*n)
						for _, ls := range splitList(*lambdas) {
							lam, _ := strconv.ParseFloat(ls, 64)
							runPerKey(*n, *mu, lam, alpha, alphaW, rho, rd, rep, pr, pw, hs, homes, sizes, capB,
								*hotPer, *maxCopies, *fillTime, *shedCap, pols, w, *export)
							w.Flush()
						}
					}
					log.Printf("perkey alpha=%g alphaW=%g rho=%g read=%g done", alpha, alphaW, rho, rd)
				}
			}
		}
	}
}

func runPerKey(n int, mu, lam, alpha, alphaW, rho, rd float64, rep int, pr, pw []float64, hs []uint64, homes []int,
	sizes []float64, capB float64, hotPer, maxCopies int, fillTime, shedCap float64, pols []string, w interface{ Write([]string) error }, export string) {
	rdr := make([]float64, len(pr))
	wrr := make([]float64, len(pw))
	for k := range pr {
		rdr[k], wrr[k] = pr[k]*lam, pw[k]*lam
	}
	pk, base, hot, tailDB := policy.PKInstance(n, mu, fillTime, shedCap, maxCopies, rdr, wrr, hs, homes, sizes, capB, hotPer)
	srv := pk.Servers
	nh := len(hot)
	// Single-policy choices.
	fixed := func(f func(k *policy.PKKey) policy.Choice) map[uint64]policy.Choice {
		m := make(map[uint64]policy.Choice, nh)
		for i := range hot {
			m[hot[i].H] = f(&hot[i])
		}
		return m
	}
	results := map[string]map[uint64]policy.Choice{}
	for _, pol := range pols {
		var ch map[uint64]policy.Choice
		switch pol {
		case "fb":
			ch = fixed(func(*policy.PKKey) policy.Choice { return policy.Choice{T: policy.TreatD, M: 1} })
		case "upd":
			ch = fixed(func(*policy.PKKey) policy.Choice { return policy.Choice{T: policy.TreatU, M: 1} })
		case "evcache":
			ch = fixed(func(*policy.PKKey) policy.Choice { return policy.Choice{T: policy.TreatR, M: 2} })
		case "pegasus+upd":
			ch = pegasusUpd(pk, base, hot, mu, n)
		default:
			p2 := *pk
			switch pol {
			case "pk-noN":
				p2.Allowed = func(k *policy.PKKey) []policy.Choice { return dropT(pk.Choices(k), policy.TreatN) }
			case "pk-noR":
				p2.Allowed = func(k *policy.PKKey) []policy.Choice { return dropT(pk.Choices(k), policy.TreatR) }
			case "pk-noupd":
				p2.Allowed = func(*policy.PKKey) []policy.Choice {
					return []policy.Choice{{T: policy.TreatN, M: 1}, {T: policy.TreatD, M: 1}}
				}
			}
			ch = p2.Plan(base, hot, nil).Choice
		}
		results[pol] = ch
		hotDB := pk.Objective(base, hot, ch)
		cnt := map[policy.Treatment]int{}
		extra := 0
		for _, c := range ch {
			cnt[c.T]++
			if c.T == policy.TreatR {
				extra += c.M - 1
			}
		}
		maxRho := maxLoad(pk, base, hot, ch) / mu
		_ = w.Write([]string{f(alpha), f(alphaW), f(rho), f(rd), f(lam), strconv.Itoa(rep), pol, f(tailDB + hotDB), f(hotDB),
			strconv.Itoa(cnt[policy.TreatN]), strconv.Itoa(cnt[policy.TreatD]), strconv.Itoa(cnt[policy.TreatU]),
			strconv.Itoa(cnt[policy.TreatR]), strconv.Itoa(extra), f(maxRho)})
	}
	if export != "" {
		ex := pkExport{
			Params:  map[string]float64{"mu": mu, "shed_cap": shedCap, "timeout": 0.02, "lambda": lam, "alpha": alpha, "alpha_w": alphaW, "rho": rho, "read": rd, "rep": float64(rep)},
			Servers: map[string]policy.PKServer{}, Base: map[string]float64{}, TailDB: tailDB,
			Choices: map[string]map[string]string{}, DB: map[string]float64{},
		}
		for s, v := range srv {
			if math.IsInf(v.T, 1) {
				v.T = 1e12
			}
			ex.Servers[strconv.Itoa(s)] = v
		}
		for s, b := range base {
			ex.Base[strconv.Itoa(s)] = b
		}
		for i := range hot {
			k := &hot[i]
			ek := pkExportKey{H: strconv.FormatUint(k.H, 10), R: k.R, W: k.W}
			opts := pk.Choices(k)
			for _, ch := range results { // include choices a baseline used beyond MaxCopies
				c := ch[k.H]
				found := false
				for _, x := range opts {
					found = found || x == c
				}
				if !found {
					opts = append(opts, c)
				}
			}
			for _, c := range opts {
				db, ops := pk.Cost(k, c, nil, nil) // equal split for R
				o := pkExportOpt{C: choiceStr(c), DB: db}
				for _, x := range ops {
					o.Ops = append(o.Ops, [2]float64{float64(x.S), x.Ops})
				}
				ek.Options = append(ek.Options, o)
			}
			ex.Keys = append(ex.Keys, ek)
		}
		for pol, ch := range results {
			m := map[string]string{}
			for h, c := range ch {
				m[strconv.FormatUint(h, 10)] = choiceStr(c)
			}
			ex.Choices[pol] = m
			ex.DB[pol] = pk.Objective(base, hot, ch)
		}
		name := fmt.Sprintf("a%g_aw%g_rho%g_r%g_l%g_rep%d.json", alpha, alphaW, rho, rd, lam, rep)
		b, _ := json.Marshal(ex)
		if err := os.WriteFile(filepath.Join(export, name), b, 0o644); err != nil {
			log.Fatal(err)
		}
	}
}

func dropT(cs []policy.Choice, t policy.Treatment) []policy.Choice {
	out := cs[:0:0]
	for _, c := range cs {
		if c.T != t {
			out = append(out, c)
		}
	}
	return out
}

// pegasusUpd replicates hot keys towards balanced load (Pegasus/TAO-style:
// the replica count follows load, not the per-key cost) and updates copies in
// place; the n log n hottest keys are eligible.
func pegasusUpd(pk *policy.PK, base map[int]float64, hot []policy.PKKey, mu float64, n int) map[uint64]policy.Choice {
	loads := map[int]float64{}
	for s, b := range base {
		loads[s] = b
	}
	limit := int(float64(n) * math.Log2(float64(n)))
	var hk []policy.HotKey
	ch := map[uint64]policy.Choice{}
	for i := range hot {
		k := &hot[i]
		ch[k.H] = policy.Choice{T: policy.TreatU, M: 1}
		_, ops := pk.Cost(k, policy.Choice{T: policy.TreatU, M: 1}, nil, nil)
		if i < limit {
			loads[k.Cands[0]] += ops[0].Ops - 2*k.W
			hk = append(hk, policy.HotKey{H: k.H, Cands: k.Cands, Reads: ops[0].Ops - 2*k.W, Writes: k.W})
			loads[k.Cands[0]] += 2 * k.W
		} else {
			loads[k.Cands[0]] += ops[0].Ops
		}
	}
	o := policy.Online{Mu: mu, Target: 0.8, ShedCap: 0.9, Timeout: 0.02, Balance: true, UpdateMode: true}
	repl, _, _ := o.Plan(loads, map[int]float64{}, hk)
	for h, a := range repl {
		if len(a.Servers) > 1 {
			ch[h] = policy.Choice{T: policy.TreatR, M: len(a.Servers)}
		}
	}
	return ch
}

func maxLoad(pk *policy.PK, base map[int]float64, keys []policy.PKKey, ch map[uint64]policy.Choice) float64 {
	loads := map[int]float64{}
	for s, b := range base {
		loads[s] = b
	}
	for i := range keys {
		_, ops := pk.Cost(&keys[i], ch[keys[i].H], loads, nil)
		for _, o := range ops {
			loads[o.S] += o.Ops
		}
	}
	m := 0.0
	for _, l := range loads {
		m = math.Max(m, l)
	}
	return m
}
