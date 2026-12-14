package main

import (
	"math/rand"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"chash/internal/hashing"
	"chash/internal/policy"
	"chash/router"
)

func TestCandidatesMatchPolicy(t *testing.T) {
	members := []int{0, 1, 2, 3, 5, 8, 13, 21, 34, 55}
	for k := 0; k < 2000; k++ {
		h := hashing.Mix(uint64(k), 99)
		want := policy.Candidates(h, members)
		for d := 1; d <= len(members); d++ {
			got := candidates(h, d, members)
			for i := range got {
				if got[i] != want[i] {
					t.Fatalf("key %d d=%d: %v vs %v", k, d, got, want[:d])
				}
			}
		}
	}
}

func TestPlanCompileWeights(t *testing.T) {
	pl := &Plan{Hot: map[string]*hotKey{"42": {S: []int{3, 7}, W: []float64{1, 3}}}, Theta: map[string]float32{"7": 2.5}}
	if err := pl.compile(); err != nil {
		t.Fatal(err)
	}
	hk := pl.hot[42]
	if hk == nil || hk.cum[0] != 0.25 || hk.cum[1] != 1 || pl.theta[7] != 2.5 {
		t.Fatalf("bad compile: %+v %v", hk, pl.theta[7])
	}
}

func TestFlightGroupIsFreshAndCoalesces(t *testing.T) {
	var db, calls atomic.Int64
	var n atomic.Int64
	g := &flightGroup{m: map[uint64]*flight{}, coalesced: &n}
	stop := make(chan struct{})
	go func() { // a writer advancing the database version
		for {
			select {
			case <-stop:
				return
			default:
				db.Add(1)
				time.Sleep(50 * time.Microsecond)
			}
		}
	}()
	var wg sync.WaitGroup
	for r := 0; r < 200; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				before := db.Load() // acknowledged before this read arrived
				v, _ := g.do(7, func() ([]byte, error) {
					calls.Add(1)
					snap := db.Load()
					time.Sleep(time.Millisecond)
					return []byte(strconv.FormatInt(snap, 10)), nil
				})
				got, _ := strconv.ParseInt(string(v), 10, 64)
				if got < before {
					t.Errorf("stale: got %d, acknowledged %d before arrival", got, before)
					return
				}
			}
		}()
	}
	wg.Wait()
	close(stop)
	if c := calls.Load(); c >= 4000 || n.Load() == 0 {
		t.Fatalf("expected coalescing: %d database reads for 4000 requests", c)
	}
}

// TestStalePlanFallsBack checks that a proxy whose plan is older than the
// grace period reads hot keys from their home and invalidates every member,
// because replicas added by newer plans are unknown to it.
func TestStalePlanFallsBack(t *testing.T) {
	ids := []int{0, 1, 2, 3}
	p := &sproxy{view: map[int]string{0: "a", 1: "b", 2: "c", 3: "d"}, planGrace: time.Second, spread: newSpreadMap()}
	r, _ := router.New("memento", ids, router.Options{})
	p.r, p.kind, p.scheme = r, kindPlan, "plan"
	p.setMembersLocked()
	h := hashing.String("hot")
	home := r.Lookup(h)
	other := (home + 1) % 4
	pl := &Plan{Hot: map[string]*hotKey{strconv.FormatUint(h, 10): {S: []int{home, other}, W: []float64{0, 1}}}}
	if err := pl.compile(); err != nil {
		t.Fatal(err)
	}
	p.plan.Store(pl)
	rng := rand.New(rand.NewSource(1))

	p.planAt.Store(time.Now().UnixNano())
	if s, _ := p.route(h, rng); s != other {
		t.Fatalf("fresh plan: read from %d, want replica %d", s, other)
	}
	if c := p.copies(h); len(c) != 2 {
		t.Fatalf("fresh plan: invalidate %v, want home and replica", c)
	}

	p.planAt.Store(time.Now().Add(-2 * time.Second).UnixNano())
	if s, _ := p.route(h, rng); s != home {
		t.Fatalf("stale plan: read from %d, want home %d", s, home)
	}
	if c := p.copies(h); len(c) != 4 {
		t.Fatalf("stale plan: invalidate %v, want all members", c)
	}
}

