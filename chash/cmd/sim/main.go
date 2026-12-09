// Command sim runs the offline experiments that need only the router code:
//
//	sim e1     static balance of keys and requests (E1)
//	sim remap  remapped-key fractions for join / leave / crash / burst (E3, theory check)
//	sim e4     router cost: lookup time, memory, update time (E4)
//	sim model  analytical cache-tier model and the selective replication policy (paper)
//	sim rjpaper  reproduce the RJ-CH paper's full-bins experiment (validation)
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"log"
	"math"
	"math/rand"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"chash/internal/hashing"
	"chash/internal/stats"
	"chash/router"
	"chash/workload"
)

func f(x float64) string { return strconv.FormatFloat(x, 'g', 6, 64) }

func ids(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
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

func newCSV(path string, header []string) (*csv.Writer, *os.File) {
	fh, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	w := csv.NewWriter(fh)
	_ = w.Write(header)
	return w, fh
}

func keyHashes(nkeys, rep int) []uint64 {
	salt := fmt.Sprintf("r%d:", rep)
	hs := make([]uint64, nkeys)
	for i := range hs {
		hs[i] = hashing.String(workload.KeyName(salt, i))
	}
	return hs
}

// ------------------------------------------------------------------ E1

type e1Task struct {
	scheme string
	n, rep int
	alpha  float64
}

func e1(args []string) {
	fs := flag.NewFlagSet("e1", flag.ExitOnError)
	schemes := fs.String("schemes", "modulo,ring-v10,ring-v100,ring-v500,hrw,maglev,anchor,dx,memento,memento-binomial,memento-jumpback,chbl-e0.05,chbl-e0.25,chbl-e1,rjch-e0.05,rjch-e0.25,rjch-e1,lrh-c4", "schemes")
	ns := fs.String("ns", "8,16,32", "tier sizes")
	alphas := fs.String("alphas", "0.6,0.9,0.99,1.2", "Zipf exponents")
	reps := fs.Int("reps", 5, "repetitions")
	nkeys := fs.Int("keys", 100000, "key-space size")
	nreq := fs.Int("requests", 1000000, "requests per configuration")
	out := fs.String("out", "results/e1_balance.csv", "output")
	_ = fs.Parse(args)

	var tasks []e1Task
	for _, a := range splitList(*alphas) {
		av, _ := strconv.ParseFloat(a, 64)
		for _, ns := range splitList(*ns) {
			n, _ := strconv.Atoi(ns)
			for rep := 0; rep < *reps; rep++ {
				for _, sc := range splitList(*schemes) {
					tasks = append(tasks, e1Task{sc, n, rep, av})
				}
			}
		}
	}
	w, fh := newCSV(*out, []string{"scheme", "n", "alpha", "rep", "key_max_mean", "key_cov", "req_max_mean", "req_cov", "spill_frac", "dup_factor"})
	defer fh.Close()
	var mu sync.Mutex
	ch := make(chan e1Task)
	var wg sync.WaitGroup
	// Request sequences are shared by all schemes with the same (alpha, rep).
	seqCache := map[string][]int32{}
	var seqMu sync.Mutex
	seq := func(alpha float64, rep int) []int32 {
		k := fmt.Sprint(alpha, rep)
		seqMu.Lock()
		defer seqMu.Unlock()
		if s, ok := seqCache[k]; ok {
			return s
		}
		z := workload.NewZipf(*nkeys, alpha)
		r := rand.New(rand.NewSource(int64(1000 + rep)))
		s := make([]int32, *nreq)
		for i := range s {
			s[i] = int32(z.Next(r))
		}
		seqCache[k] = s
		return s
	}
	for wkr := 0; wkr < runtime.NumCPU(); wkr++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for t := range ch {
				hs := keyHashes(*nkeys, t.rep)
				r, err := router.New(t.scheme, ids(t.n), router.Options{})
				if err != nil {
					log.Fatal(err)
				}
				keyLoad := make([]float64, t.n)
				home := make([]int32, *nkeys)
				for i, h := range hs {
					home[i] = int32(r.Lookup(h))
					keyLoad[home[i]]++
				}
				reqLoad := make([]float64, t.n)
				spill := 0
				pairs := map[int64]struct{}{}
				distinct := map[int32]struct{}{}
				_, isBal := r.(router.Balancer)
				for _, k := range seq(t.alpha, t.rep) {
					s := router.Route(r, hs[k])
					reqLoad[s]++
					if isBal {
						if int32(s) != home[k] {
							spill++
						}
						pairs[int64(k)<<16|int64(s)] = struct{}{}
						distinct[k] = struct{}{}
					}
				}
				dup := 1.0
				if isBal {
					dup = float64(len(pairs)) / float64(len(distinct))
				}
				mu.Lock()
				_ = w.Write([]string{t.scheme, strconv.Itoa(t.n), f(t.alpha), strconv.Itoa(t.rep),
					f(stats.MaxOverMean(keyLoad)), f(stats.CoV(keyLoad)), f(stats.MaxOverMean(reqLoad)), f(stats.CoV(reqLoad)),
					f(float64(spill) / float64(*nreq)), f(dup)})
				mu.Unlock()
			}
		}()
	}
	for i, t := range tasks {
		if i%100 == 0 {
			log.Printf("e1 %d/%d", i, len(tasks))
		}
		ch <- t
	}
	close(ch)
	wg.Wait()
	w.Flush()
}

