package main

import (
	"testing"

	"chash/workload"
)

func TestSimulate(t *testing.T) {
	get := func(h uint64) workload.Request { return workload.Request{H: h, Op: workload.Get, Size: 10} }
	set := func(h uint64) workload.Request { return workload.Request{H: h, Op: workload.Set, Size: 10} }
	reqs := []workload.Request{get(1), set(1), get(1), set(2), get(2)}

	res := simulate(reqs, nil, 1000, 0, 0)
	// Deleting costs a database read after the write of key 1; updating does not.
	// Key 2 has no copy when written, so every policy reads it once. The first
	// block has no hot set yet, so update-hot deletes.
	// Update-read updates key 1 only if it was hit since it was stored, which it was not.
	if res.DB != [numPolicies]int64{3, 2, 3, 3} || res.Reads != 3 || res.Writes != 2 {
		t.Fatalf("got %+v", res)
	}
	// Only requests from index 2 count.
	if res := simulate(reqs, nil, 1000, 2, 0); res.DB != [numPolicies]int64{2, 1, 2, 2} {
		t.Fatalf("warm-up not excluded: %+v", res)
	}
	// A copy that was hit is updated.
	if res := simulate([]workload.Request{get(1), get(1), set(1), get(1)}, nil, 1000, 0, 0); res.DB != [numPolicies]int64{2, 1, 2, 1} {
		t.Fatalf("read copy not updated: %+v", res)
	}
	// With room for one item (58 bytes each), key 2 evicts key 1.
	if res := simulate([]workload.Request{get(1), get(2), get(1)}, nil, 60, 0, 0); res.DB[polDelete] != 3 {
		t.Fatalf("no eviction: %+v", res)
	}
}
