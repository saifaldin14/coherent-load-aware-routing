package main

import (
	"math/rand"
	"strconv"
	"testing"

	"chash/internal/hashing"
	"chash/internal/policy"
	"chash/internal/sketch"
	"chash/router"
	"chash/workload"
)

// Per-request CPU cost of the routing decision, sketch update and shedding
// check (no network), for the overhead evaluation (RQ6).

func benchProxy(b *testing.B, scheme string, n int, withPlan bool) {
	ids := make([]int, n)
	for i := range ids {
		ids[i] = i
	}
	p := &sproxy{cms: sketch.NewCounter(1 << 18), topk: sketch.NewTopK(256), spread: newSpreadMap(),
		view: map[int]string{}}
	for _, id := range ids {
		p.view[id] = "x"
	}
	base, kind := scheme, kindWhole
	if scheme == "plan" {
		base, kind = "memento", kindPlan
	}
	if scheme == "dchoices" {
		base, kind = "memento", kindChoices
	}
	r, _ := router.New(base, ids, router.Options{})
	p.r, p.kind, p.scheme = r, kind, scheme
	if bal, ok := r.(router.Balancer); ok {
		p.bal, p.kind = bal, kindBalancer
	}
	p.setMembersLocked()
	z := workload.NewZipf(1000000, 0.99)
	rng := rand.New(rand.NewSource(1))
	hs := make([]uint64, 1<<16)
	for i := range hs {
		hs[i] = hashing.Mix(uint64(z.Next(rng)), 3)
	}
	if withPlan {
		pl := &Plan{Hot: map[string]*hotKey{}, Theta: map[string]float32{}}
		for k := 0; k < 64; k++ {
			h := hashing.Mix(uint64(k), 3)
			pl.Hot[strconv.FormatUint(h, 10)] = &hotKey{S: policy.Candidates(h, ids)[:3], W: []float64{1, 1, 1}}
		}
		for s := 0; s < n; s++ {
			pl.Theta[strconv.Itoa(s)] = 2
		}
		_ = pl.compile()
		p.plan.Store(pl)
		p.rates.Store(sketch.NewRates(1 << 18))
		p.shed.Store(true)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h := hs[i&(len(hs)-1)]
		p.cms.Add(h)
		p.topk.Offer(h, false, p.cms.Estimate(h))
		s, _ := p.route(h, rng)
		_ = p.shouldShed(h, s)
	}
}

func BenchmarkMemento16(b *testing.B)   { benchProxy(b, "memento", 16, false) }
func BenchmarkCHBL16(b *testing.B)      { benchProxy(b, "chbl-e0.25", 16, false) }
func BenchmarkDChoices16(b *testing.B)  { benchProxy(b, "dchoices", 16, false) }
func BenchmarkPlanShed16(b *testing.B)  { benchProxy(b, "plan", 16, true) }
func BenchmarkMemento256(b *testing.B)  { benchProxy(b, "memento", 256, false) }
func BenchmarkPlanShed256(b *testing.B) { benchProxy(b, "plan", 256, true) }