// ---------------------------------------------------------------- remap

func remap(args []string) {
	fs := flag.NewFlagSet("remap", flag.ExitOnError)
	schemes := fs.String("schemes", "modulo,ring-v100,hrw,maglev,anchor,dx,memento,memento-binomial,memento-jumpback,lrh-c4,rjch-e0.25", "schemes")
	ns := fs.String("ns", "8,16,32", "tier sizes")
	reps := fs.Int("reps", 5, "repetitions")
	nkeys := fs.Int("keys", 100000, "key-space size")
	alpha := fs.Float64("alpha", 0.99, "Zipf exponent for request-weighted remapping")
	burst := fs.Int("burst", 3, "servers removed in a burst")
	out := fs.String("out", "results/e3_remap.csv", "output")
	_ = fs.Parse(args)

	w, fh := newCSV(*out, []string{"scheme", "n", "event", "rep", "remap_keys", "ideal_keys", "excess_keys", "remap_weighted", "restore_mismatch"})
	defer fh.Close()
	pmf := workload.ZipfPMF(*nkeys, *alpha)
	for _, ns := range splitList(*ns) {
		n, _ := strconv.Atoi(ns)
		for rep := 0; rep < *reps; rep++ {
			hs := keyHashes(*nkeys, rep)
			rng := rand.New(rand.NewSource(int64(7919 * (rep + 1))))
			perm := rng.Perm(n)
			for _, sc := range splitList(*schemes) {
				for _, ev := range []string{"join", "leave", "burst"} {
					r, err := router.New(sc, ids(n), router.Options{})
					if err != nil {
						log.Fatal(err)
					}
					before := make([]int, len(hs))
					for i, h := range hs {
						before[i] = r.Lookup(h)
					}
					var removed []int
					switch ev {
					case "join":
						err = r.Add(n)
					case "leave":
						removed = []int{perm[0]}
					case "burst":
						removed = append([]int(nil), perm[:*burst]...)
					}
					for _, v := range removed {
						if err == nil {
							err = r.Remove(v)
						}
					}
					if err != nil {
						log.Fatalf("%s %s: %v", sc, ev, err)
					}
					gone := map[int]bool{}
					for _, v := range removed {
						gone[v] = true
					}
					moved, owned, wmoved := 0, 0, 0.0
					for i, h := range hs {
						if gone[before[i]] {
							owned++
						}
						if r.Lookup(h) != before[i] {
							moved++
							wmoved += pmf[i]
						}
					}
					ideal := float64(owned) / float64(len(hs))
					if ev == "join" {
						ideal = 1 / float64(n+1)
					}
					// Restore: undo the change (re-add removed servers in
					// reverse order / remove the joined one) and count keys
					// that do not return to their original server.
					if ev == "join" {
						err = r.Remove(n)
					} else {
						for i := len(removed) - 1; i >= 0 && err == nil; i-- {
							err = r.Add(removed[i])
						}
					}
					mismatch := 0
					if err == nil {
						for i, h := range hs {
							if r.Lookup(h) != before[i] {
								mismatch++
							}
						}
					}
					rf := float64(moved) / float64(len(hs))
					excess := rf - float64(owned)/float64(len(hs))
					if ev == "join" {
						excess = rf - ideal
					}
					_ = w.Write([]string{sc, strconv.Itoa(n), ev, strconv.Itoa(rep), f(rf), f(ideal), f(excess), f(wmoved),
						f(float64(mismatch) / float64(len(hs)))})
				}
			}
		}
	}
	w.Flush()
}

// ------------------------------------------------------------------- E4

var sink int

// timeLookups returns ns per lookup, calibrating the count to ~target.
func timeLookups(fn func(uint64) int, keys []uint64, target time.Duration) float64 {
	ops := 1000
	for {
		start := time.Now()
		s := 0
		for i := 0; i < ops; i++ {
			s += fn(keys[i&(len(keys)-1)])
		}
		sink += s
		el := time.Since(start)
		if el >= target || ops >= 1<<26 {
			return float64(el.Nanoseconds()) / float64(ops)
		}
		if el < time.Millisecond {
			ops *= 10
		} else {
			ops = int(float64(ops) * float64(target) / float64(el) * 1.1)
		}
	}
}

