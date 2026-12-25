package shadow

import (
	"math/rand"
	"runtime"
	"testing"
)

// BenchmarkAccess reports the cost of the policy per sampled request, and the
// memory of the three shadow caches per key they hold. Values take 1 byte, so
// the capacity is also the number of keys.
func BenchmarkAccess(b *testing.B) {
	const held = 100_000
	rng := rand.New(rand.NewSource(1))
	z := rand.NewZipf(rng, 1.01, 1, 4*held)
	keys := make([]uint64, 1<<21)
	for i := range keys {
		keys[i] = z.Uint64() * 0x9e3779b97f4a7c15
	}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	c := NewChooser(held*Rate, Rate)
	for k := uint64(0); k < held; k++ {
		for a := range c.caches {
			c.caches[a].Put(k*0x9e3779b97f4a7c15, 1)
		}
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	for i, h := range keys {
		c.Access(h, 1, i%5 == 0)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.Access(keys[i%len(keys)], 1, i%5 == 0)
	}
	b.ReportMetric(float64(after.HeapAlloc-before.HeapAlloc)/(held*float64(NumActions)), "B/entry")
}
