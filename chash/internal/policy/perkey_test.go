package policy

import (
	"math"
	"testing"
)

func pkTest() *PK {
	srv := map[int]PKServer{}
	for s := 0; s < 4; s++ {
		srv[s] = PKServer{T: 10, Hit: 0.8}
	}
	return &PK{Mu: 1000, ShedCap: 0.9, Timeout: 0.02, FillTime: 0.006, MaxCopies: 4, Servers: srv}
}

func TestPKCostOrdering(t *testing.T) {
	pk := pkTest()
	loads := map[int]float64{0: 300, 1: 300, 2: 300, 3: 300}
	k := PKKey{H: 1, Cands: []int{0, 1, 2, 3}, R: 200, W: 20}
	dbN, _ := pk.Cost(&k, Choice{TreatN, 1}, loads, nil)
	dbD, _ := pk.Cost(&k, Choice{TreatD, 1}, loads, nil)
	dbU, opsU := pk.Cost(&k, Choice{TreatU, 1}, loads, nil)
	dbR, opsR := pk.Cost(&k, Choice{TreatR, 2}, loads, nil)
	if !(dbN > dbD && dbD > dbU) {
		t.Fatalf("expected N > D > U in db: %v %v %v", dbN, dbD, dbU)
	}
	if dbR < dbU-1e-9 {
		t.Fatalf("replication should not reduce misses below one copy at T=10: %v < %v", dbR, dbU)
	}
	if len(opsR) != 2 || math.Abs(opsR[0].Rds+opsR[1].Rds-200) > 1e-6 {
		t.Fatalf("R reads not conserved: %+v", opsR)
	}
	if opsU[0].Ops <= 200 {
		t.Fatalf("U ops should include updates: %+v", opsU)
	}
}

// N is the componentwise-cheapest treatment in cache operations (the
// rounding argument of the additive bound relies on this).
func TestPKNIsCheapestInOps(t *testing.T) {
	pk := pkTest()
	loads := map[int]float64{0: 100, 1: 900, 2: 100, 3: 400}
	for _, k := range []PKKey{{1, []int{0, 1, 2, 3}, 500, 5}, {2, []int{2, 3, 0, 1}, 5, 500}, {3, []int{1, 0, 3, 2}, 50, 50}} {
		_, opsN := pk.Cost(&k, Choice{TreatN, 1}, loads, nil)
		for _, c := range pk.Choices(&k) {
			_, ops := pk.Cost(&k, c, loads, nil)
			per := map[int]float64{}
			for _, o := range ops {
				per[o.S] += o.Ops
			}
			for _, o := range opsN {
				if o.Ops > per[o.S]+1e-9 {
					t.Fatalf("key %d: N ops %v > %v ops %v at server %d", k.H, o.Ops, c, per[o.S], o.S)
				}
			}
		}
	}
}

func TestPKPlanChoosesPerKey(t *testing.T) {
	pk := pkTest()
	base := map[int]float64{0: 500, 1: 500, 2: 500, 3: 500}
	keys := []PKKey{
		{H: 1, Cands: []int{0, 1, 2, 3}, R: 900, W: 10}, // read-hot: replicate
		{H: 2, Cands: []int{1, 2, 3, 0}, R: 2, W: 300},  // write-hot, rarely read: do not cache
		{H: 3, Cands: []int{2, 3, 0, 1}, R: 100, W: 30}, // warm with writes: update in place
	}
	p := pk.Plan(base, keys, nil)
	if c := p.Choice[1]; c.T != TreatR {
		t.Fatalf("read-hot key: %+v", c)
	}
	if c := p.Choice[2]; c.T != TreatN {
		t.Fatalf("write-hot key: %+v", c)
	}
	if c := p.Choice[3]; c.T != TreatU && c.T != TreatR {
		t.Fatalf("warm key: %+v", c)
	}
	all := map[uint64]Choice{1: {TreatD, 1}, 2: {TreatD, 1}, 3: {TreatD, 1}}
	if got, d := p.DB, pk.Objective(base, keys, all); got >= d {
		t.Fatalf("plan %v not better than all-delete %v", got, d)
	}
	// Objective re-water-fills replicated keys, so allow a small drift.
	if re := pk.Objective(base, keys, p.Choice); math.Abs(p.DB-re) > 0.05*p.DB+0.5 {
		t.Fatalf("plan objective %v vs re-evaluated %v", p.DB, re)
	}
}
