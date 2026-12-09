package router

import (
	"fmt"
	"math"
	"math/rand"
	"testing"

	"chash/internal/hashing"
)

const testKeys = 200000

func keys(n int, salt string) []uint64 {
	out := make([]uint64, n)
	for i := range out {
		out[i] = hashing.String(fmt.Sprintf("%skey:%d", salt, i))
	}
	return out
}

func ids(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}

func mapping(r Router, ks []uint64) []int {
	out := make([]int, len(ks))
	for i, k := range ks {
		out[i] = r.Lookup(k)
	}
	return out
}

// arbitrary-removal schemes and their balance tolerance (max/mean keys).
var arbitrarySchemes = map[string]float64{
	"modulo":           1.06,
	"ring-v100":        1.45,
	"hrw":              1.06,
	"maglev":           1.06,
	"anchor":           1.06,
	"dx":               1.06,
	"memento":          1.06,
	"memento-binomial": 1.10,
	"memento-jumpback": 1.06,
	"lrh-c4":           1.30,
	"rjch-e0.25":       1.06,
}

var lifoSchemes = []string{"jump", "binomial", "jumpback"}

func maxOverMean(m []int, servers []int) float64 {
	counts := map[int]int{}
	for _, s := range m {
		counts[s]++
	}
	mx := 0
	for _, s := range servers {
		if counts[s] > mx {
			mx = counts[s]
		}
	}
	return float64(mx) / (float64(len(m)) / float64(len(servers)))
}

func TestBalance(t *testing.T) {
	ks := keys(testKeys, "bal")
	for spec, tol := range arbitrarySchemes {
		for _, n := range []int{10, 33} {
			r, err := New(spec, ids(n), Options{})
			if err != nil {
				t.Fatal(err)
			}
			if got := maxOverMean(mapping(r, ks), r.Servers()); got > tol {
				t.Errorf("%s n=%d: max/mean %.3f > %.3f", spec, n, got, tol)
			}
		}
	}
	for _, spec := range lifoSchemes {
		for _, n := range []int{10, 33, 64} {
			r, _ := New(spec, ids(n), Options{})
			tol := 1.06
			if spec == "binomial" {
				tol = 1.10
			}
			if got := maxOverMean(mapping(r, ks), r.Servers()); got > tol {
				t.Errorf("%s n=%d: max/mean %.3f > %.3f", spec, n, got, tol)
			}
		}
	}
}

// TestMinimalDisruption removes arbitrary servers one at a time: only keys of
// the removed server may move, and they must land on working servers.
func TestMinimalDisruption(t *testing.T) {
	ks := keys(50000, "md")
	rng := rand.New(rand.NewSource(1))
	for spec := range arbitrarySchemes {
		if spec == "modulo" || spec == "maglev" {
			continue
		}
		r, _ := New(spec, ids(20), Options{})
		before := mapping(r, ks)
		for step := 0; step < 8; step++ {
			live := r.Servers()
			victim := live[rng.Intn(len(live))]
			if err := r.Remove(victim); err != nil {
				t.Fatalf("%s: %v", spec, err)
			}
			after := mapping(r, ks)
			alive := map[int]bool{}
			for _, s := range r.Servers() {
				alive[s] = true
			}
			for i := range ks {
				if before[i] != victim && after[i] != before[i] {
					t.Fatalf("%s: key %d moved %d->%d after removing %d", spec, i, before[i], after[i], victim)
				}
				if !alive[after[i]] {
					t.Fatalf("%s: key mapped to dead server %d", spec, after[i])
				}
			}
			before = after
		}
	}
}

// TestMonotonicity adds servers: keys may only move to the new server.
func TestMonotonicity(t *testing.T) {
	ks := keys(50000, "mono")
	specs := []string{"ring-v100", "hrw", "anchor-a64", "dx-a64", "memento", "memento-binomial", "memento-jumpback", "jump", "binomial", "jumpback", "rjch-e0.25"}
	for _, spec := range specs {
		r, _ := New(spec, ids(10), Options{})
		before := mapping(r, ks)
		for id := 10; id < 40; id++ {
			if err := r.Add(id); err != nil {
				t.Fatalf("%s: %v", spec, err)
			}
			after := mapping(r, ks)
			moved := 0
			for i := range ks {
				if after[i] != before[i] {
					moved++
					if after[i] != id {
						t.Fatalf("%s: key %d moved %d->%d when adding %d", spec, i, before[i], after[i], id)
					}
				}
			}
			ideal := float64(len(ks)) / float64(len(r.Servers()))
			if math.Abs(float64(moved)-ideal) > 0.25*ideal {
				t.Errorf("%s: adding %d moved %d keys, ideal %.0f", spec, id, moved, ideal)
			}
			before = after
		}
	}
}

