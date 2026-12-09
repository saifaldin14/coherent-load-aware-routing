package router

import (
	"fmt"
	"math"

	"chash/internal/hashing"
)

// PaperFullBins reproduces the static experiment of Chen, Coleman and
// Shrivastava (AAAI'21, Sec. 5 and Appendix M): n objects are inserted one by
// one into k bins with fixed capacity C = ceil((1+eps)*n/k). CH-BL places an
// object on the next clockwise bin with room on a ring with v points per bin;
// RJ-CH probes a sparse array of 2^20 slots holding one slot per bin. It
// returns the fraction of bins that end up full.
func PaperFullBins(k, v, n int, eps float64, randomJumps bool, seed uint64) float64 {
	bins := make([]int, k)
	for i := range bins {
		bins[i] = i
	}
	capacity := int(math.Ceil((1 + eps) * float64(n) / float64(k)))
	load := make([]int, k)
	room := func(s int) bool { return load[s] < capacity }
	ring := NewRing(bins, v)
	rj := newRJCHSize(bins, 1, 1<<20, eps, 1)
	for o := 0; o < n; o++ {
		h := hashing.String(fmt.Sprintf("s%d:obj%d", seed, o))
		var s int
		if randomJumps {
			s = rj.probe(h, room)
		} else {
			i := ring.successor(h)
			for s = int(ring.owners[i]); !room(s); s = int(ring.owners[i]) {
				i = (i + 1) % len(ring.points)
			}
		}
		load[s]++
	}
	full := 0
	for _, l := range load {
		if l >= capacity {
			full++
		}
	}
	return float64(full) / float64(k)
}
