// Package workload generates cache requests: Zipfian key popularity (Gray et
// al.'s method, as in YCSB), empirical value sizes and read/write mix taken
// from the Twitter production traces, and replay of the traces themselves.
package workload

import (
	"math"
	"math/rand"
)

// Sampler returns key ranks in [0, n); rank 0 is the most popular key.
type Sampler interface {
	Next(r *rand.Rand) int
	N() int
}

// zeta computes sum_{i=1..n} 1/i^theta.
func zeta(n int, theta float64) float64 {
	s := 0.0
	for i := 1; i <= n; i++ {
		s += 1 / math.Pow(float64(i), theta)
	}
	return s
}

// GrayZipf is the closed-form Zipfian generator of Gray et al. (SIGMOD'94),
// the generator used by YCSB. Its approximation is only defined for
// 0 < theta < 1.
type GrayZipf struct {
	n                        int
	theta, alpha, zetan, eta float64
	half                     float64
}

func NewGrayZipf(n int, theta float64) *GrayZipf {
	zetan := zeta(n, theta)
	zeta2 := zeta(2, theta)
	return &GrayZipf{
		n: n, theta: theta, zetan: zetan,
		alpha: 1 / (1 - theta),
		eta:   (1 - math.Pow(2/float64(n), 1-theta)) / (1 - zeta2/zetan),
		half:  math.Pow(0.5, theta),
	}
}

func (z *GrayZipf) N() int { return z.n }

func (z *GrayZipf) Next(r *rand.Rand) int {
	u := r.Float64()
	uz := u * z.zetan
	if uz < 1 {
		return 0
	}
	if uz < 1+z.half {
		return 1
	}
	k := int(float64(z.n) * math.Pow(z.eta*u-z.eta+1, z.alpha))
	if k >= z.n {
		k = z.n - 1
	}
	return k
}

// AliasZipf samples the exact Zipf distribution with Vose's alias method in
// O(1). It is used for theta >= 1, where Gray's formula does not apply, and
// to validate GrayZipf.
type AliasZipf struct {
	n     int
	prob  []float64
	alias []int32
}

func NewAliasZipf(n int, theta float64) *AliasZipf {
	w := make([]float64, n)
	total := 0.0
	for i := range w {
		w[i] = 1 / math.Pow(float64(i+1), theta)
		total += w[i]
	}
	return newAlias(w, total)
}

func newAlias(w []float64, total float64) *AliasZipf {
	n := len(w)
	a := &AliasZipf{n: n, prob: make([]float64, n), alias: make([]int32, n)}
	scaled := make([]float64, n)
	var small, large []int
	for i := range w {
		scaled[i] = w[i] * float64(n) / total
		if scaled[i] < 1 {
			small = append(small, i)
		} else {
			large = append(large, i)
		}
	}
	for len(small) > 0 && len(large) > 0 {
		s := small[len(small)-1]
		small = small[:len(small)-1]
		l := large[len(large)-1]
		large = large[:len(large)-1]
		a.prob[s] = scaled[s]
		a.alias[s] = int32(l)
		scaled[l] = scaled[l] + scaled[s] - 1
		if scaled[l] < 1 {
			small = append(small, l)
		} else {
			large = append(large, l)
		}
	}
	for _, i := range append(small, large...) {
		a.prob[i] = 1
		a.alias[i] = int32(i)
	}
	return a
}

func (a *AliasZipf) N() int { return a.n }

func (a *AliasZipf) Next(r *rand.Rand) int {
	i := r.Intn(a.n)
	if r.Float64() < a.prob[i] {
		return i
	}
	return int(a.alias[i])
}

// NewZipf returns Gray's generator for theta < 1 and the exact alias sampler
// otherwise.
func NewZipf(n int, theta float64) Sampler {
	if theta > 0 && theta < 1 {
		return NewGrayZipf(n, theta)
	}
	return NewAliasZipf(n, theta)
}

// ZipfPMF returns the exact probability of each rank, for analytical use.
func ZipfPMF(n int, theta float64) []float64 {
	p := make([]float64, n)
	total := 0.0
	for i := range p {
		p[i] = 1 / math.Pow(float64(i+1), theta)
		total += p[i]
	}
	for i := range p {
		p[i] /= total
	}
	return p
}
