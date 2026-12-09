// Package stats provides a compact log-linear latency histogram (about 1%
// relative precision) and confidence-interval helpers.
package stats

import (
	"math"
	"math/bits"
	"sort"
)

const subBits = 7 // 128 sub-buckets per power of two => <1% error

// Hist records non-negative integer values (microseconds).
type Hist struct {
	counts []uint64
	n      uint64
	sum    float64
	max    uint64
}

func NewHist() *Hist { return &Hist{counts: make([]uint64, 64<<subBits)} }

func bucketOf(v uint64) int {
	if v < 1<<subBits {
		return int(v)
	}
	e := bits.Len64(v) - 1 - subBits
	return (e+1)<<subBits + int(v>>uint(e)) - 1<<subBits
}

func bucketLow(b int) uint64 {
	if b < 1<<subBits {
		return uint64(b)
	}
	e := b>>subBits - 1
	m := uint64(b&(1<<subBits-1)) + 1<<subBits
	return m << uint(e)
}

func (h *Hist) Record(v uint64) {
	h.counts[bucketOf(v)]++
	h.n++
	h.sum += float64(v)
	if v > h.max {
		h.max = v
	}
}

func (h *Hist) Merge(o *Hist) {
	for i, c := range o.counts {
		h.counts[i] += c
	}
	h.n += o.n
	h.sum += o.sum
	if o.max > h.max {
		h.max = o.max
	}
}

func (h *Hist) Count() uint64 { return h.n }

func (h *Hist) Mean() float64 {
	if h.n == 0 {
		return 0
	}
	return h.sum / float64(h.n)
}

func (h *Hist) Max() uint64 { return h.max }

// Quantile returns the value at quantile q in [0,1].
func (h *Hist) Quantile(q float64) float64 {
	if h.n == 0 {
		return 0
	}
	target := uint64(math.Ceil(q * float64(h.n)))
	if target == 0 {
		target = 1
	}
	var acc uint64
	for b, c := range h.counts {
		acc += c
		if acc >= target {
			return float64(bucketLow(b))
		}
	}
	return float64(h.max)
}

// MeanCI returns the mean and the half-width of a 95% Student-t confidence
// interval.
func MeanCI(xs []float64) (mean, half float64) {
	n := len(xs)
	if n == 0 {
		return 0, 0
	}
	for _, x := range xs {
		mean += x
	}
	mean /= float64(n)
	if n == 1 {
		return mean, 0
	}
	ss := 0.0
	for _, x := range xs {
		ss += (x - mean) * (x - mean)
	}
	sd := math.Sqrt(ss / float64(n-1))
	return mean, tCrit(n-1) * sd / math.Sqrt(float64(n))
}

// tCrit is the two-sided 95% Student-t critical value.
func tCrit(df int) float64 {
	table := []float64{0, 12.706, 4.303, 3.182, 2.776, 2.571, 2.447, 2.365, 2.306, 2.262, 2.228,
		2.201, 2.179, 2.160, 2.145, 2.131, 2.120, 2.110, 2.101, 2.093, 2.086}
	if df < len(table) {
		return table[df]
	}
	return 1.96
}

// MaxOverMean and CoV summarise a load vector.
func MaxOverMean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	mx, s := xs[0], 0.0
	for _, x := range xs {
		s += x
		if x > mx {
			mx = x
		}
	}
	if s == 0 {
		return 0
	}
	return mx / (s / float64(len(xs)))
}

func CoV(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	m := 0.0
	for _, x := range xs {
		m += x
	}
	m /= float64(len(xs))
	if m == 0 {
		return 0
	}
	ss := 0.0
	for _, x := range xs {
		ss += (x - m) * (x - m)
	}
	return math.Sqrt(ss/float64(len(xs))) / m
}

// Percentile of a float slice (copied and sorted).
func Percentile(xs []float64, q float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	i := int(math.Ceil(q*float64(len(s)))) - 1
	if i < 0 {
		i = 0
	}
	return s[i]
}
