package workload

import (
	"math"
	"math/rand"
	"testing"
)

// TestGrayMatchesExact compares Gray et al.'s approximation with the exact
// Zipf probabilities: the mass of the top-k ranks must agree.
func TestGrayMatchesExact(t *testing.T) {
	const n, draws = 100000, 2000000
	for _, theta := range []float64{0.6, 0.9, 0.99} {
		pmf := ZipfPMF(n, theta)
		for name, s := range map[string]Sampler{"gray": NewGrayZipf(n, theta), "alias": NewAliasZipf(n, theta)} {
			r := rand.New(rand.NewSource(7))
			counts := make([]int, n)
			for i := 0; i < draws; i++ {
				counts[s.Next(r)]++
			}
			for _, k := range []int{1, 10, 100, 1000, 10000} {
				exp, got := 0.0, 0
				for i := 0; i < k; i++ {
					exp += pmf[i]
					got += counts[i]
				}
				frac := float64(got) / draws
				if math.Abs(frac-exp) > 0.02 {
					t.Errorf("%s theta=%.2f top-%d mass %.4f expected %.4f", name, theta, k, frac, exp)
				}
			}
		}
	}
}

func TestAliasHighSkew(t *testing.T) {
	const n, draws = 1000, 1000000
	pmf := ZipfPMF(n, 1.2)
	s := NewZipf(n, 1.2)
	r := rand.New(rand.NewSource(3))
	c0 := 0
	for i := 0; i < draws; i++ {
		if s.Next(r) == 0 {
			c0++
		}
	}
	if got := float64(c0) / draws; math.Abs(got-pmf[0]) > 0.005 {
		t.Fatalf("rank-0 frequency %.4f expected %.4f", got, pmf[0])
	}
}
