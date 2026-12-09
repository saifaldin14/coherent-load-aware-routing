package workload

import (
	"math"
	"testing"
)

func spearman(order []int) float64 {
	n := float64(len(order))
	s := 0.0
	for j, k := range order {
		d := float64(j - k)
		s += d * d
	}
	return 1 - 6*s/(n*(n*n-1))
}

func TestWriteOrderCorrelation(t *testing.T) {
	if o := WriteOrder(1000, 1, 1); spearman(o) < 0.999 {
		t.Fatalf("rho=1 should keep the order: %v", spearman(o))
	}
	if r := spearman(WriteOrder(20000, 0, 2)); math.Abs(r) > 0.03 {
		t.Fatalf("rho=0 should be independent: %v", r)
	}
	if r := spearman(WriteOrder(20000, 0.5, 3)); r < 0.4 || r > 0.55 {
		t.Fatalf("rho=0.5 rank correlation %v", r)
	}
}

func TestDecoupledRatesMatchSampling(t *testing.T) {
	g := NewDecoupled(5, 1000, 0.99, 1.2, 0, 0.8, FixedSizes(100), "x:")
	rd, wr := g.Rates(0.99, 1.2)
	cr, cw := make([]float64, 1000), make([]float64, 1000)
	const N = 400000
	for i := 0; i < N; i++ {
		r := g.Next()
		if r.Op == Set {
			cw[r.Rank]++
		} else {
			cr[r.Rank]++
		}
	}
	hotW := g.order[0]
	if math.Abs(cw[hotW]/N-wr[hotW]) > 0.01 || math.Abs(cr[0]/N-rd[0]) > 0.01 {
		t.Fatalf("sampled rates differ: w %v vs %v, r %v vs %v", cw[hotW]/N, wr[hotW], cr[0]/N, rd[0])
	}
}
