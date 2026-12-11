package workload

import "testing"

// Every generated value must be able to carry the 8-byte version prefix, so
// the load generator can check every read for freshness.
func TestMinSizeCoversEveryKey(t *testing.T) {
	d := (&SizeDist{sizes: []int{1, 3, 7, 8, 100}}).WithMin(8)
	g := NewSynthetic(1, 10000, 0.99, 0.9, d, "r0:")
	for k := 0; k < g.NumKeys(); k++ {
		if s := g.Key(k).Size; s < 8 {
			t.Fatalf("key %d has size %d < 8", k, s)
		}
	}
	recs := []TraceRecord{{Key: "a", ValueSize: 2, Op: "set"}, {Key: "a", Op: "get"}, {Key: "b", Op: "get"}}
	r := NewReplay(recs, d, "r0:")
	for i := 0; i < 3; i++ {
		if s := r.Next().Size; s < 8 {
			t.Fatalf("trace request %d has size %d < 8", i, s)
		}
	}
	if got := d.sizes[len(d.sizes)-1]; got != 100 {
		t.Fatalf("large sizes must be unchanged, got %d", got)
	}
}
