package stats

import (
	"math"
	"math/rand"
	"sort"
	"testing"
)

func TestHistQuantilesWithinOnePercent(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	h := NewHist()
	vals := make([]float64, 200000)
	for i := range vals {
		v := uint64(r.ExpFloat64() * 5000)
		vals[i] = float64(v)
		h.Record(v)
	}
	sort.Float64s(vals)
	for _, q := range []float64{0.5, 0.9, 0.99, 0.999} {
		exact := vals[int(math.Ceil(q*float64(len(vals))))-1]
		got := h.Quantile(q)
		if math.Abs(got-exact) > 0.01*exact+1 {
			t.Errorf("q=%.3f: got %.0f exact %.0f", q, got, exact)
		}
	}
}

func TestMeanCI(t *testing.T) {
	m, h := MeanCI([]float64{1, 2, 3, 4, 5})
	if m != 3 || math.Abs(h-1.963) > 0.01 {
		t.Fatalf("mean %.3f half-width %.3f", m, h)
	}
}