// TestRemoveThenAddRestores checks that LIFO restoration (Anchor, Memento)
// returns the exact original mapping after a series of arbitrary removals.
func TestRemoveThenAddRestores(t *testing.T) {
	ks := keys(30000, "restore")
	for _, spec := range []string{"anchor", "memento", "memento-binomial", "memento-jumpback"} {
		r, _ := New(spec, ids(16), Options{})
		orig := mapping(r, ks)
		removed := []int{3, 11, 0, 15, 7}
		for _, s := range removed {
			if err := r.Remove(s); err != nil {
				t.Fatal(err)
			}
		}
		// Re-adding in reverse order hands each server back its old bucket.
		for i := len(removed) - 1; i >= 0; i-- {
			if err := r.Add(removed[i]); err != nil {
				t.Fatal(err)
			}
		}
		got := mapping(r, ks)
		for i := range ks {
			if got[i] != orig[i] {
				t.Fatalf("%s: key %d not restored (%d vs %d)", spec, i, got[i], orig[i])
			}
		}
	}
}

// TestRemapFractionMatchesTheory validates removals against the ideal 1/N
// (consistent schemes) and (N-1)/N (modulo).
func TestRemapFractionMatchesTheory(t *testing.T) {
	ks := keys(testKeys, "theory")
	n := 16
	for _, spec := range []string{"modulo", "ring-v100", "hrw", "maglev", "anchor", "dx", "memento"} {
		r, _ := New(spec, ids(n), Options{})
		before := mapping(r, ks)
		_ = r.Remove(5)
		after := mapping(r, ks)
		moved := 0
		for i := range ks {
			if before[i] != after[i] {
				moved++
			}
		}
		frac := float64(moved) / float64(len(ks))
		switch spec {
		case "modulo":
			if math.Abs(frac-float64(n-1)/float64(n)) > 0.05 {
				t.Errorf("modulo remap %.3f, expected about %.3f", frac, float64(n-1)/float64(n))
			}
		case "maglev":
			// Maglev trades a little extra disruption for balance.
			if frac < 1.0/float64(n)*0.8 || frac > 1.0/float64(n)*2 {
				t.Errorf("maglev remap %.4f out of range", frac)
			}
		case "ring-v100":
			if frac < 0.3/float64(n) || frac > 2.0/float64(n) {
				t.Errorf("ring remap %.4f out of range", frac)
			}
		default:
			if math.Abs(frac-1.0/float64(n)) > 0.15/float64(n) {
				t.Errorf("%s remap %.4f, expected about %.4f", spec, frac, 1.0/float64(n))
			}
		}
	}
}

// TestBoundedLoad checks the CH-BL / RJ-CH guarantee: no server exceeds
// ceil((1+eps)*m/n) requests in the window, even under extreme skew.
func TestBoundedLoad(t *testing.T) {
	for _, spec := range []string{"chbl-e0.25-w1000", "rjch-e0.25-w1000", "chbl-e0.05-w1000", "rjch-e1-w1000"} {
		r, _ := New(spec, ids(16), Options{})
		b := r.(Balancer)
		eps := map[string]float64{"chbl-e0.25-w1000": 0.25, "rjch-e0.25-w1000": 0.25, "chbl-e0.05-w1000": 0.05, "rjch-e1-w1000": 1}[spec]
		hot := hashing.String("hot")
		rng := rand.New(rand.NewSource(2))
		window := make([]int, 0, 1000)
		for i := 0; i < 20000; i++ {
			k := hot
			if rng.Intn(2) == 0 {
				k = rng.Uint64()
			}
			s := b.Route(k)
			window = append(window, s)
			if len(window) > 1000 {
				window = window[1:]
			}
			counts := map[int]int{}
			for _, x := range window {
				counts[x]++
			}
			limit := int(math.Ceil((1 + eps) * float64(len(window)) / 16))
			if counts[s] > limit {
				t.Fatalf("%s: server %d has %d > %d", spec, s, counts[s], limit)
			}
		}
	}
}

