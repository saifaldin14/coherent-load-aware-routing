package policy

import (
	"math"
	"testing"
)

func cands(home int, n int) []int {
	out := []int{home}
	for s := 0; s < n; s++ {
		if s != home {
			out = append(out, s)
		}
	}
	return out
}

func TestOnlineSpreadsHotKeyAndStopsAtTarget(t *testing.T) {
	o := Online{Mu: 1000, Target: 0.8, ShedCap: 0.9, Timeout: 0.02, Shed: true, Prefix: true}
	base := map[int]float64{0: 1500, 1: 400, 2: 400, 3: 400}
	hit := map[int]float64{0: 0.8, 1: 0.8, 2: 0.8, 3: 0.8}
	keys := []HotKey{{H: 1, Cands: cands(0, 4), Reads: 1000, Writes: 10}}
	repl, loads, cost := o.Plan(base, hit, keys)
	a := repl[1]
	if a == nil || len(a.Servers) < 2 {
		t.Fatalf("hot key not replicated: %+v", repl)
	}
	sum := 0.0
	for _, r := range a.Reads {
		sum += r
	}
	if math.Abs(sum-1000) > 1e-6 {
		t.Fatalf("reads not conserved: %v", a.Reads)
	}
	for s, l := range loads {
		if l > 0.9*1000+1 {
			t.Fatalf("server %d still overloaded: %v", s, l)
		}
	}
	if cost >= o.Cost(base, hit) {
		t.Fatal("plan should reduce predicted cost")
	}
}

func TestOnlineWriteHeavyKeyIsNotReplicated(t *testing.T) {
	// Replicating a key whose writes are as frequent as its reads only adds
	// invalidations; with every server already near capacity the cheapest
	// prefix is to replicate nothing.
	o := Online{Mu: 1000, Target: 0.8, ShedCap: 0.9, Timeout: 0.02, Shed: true, Prefix: true}
	base := map[int]float64{0: 950, 1: 880, 2: 880, 3: 880}
	hit := map[int]float64{0: 0.8, 1: 0.8, 2: 0.8, 3: 0.8}
	keys := []HotKey{{H: 1, Cands: cands(0, 4), Reads: 120, Writes: 120}}
	repl, _, _ := o.Plan(base, hit, keys)
	if len(repl) != 0 {
		t.Fatalf("expected no replicas, got %+v", repl[1])
	}
}