// TestPlanOrderingAndRestart checks that a proxy without a plan (just
// started) invalidates every member and reads from the home, and that an
// older or repeated plan is rejected without refreshing the plan's age.
func TestPlanOrderingAndRestart(t *testing.T) {
	ids := []int{0, 1, 2, 3}
	p := &sproxy{view: map[int]string{0: "a", 1: "b", 2: "c", 3: "d"}, planGrace: time.Second, spread: newSpreadMap()}
	r, _ := router.New("memento", ids, router.Options{})
	p.r, p.kind, p.scheme = r, kindPlan, "plan"
	p.setMembersLocked()
	h := hashing.String("hot")
	if c := p.copies(h); len(c) != 4 {
		t.Fatalf("no plan yet: invalidate %v, want all members", c)
	}
	mk := func(ver int) *Plan {
		pl := &Plan{Ver: ver, Hot: map[string]*hotKey{}}
		if err := pl.compile(); err != nil {
			t.Fatal(err)
		}
		return pl
	}
	if !p.installPlan(mk(10)) {
		t.Fatal("first plan rejected")
	}
	at := p.planAt.Load()
	time.Sleep(time.Millisecond)
	for _, v := range []int{9, 10} {
		if p.installPlan(mk(v)) {
			t.Fatalf("plan %d accepted after plan 10", v)
		}
	}
	if p.plan.Load().Ver != 10 || p.planAt.Load() != at {
		t.Fatal("an old plan replaced the current one or refreshed its age")
	}
	if !p.installPlan(mk(11)) {
		t.Fatal("newer plan rejected")
	}
}

// TestAllFlagInvalidatesEveryMember checks that a plan with All set (sent
// right after a controller start or reset) makes writes maintain every server.
func TestAllFlagInvalidatesEveryMember(t *testing.T) {
	ids := []int{0, 1, 2, 3}
	p := &sproxy{view: map[int]string{0: "a", 1: "b", 2: "c", 3: "d"}, planGrace: time.Second, spread: newSpreadMap()}
	r, _ := router.New("memento", ids, router.Options{})
	p.r, p.kind, p.scheme = r, kindPlan, "plan"
	p.setMembersLocked()
	pl := &Plan{Ver: 1, Hot: map[string]*hotKey{}, All: true}
	if err := pl.compile(); err != nil {
		t.Fatal(err)
	}
	p.installPlan(pl)
	if c := p.copies(hashing.String("k")); len(c) != 4 {
		t.Fatalf("all flag: invalidate %v, want every member", c)
	}
}

// TestStartupHasNoTrustedPlan checks that a proxy process that starts (as
// opposed to the harness's CONFIG after emptying every cache) trusts no plan:
// it must maintain every server until the controller's first plan, since other
// proxies may be reading replicas it does not know.
func TestStartupHasNoTrustedPlan(t *testing.T) {
	p := &sproxy{view: map[int]string{0: "a", 1: "b", 2: "c", 3: "d"}, planGrace: time.Second, spread: newSpreadMap(),
		backend: &pool{}}
	h := hashing.String("hot")
	if err := p.configure("plan", 0, false); err != nil {
		t.Fatal(err)
	}
	if !p.planStale() || len(p.copies(h)) != 4 {
		t.Fatalf("after start: stale=%v, invalidate %v; want stale and every member", p.planStale(), p.copies(h))
	}
	if err := p.configure("plan", 0, true); err != nil {
		t.Fatal(err)
	}
	if p.planStale() || len(p.copies(h)) != 1 {
		t.Fatalf("after CONFIG on empty caches: stale=%v, invalidate %v; want a trusted empty plan", p.planStale(), p.copies(h))
	}
}
