package workload

import (
	"math"
	"math/rand"
	"sort"
)

// WriteOrder returns, for each write-popularity rank j, the key (read rank)
// that receives it. Read and write popularity are linked by a Gaussian
// copula with correlation rho: rho = 1 gives the same order (writes follow
// reads), rho = 0 makes them independent, rho < 0 makes the most-read keys
// the least written.
func WriteOrder(n int, rho float64, seed int64) []int {
	rng := rand.New(rand.NewSource(seed))
	type ks struct {
		k     int
		score float64
	}
	xs := make([]ks, n)
	s := math.Sqrt(math.Max(0, 1-rho*rho))
	for k := range xs {
		// normal score of read rank k (rank 0 = most read = highest score)
		z := -normInv((float64(k) + 0.5) / float64(n))
		xs[k] = ks{k, rho*z + s*rng.NormFloat64()}
	}
	sort.Slice(xs, func(i, j int) bool { return xs[i].score > xs[j].score })
	out := make([]int, n)
	for j, x := range xs {
		out[j] = x.k
	}
	return out
}

// normInv is the standard normal quantile (Acklam's rational approximation,
// relative error < 1.2e-9).
func normInv(p float64) float64 {
	a := []float64{-3.969683028665376e+01, 2.209460984245205e+02, -2.759285104469687e+02, 1.383577518672690e+02, -3.066479806614716e+01, 2.506628277459239e+00}
	b := []float64{-5.447609879822406e+01, 1.615858368580409e+02, -1.556989798598866e+02, 6.680131188771972e+01, -1.328068155288572e+01}
	c := []float64{-7.784894002430293e-03, -3.223964580411365e-01, -2.400758277161838e+00, -2.549732539343734e+00, 4.374664141464968e+00, 2.938163982698783e+00}
	d := []float64{7.784695709041462e-03, 3.224671290700398e-01, 2.445134137142996e+00, 3.754408661907416e+00}
	const pl = 0.02425
	switch {
	case p < pl:
		q := math.Sqrt(-2 * math.Log(p))
		return (((((c[0]*q+c[1])*q+c[2])*q+c[3])*q+c[4])*q + c[5]) / ((((d[0]*q+d[1])*q+d[2])*q+d[3])*q + 1)
	case p > 1-pl:
		q := math.Sqrt(-2 * math.Log(1-p))
		return -(((((c[0]*q+c[1])*q+c[2])*q+c[3])*q+c[4])*q + c[5]) / ((((d[0]*q+d[1])*q+d[2])*q+d[3])*q + 1)
	}
	q := p - 0.5
	r := q * q
	return (((((a[0]*r+a[1])*r+a[2])*r+a[3])*r+a[4])*r + a[5]) * q / (((((b[0]*r+b[1])*r+b[2])*r+b[3])*r+b[4])*r + 1)
}

// Decoupled draws reads from Zipf(alpha) over the keys and writes from
// Zipf(alphaW) over WriteOrder(rho): a workload where the most written keys
// need not be the most read.
type Decoupled struct {
	*Synthetic
	ws    Sampler
	order []int
}

func NewDecoupled(seed int64, nkeys int, alpha, alphaW, rho, readRatio float64, sizes *SizeDist, salt string) *Decoupled {
	return &Decoupled{
		Synthetic: NewSynthetic(seed, nkeys, alpha, readRatio, sizes, salt),
		ws:        NewZipf(nkeys, alphaW),
		order:     WriteOrder(nkeys, rho, seed+7919),
	}
}

func (g *Decoupled) Next() Request {
	if g.r.Float64() < g.readRatio {
		r := g.Key(g.s.Next(g.r))
		return r
	}
	r := g.Key(g.order[g.ws.Next(g.r)])
	r.Op = Set
	return r
}

// Rates returns the read and write probability of every key (per request).
func (g *Decoupled) Rates(alpha, alphaW float64) (reads, writes []float64) {
	n := g.NumKeys()
	pr, pw := ZipfPMF(n, alpha), ZipfPMF(n, alphaW)
	reads, writes = make([]float64, n), make([]float64, n)
	for k := range pr {
		reads[k] = pr[k] * g.readRatio
	}
	for j, k := range g.order {
		writes[k] = pw[j] * (1 - g.readRatio)
	}
	return
}
