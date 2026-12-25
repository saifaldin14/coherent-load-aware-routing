package main

import (
	"bytes"
	"strings"
	"testing"

	"chash/workload"
)

// An empty cache gains nothing from updating a key that is written before it is
// first read; allocating does.
func TestActionsFromEmptyCache(t *testing.T) {
	w := workload.Request{H: 1, Op: workload.Set, Size: 10}
	for act, want := range []bool{false, false, true} {
		c := newLRU(1000)
		write(c, w, act)
		if c.Get(1) != want {
			t.Errorf("action %d: hit %v, want %v", act, !want, want)
		}
	}
}

// The adaptive cache must end up with the better policy on a workload where
// updating wins (write, read, write, read) and where it loses (written keys are
// never read again and push out read ones).
func TestAdaptiveFollowsBetterPolicy(t *testing.T) {
	get := func(h uint64) workload.Request { return workload.Request{H: h, Op: workload.Get, Size: 10} }
	set := func(h uint64) workload.Request { return workload.Request{H: h, Op: workload.Set, Size: 10} }
	run := func(reqs []workload.Request, capacity int64) *adaptive {
		a := newAdaptive(nil, capacity, 8)
		for _, r := range reqs {
			a.step(r, true)
		}
		return a
	}
	var win, lose []workload.Request
	for i := 0; i < 200_000; i++ {
		k := uint64(i % 1000)
		win = append(win, set(k), get(k))
	}
	for i := 0; i < 200_000; i++ {
		// One read then one write of a key that never returns; reads cycle over 1,000 keys.
		k := uint64(1_000_000 + i)
		lose = append(lose, get(uint64(i%1000)), get(k), set(k))
	}
	if a := run(win, 1<<20); int(a.ch.Action()) == actDelete {
		t.Error("update wins but the cache deletes")
	}
	if a := run(lose, 58*1500); int(a.ch.Action()) != actDelete {
		t.Error("delete wins but the cache updates")
	}
}

func TestCausesOfMisses(t *testing.T) {
	get := func(h uint64) workload.Request { return workload.Request{H: h, Op: workload.Get, Size: 10} }
	set := func(h uint64) workload.Request { return workload.Request{H: h, Op: workload.Set, Size: 10} }
	var b bytes.Buffer
	// Key 1: cold miss, then a write removes its copy. Key 2: written before any read.
	causes(&b, "x", []workload.Request{get(1), set(1), get(1), set(2), set(2), get(2), get(2)}, 1000, 0, []float64{1})
	if !strings.HasPrefix(b.String(), "x,1.00,4,3,3,2,1,1,1,1,") {
		t.Fatalf("got %s", b.String())
	}
}