func e4(args []string) {
	fs := flag.NewFlagSet("e4", flag.ExitOnError)
	schemes := fs.String("schemes", "modulo,ring-v100,hrw,maglev,anchor,dx,memento,memento-binomial,memento-jumpback,jump,binomial,jumpback,lrh-c4,chbl-e0.25,rjch-e0.25", "schemes")
	ns := fs.String("ns", "10,100,1000,10000", "cluster sizes")
	removed := fs.String("removed", "0,0.25,0.5,0.75,0.9", "fractions of buckets removed (Anchor, Dx, Memento)")
	reps := fs.Int("reps", 5, "repetitions")
	target := fs.Duration("target", 150*time.Millisecond, "time per lookup measurement")
	out := fs.String("out", "results/e4_cost.csv", "output")
	_ = fs.Parse(args)

	w, fh := newCSV(*out, []string{"scheme", "n", "removed_frac", "working", "rep", "lookup_ns", "memory_bytes", "build_ms", "update_us"})
	defer fh.Close()
	keys := make([]uint64, 1<<20)
	r0 := rand.New(rand.NewSource(42))
	for i := range keys {
		keys[i] = r0.Uint64()
	}
	removable := map[string]bool{"anchor": true, "dx": true, "memento": true, "memento-binomial": true, "memento-jumpback": true}
	for _, ns := range splitList(*ns) {
		n, _ := strconv.Atoi(ns)
		for _, sc := range splitList(*schemes) {
			fracs := []string{"0"}
			if removable[sc] {
				fracs = splitList(*removed)
			}
			for _, fr := range fracs {
				frac, _ := strconv.ParseFloat(fr, 64)
				for rep := 0; rep < *reps; rep++ {
					spec := sc
					if sc == "anchor" || sc == "dx" {
						// Capacity equals the initial size, as in the
						// MementoHash evaluation's removal scenarios.
						spec = fmt.Sprintf("%s-a%d", sc, n)
					}
					runtime.GC()
					start := time.Now()
					r, err := router.New(spec, ids(n), router.Options{})
					if err != nil {
						log.Fatal(err)
					}
					build := time.Since(start)
					rng := rand.New(rand.NewSource(int64(rep + 1)))
					k := int(frac * float64(n))
					for _, v := range rng.Perm(n)[:k] {
						if err := r.Remove(v); err != nil {
							log.Fatal(err)
						}
					}
					var lookup func(uint64) int
					if b, ok := r.(router.Balancer); ok {
						lookup = b.Route
					} else {
						lookup = r.Lookup
					}
					ns := timeLookups(lookup, keys, *target)
					mem := r.MemoryBytes()
					working := len(r.Servers())
					// Update cost: remove then re-add a server (the last one
					// for LIFO-only schemes), averaged over several pairs.
					upd := math.NaN()
					pairs := 0
					live := r.Servers()
					ustart := time.Now()
					for len(live) > 1 && pairs < 50 && (pairs < 2 || time.Since(ustart) < 300*time.Millisecond) {
						v := live[rng.Intn(len(live))]
						if sc == "jump" || sc == "binomial" || sc == "jumpback" {
							v = live[len(live)-1]
						}
						if err := r.Remove(v); err != nil {
							log.Fatal(err)
						}
						if err := r.Add(v); err != nil {
							log.Fatal(err)
						}
						pairs++
					}
					if pairs > 0 {
						upd = float64(time.Since(ustart).Nanoseconds()) / 1000 / float64(2*pairs)
					}
					_ = w.Write([]string{sc, strconv.Itoa(n), f(frac), strconv.Itoa(working), strconv.Itoa(rep),
						f(ns), strconv.Itoa(mem), f(float64(build.Microseconds()) / 1000), f(upd)})
					w.Flush()
				}
			}
			log.Printf("e4 n=%d %s done", n, sc)
		}
	}
}

// rjpaper reproduces the static full-bins experiment of the RJ-CH paper.
func rjpaper(args []string) {
	fs := flag.NewFlagSet("rjpaper", flag.ExitOnError)
	reps := fs.Int("reps", 20, "trials")
	out := fs.String("out", "results/rjch_validation.csv", "output")
	_ = fs.Parse(args)
	w, fh := newCSV(*out, []string{"vnodes", "eps", "rep", "chbl_full", "rjch_full"})
	defer fh.Close()
	for _, v := range []int{1, 100} {
		for _, eps := range []float64{0.1, 0.2, 0.3, 0.5, 1, 2} {
			for rep := 0; rep < *reps; rep++ {
				c := router.PaperFullBins(1000, v, 10000, eps, false, uint64(rep))
				r := router.PaperFullBins(1000, v, 10000, eps, true, uint64(rep))
				_ = w.Write([]string{strconv.Itoa(v), f(eps), strconv.Itoa(rep), f(c), f(r)})
			}
		}
	}
	w.Flush()
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: sim e1|remap|e4 [flags]")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "e1":
		e1(os.Args[2:])
	case "remap":
		remap(os.Args[2:])
	case "e4":
		e4(os.Args[2:])
	case "rjpaper":
		rjpaper(os.Args[2:])
	case "model":
		modelCmd(os.Args[2:])
	case "perkey":
		perkeyCmd(os.Args[2:])
	default:
		log.Fatalf("unknown command %q", os.Args[1])
	}
}