func TestLIFORejectsArbitraryRemoval(t *testing.T) {
	r, _ := New("jump", ids(8), Options{})
	if err := r.Remove(3); err != ErrUnsupported {
		t.Fatalf("expected ErrUnsupported, got %v", err)
	}
	if err := r.Remove(7); err != nil {
		t.Fatal(err)
	}
}

// TestJumpBackMatchesJumpDistribution compares JumpBackHash and BinomialHash
// with Jump on the fraction of keys that move when growing n -> n+1.
func TestInnerFunctionsGrowth(t *testing.T) {
	ks := keys(100000, "grow")
	for _, f := range []func(uint64, int) int{JumpHash, JumpBackHash, BinomialHash} {
		for _, n := range []int{7, 8, 9, 31, 100} {
			moved := 0
			for _, k := range ks {
				a, b := f(k, n), f(k, n+1)
				if a != b {
					moved++
					if b != n {
						t.Fatalf("n=%d: key moved to %d not new bucket", n, b)
					}
				}
			}
			ideal := float64(len(ks)) / float64(n+1)
			if math.Abs(float64(moved)-ideal) > 0.1*ideal {
				t.Errorf("n=%d moved %d ideal %.0f", n, moved, ideal)
			}
		}
	}
}

func BenchmarkLookup(b *testing.B) {
	ks := keys(1<<16, "bench")
	for _, spec := range []string{"modulo", "ring-v100", "hrw", "maglev", "anchor", "dx", "memento", "memento-binomial", "memento-jumpback", "jump", "lrh-c4"} {
		r, _ := New(spec, ids(100), Options{})
		b.Run(spec, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				r.Lookup(ks[i&(1<<16-1)])
			}
		})
	}
}

// TestRJCHReproducesPaper checks the published effect: at eps=0.3 with one
// ring point per bin, RJ-CH leaves far fewer bins full than CH-BL (the paper
// reports about 25% versus 60%).
func TestRJCHReproducesPaper(t *testing.T) {
	c, r := 0.0, 0.0
	for seed := uint64(0); seed < 5; seed++ {
		c += PaperFullBins(1000, 1, 10000, 0.3, false, seed) / 5
		r += PaperFullBins(1000, 1, 10000, 0.3, true, seed) / 5
	}
	if r >= c || c < 0.4 || r > 0.4 {
		t.Fatalf("full bins: CH-BL %.2f RJ-CH %.2f", c, r)
	}
	t.Logf("full bins at eps=0.3: CH-BL %.2f, RJ-CH %.2f", c, r)
}

// TestCHBLBoundedStaysInCandidates checks that bounded CH-BL routes every
// request to one of the key's first c distinct ring successors (home first),
// so a writer that invalidates that set reaches every copy.
func TestCHBLBoundedStaysInCandidates(t *testing.T) {
	r, _ := New("chbl-e0.25-w1000", ids(16), Options{})
	b := r.(BoundedBalancer)
	hot := hashing.String("hot")
	rng := rand.New(rand.NewSource(3))
	seen := map[int]bool{}
	for i := 0; i < 20000; i++ {
		k := hot
		if rng.Intn(2) == 0 {
			k = rng.Uint64()
		}
		cs := b.Candidates(k, 3)
		if len(cs) != 3 || cs[0] != r.Lookup(k) || cs[0] == cs[1] || cs[1] == cs[2] || cs[0] == cs[2] {
			t.Fatalf("bad candidates %v (home %d)", cs, r.Lookup(k))
		}
		s := b.RouteBounded(k, 3)
		if s != cs[0] && s != cs[1] && s != cs[2] {
			t.Fatalf("routed to %d outside %v", s, cs)
		}
		if k == hot {
			seen[s] = true
		}
	}
	if len(seen) < 2 {
		t.Fatalf("hot key never spread: %v", seen)
	}
}
