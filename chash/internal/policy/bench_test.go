package policy

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"testing"

	"chash/internal/hashing"
)

// Controller planning time as the tier grows (RQ6): n servers, 64 hot keys
// per server, Zipf-like hot-key rates and skewed base loads.
func BenchmarkOnlinePlan(b *testing.B) {
	for _, n := range []int{16, 64, 256, 1024} {
		b.Run(fmt.Sprintf("n=%d", n), func(b *testing.B) {
			rng := rand.New(rand.NewSource(1))
			ids := make([]int, n)
			for i := range ids {
				ids[i] = i
			}
			base, hit := map[int]float64{}, map[int]float64{}
			for s := 0; s < n; s++ {
				base[s] = 600 + 200*rng.Float64()
				hit[s] = 0.8
			}
			var keys []HotKey
			for k := 0; k < 64*n; k++ {
				h := hashing.Mix(uint64(k), 5)
				c := Candidates(h, ids)
				r := 2000 / math.Pow(float64(k+1), 0.99)
				base[c[0]] += r
				keys = append(keys, HotKey{H: h, Cands: c, Reads: r * 0.94, Writes: r * 0.06})
			}
			sort.Slice(keys, func(i, j int) bool { return keys[i].Reads > keys[j].Reads })
			o := Online{Mu: 2000, Target: 0.8, ShedCap: 0.9, Timeout: 0.02, Shed: true, Prefix: true}
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				o.Plan(base, hit, keys)
			}
		})
	}
}
