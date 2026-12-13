package sketch

import (
	"math/rand"
	"testing"

	"chash/internal/hashing"
	"chash/workload"
)

func TestCountMinNeverUnderestimatesAndMerges(t *testing.T) {
	a, b := NewCounter(1<<12), NewCounter(1<<12)
	z := workload.NewZipf(100000, 0.99)
	rng := rand.New(rand.NewSource(1))
	truth := map[uint64]uint32{}
	for i := 0; i < 200000; i++ {
		h := hashing.Mix(uint64(z.Next(rng)), 7)
		truth[h]++
		if i%2 == 0 {
			a.Add(h)
		} else {
			b.Add(h)
		}
	}
	r := NewRates(1 << 12)
	for _, c := range []*Counter{a, b} {
		if err := r.AddSparse(c.TakeSparse()); err != nil {
			t.Fatal(err)
		}
	}
	for h, n := range truth {
		if e := r.Estimate(h); e < float32(n) {
			t.Fatalf("underestimate %v < %d", e, n)
		}
	}
	if a.Estimate(hashing.Mix(0, 7)) != 0 {
		t.Fatal("TakeSparse must zero the counters")
	}
	if got := r.Total(); got != 200000 {
		t.Fatalf("total %v", got)
	}
	d, err := DecodeRates(r.Encode())
	if err != nil || d.Estimate(hashing.Mix(0, 7)) != r.Estimate(hashing.Mix(0, 7)) {
		t.Fatal("encode/decode mismatch", err)
	}
}

func TestTopKFindsHeavyHitters(t *testing.T) {
	const k, n = 64, 300000
	tk := NewTopK(k)
	z := workload.NewZipf(100000, 1.0)
	rng := rand.New(rand.NewSource(2))
	truth := map[uint64]int{}
	for i := 0; i < n; i++ {
		h := uint64(z.Next(rng))
		truth[h]++
		tk.Add(h, i%10 == 0)
	}
	items, _ := DecodeItems(EncodeItems(tk.Take()))
	found := map[uint64]bool{}
	for _, it := range items {
		found[it.H] = true
	}
	// Space-Saving keeps every key seen more than n/k times (ties are broken in
	// map order, so keys below that bound may or may not be kept).
	for h, c := range truth {
		if c > n/k && !found[h] {
			t.Fatalf("key %d seen %d times (> n/k = %d) missing from top-K", h, c, n/k)
		}
	}
	if items[0].H != 0 || items[0].Writes == 0 {
		t.Fatalf("hottest item wrong: %+v", items[0])
	}
}

func TestOfferKeepsHeavyHitters(t *testing.T) {
	tk, cms := NewTopK(64), NewCounter(1<<14)
	z := workload.NewZipf(100000, 0.99)
	rng := rand.New(rand.NewSource(3))
	for i := 0; i < 300000; i++ {
		h := uint64(z.Next(rng))
		cms.Add(h)
		tk.Offer(h, false, cms.Estimate(h))
	}
	found := map[uint64]bool{}
	for _, it := range tk.Take() {
		found[it.H] = true
	}
	for k := 0; k < 10; k++ {
		if !found[uint64(k)] {
			t.Fatalf("rank %d missing from gated top-K", k)
		}
	}
}
